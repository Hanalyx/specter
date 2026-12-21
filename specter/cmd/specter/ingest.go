// ingest.go — `specter ingest` CLI. Thin I/O wrapper around
// internal/ingest parsers. Reads a runner's output file, writes
// .specter-results.json for `specter coverage --strict` to consume.
//
// @spec spec-ingest
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/ingest"
	"github.com/spf13/cobra"
)

type runnerInput struct {
	File string `json:"file"`
	Kind string `json:"kind"`
}

type runnerInputSummary struct {
	runnerInput
	runnerContribution
}

// Expand each occurrence into adjacent report rows, including repeated paths.
func expandRunnerInputs(patterns []runnerInput) ([]runnerInputSummary, error) {
	// Keep the existing precedence when multiple flag kinds have invalid globs.
	matches := make([][]string, len(patterns))
	for _, kind := range []string{"junit", "go-test", "jest-json"} {
		for i, pattern := range patterns {
			if pattern.Kind != kind {
				continue
			}
			files, err := expandPaths([]string{pattern.File}, "--"+kind)
			if err != nil {
				return nil, err
			}
			matches[i] = files
		}
	}

	var summaries []runnerInputSummary
	for i, files := range matches {
		for _, file := range files {
			input := runnerInput{File: file, Kind: patterns[i].Kind}
			summaries = append(summaries, runnerInputSummary{runnerInput: input})
		}
	}
	return summaries, nil
}

func ingestCmd() *cobra.Command {
	var mergePaths []string
	var streamName string
	var runnerPatterns []runnerInput
	var outputPath string
	var verbose, jsonOutput bool

	cmd := &cobra.Command{
		Use:   "ingest",
		Short: "Convert CI test results (JUnit XML, go test -json, Jest JSON) into .specter-results.json",
		Long: `Consumes a test runner's output and writes .specter-results.json that
specter coverage --strict reads to determine pass/fail per AC.

Flavors:
  --junit <path>      JUnit XML (vitest, jest, pytest, playwright)
  --go-test <path>    go test -json newline-delimited output
  --jest-json <path>  Jest 30 JSON from --json --outputFile

All runner flags accept glob patterns and can be repeated. All matched files
are merged into one output via the worst-status-wins rule.

Diagnostics:
  Emits a summary line to stderr on every run:
    Scanned N test cases; extracted M (spec_id, ac_id) pairs; dropped K with no runner-visible annotation.

  With two or more runner files and no --stream, ingest names each file
  that supplied zero results and shows how many test cases it scanned.

  --verbose adds a per-case drop reason for each dropped testcase so
  operators can see which tests need migration to Convention A/B.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// C-15: --merge and the runner flags are two modes that disagree
			// about what the output is built from. Refused rather than given a
			// precedence rule, because a silent winner would make the artifact
			// depend on flag order.
			if len(mergePaths) > 0 {
				var conflicts []string
				if cmd.Flags().Changed("junit") {
					conflicts = append(conflicts, "--junit")
				}
				if cmd.Flags().Changed("go-test") {
					conflicts = append(conflicts, "--go-test")
				}
				if cmd.Flags().Changed("jest-json") {
					conflicts = append(conflicts, "--jest-json")
				}
				if cmd.Flags().Changed("stream") {
					conflicts = append(conflicts, "--stream")
				}
				if len(conflicts) > 0 {
					msg := fmt.Sprintf("--merge cannot be combined with %s. --merge builds the output from the files it names; the others build it from runner output", strings.Join(conflicts, ", "))
					return refuseCoverage(jsonOutput, false, coverage.StopInvalidFlag, msg)
				}
				if outputPath == "" {
					outputPath = ".specter-results.json"
				}
				return runMerge(mergePaths, outputPath, jsonOutput)
			}

			if len(runnerPatterns) == 0 {
				return refuseCoverage(jsonOutput, false, coverage.StopInvalidFlag, "at least one of --junit, --go-test, --jest-json or --merge is required")
			}
			// C-14: an empty name is refused, so a producer that meant to name
			// a stream learns it from the run rather than from a coverage
			// report weeks later.
			if cmd.Flags().Changed("stream") && streamName == "" {
				return refuseCoverage(jsonOutput, false, coverage.StopInvalidFlag, "--stream requires a non-empty name")
			}
			if outputPath == "" {
				outputPath = ".specter-results.json"
			}

			summaries, err := expandRunnerInputs(runnerPatterns)
			if err != nil {
				return refuseIngestExpansion(jsonOutput, err)
			}

			var results []ingest.TestResult
			var totalScanned int
			var totalDropped []string
			var junitSuffixDrops []string
			// C-24: Go tests that started and never finished, in input-file
			// occurrence order, then run-event order within a file.
			var interrupted []ingest.InterruptedTest
			// C-16: named for what was observed. Not "failed to build", which
			// ingest cannot tell from a filtered-out package or one with none.
			var silentPackages int

			// Fill each file's row in place. Reading JUnit first preserves the
			// existing parse-error and verbose drop order across runner kinds.
			for _, kind := range []string{"junit", "go-test", "jest-json"} {
				for i := range summaries {
					input := &summaries[i]
					if input.Kind != kind {
						continue
					}
					var data []byte
					if kind == "jest-json" {
						data, err = readBoundedRegularFile(input.File, ingest.MaxResultsFileBytes)
						if err != nil {
							err = fmt.Errorf("jest-json: %w", err)
						}
					} else {
						data, err = os.ReadFile(input.File)
					}
					if err != nil {
						return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, fmt.Sprintf("read %s: %v", input.File, err))
					}

					var file ingest.RunnerFile
					switch kind {
					case "jest-json":
						file, err = ingest.ReadJestCases(data)
					case "junit":
						file, err = ingest.ReadJUnitCases(data)
						junitSuffixDrops = append(junitSuffixDrops, ingest.JUnitDuplicateSuffixDrops(file.DroppedTests)...)
					case "go-test":
						file, err = ingest.ReadGoTestCases(data)
						interrupted = append(interrupted, file.Interrupted...)
					}
					if err != nil {
						return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, fmt.Sprintf("parse %s %s: %v", kind, input.File, err))
					}
					filePairs := ingest.MergeResults(file.Results)
					input.Scanned = file.Scanned()
					input.Extracted = len(filePairs)
					input.Dropped = len(file.DroppedTests)
					input.ZeroTestEventPackages = file.ZeroTestEventPackages
					input.ExtractedTests = file.ExtractedTests
					input.DroppedTests = file.DroppedTests
					if input.ExtractedTests == nil {
						input.ExtractedTests = []string{}
					}
					if input.DroppedTests == nil {
						input.DroppedTests = []string{}
					}
					results = append(results, filePairs...)
					totalScanned += input.Scanned
					silentPackages += input.ZeroTestEventPackages
					totalDropped = append(totalDropped, input.DroppedTests...)
				}
			}

			// C-14: one invocation writes one stream.
			if streamName != "" {
				for i := range results {
					results[i].Stream = streamName
				}
			}

			// C-16: the block is written only when the run names a stream.
			// C-14 promises an unlabeled run writes exactly the file it wrote
			// before, and even an empty array would break that.
			extracted := len(ingest.MergeResults(results))
			totals := ingestTotals{Scanned: totalScanned, Extracted: extracted, Dropped: len(totalDropped)}
			var streams []ingest.StreamInfo
			if streamName != "" {
				streams = []ingest.StreamInfo{{
					Name:                  streamName,
					Scanned:               totalScanned,
					Extracted:             extracted,
					ZeroTestEventPackages: silentPackages,
				}}
			}

			if err := ingest.WriteResultsFileWithStreams(outputPath, results, streams); err != nil {
				return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, fmt.Sprintf("write %s: %v", outputPath, err))
			}

			// C-09: default summary on stderr. Extracted count reflects pairs
			// after worst-status-wins merging (C-08).
			fmt.Fprintf(os.Stderr, "Scanned %d test cases; extracted %d (spec_id, ac_id) pairs; dropped %d with no runner-visible annotation.\n",
				totals.Scanned, totals.Extracted, totals.Dropped)

			if streamName == "" && len(summaries) >= 2 {
				for _, input := range summaries {
					if input.Extracted == 0 {
						fmt.Fprintf(os.Stderr, "warn: input %q scanned %d test cases; extracted 0 results\n", input.File, input.Scanned)
					}
				}
			}

			// C-24: name each interrupted test after the summary and the C-22
			// lines and before the C-21 block and the C-10 drop lines.
			for _, test := range interrupted {
				fmt.Fprintf(os.Stderr, "warn: test %s in package %s started but did not finish; counted as errored\n", strconv.Quote(test.Test), strconv.Quote(test.Package))
			}

			// C-21: warnings describe only actual JUnit drops and keep one
			// invocation-wide cap, independent of verbose drop reporting.
			const warningLimit = 5
			for _, name := range junitSuffixDrops[:min(len(junitSuffixDrops), warningLimit)] {
				fmt.Fprintf(os.Stderr, "Warning: dropped JUnit testcase %s has a Go-style duplicate suffix; ingest the original Go JSON with --go-test (go test -json or gotestsum --jsonfile output).\n", strconv.Quote(name))
			}
			if omitted := len(junitSuffixDrops) - warningLimit; omitted > 0 {
				if omitted == 1 {
					fmt.Fprintln(os.Stderr, "Warning: 1 additional JUnit duplicate-suffix warning omitted.")
				} else {
					fmt.Fprintf(os.Stderr, "Warning: %d additional JUnit duplicate-suffix warnings omitted.\n", omitted)
				}
			}

			if verbose {
				for _, name := range totalDropped {
					fmt.Fprintf(os.Stderr, "  dropped: %s — no (spec_id, ac_id) pair found in name, classname, or output\n", name)
				}
			}

			report := ingestReport{Mode: "runner", OutputFile: outputPath, EntriesWritten: extracted, Totals: totals, Inputs: summaries}
			if jsonOutput {
				report.Streams = runnerStreams(streamName, totals, summaries)
			}
			return report.render(jsonOutput)
		},
	}

	// Record each flag as it is parsed so interleaved runner kinds keep their order.
	addRunnerFlag := func(kind, usage string) {
		cmd.Flags().Func(kind, usage, func(path string) error {
			runnerPatterns = append(runnerPatterns, runnerInput{File: path, Kind: kind})
			return nil
		})
	}
	addRunnerFlag("junit", "JUnit XML `path` (vitest, jest, pytest, playwright). Accepts glob patterns; may be repeated.")
	addRunnerFlag("jest-json", "Jest 30 JSON `path` from --json --outputFile. Accepts glob patterns and repeated paths.")
	addRunnerFlag("go-test", "Output `path` from go test -json. Accepts glob patterns; may be repeated.")
	cmd.Flags().StringVar(&outputPath, "output", "", "Output path (default: .specter-results.json)")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Report input contributions as JSON on stdout")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "Emit one line per dropped testcase (testcases without a (spec_id, ac_id) annotation)")
	cmd.Flags().StringVar(&streamName, "stream", "", "Label every entry this run produces with a stream name. Omit for an unlabeled file, which reads as the default stream.")
	cmd.Flags().StringArrayVar(&mergePaths, "merge", nil, "Build the output from the named results files alone, never accumulating into an existing output. May be repeated.")
	return cmd
}

// expandPaths resolves each input as a glob pattern. Literal paths (no
// wildcards) pass through. Patterns with no matches are a hard error —
// silent empty results would hide operator typos. C-11.
func expandPaths(inputs []string, flagName string) ([]string, error) {
	var out []string
	for _, in := range inputs {
		if !hasGlobMeta(in) {
			out = append(out, in)
			continue
		}
		matches, err := filepath.Glob(in)
		if err != nil {
			return nil, fmt.Errorf("%s %q: bad pattern: %w", flagName, in, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("%s %q: no files matched", flagName, in)
		}
		out = append(out, matches...)
	}
	return out, nil
}

func refuseIngestExpansion(jsonOutput bool, err error) error {
	kind := coverage.StopUnmetPrecondition
	if errors.Is(err, filepath.ErrBadPattern) {
		kind = coverage.StopInvalidFlag
	}
	return refuseCoverage(jsonOutput, false, kind, err.Error())
}

func hasGlobMeta(p string) bool {
	return strings.ContainsAny(p, "*?[")
}

// runMerge builds an output from the named results files alone, spec-ingest
// C-15. It deliberately does not read the existing output first. Accumulating
// is right within one run and wrong across runs: a criterion that passed in the
// previous run and produced no entry in this one would keep its stale passing
// entry, which hides exactly the absence the stream foundation exists to make
// visible. A stream re-run is a stream replaced.
func runMerge(paths []string, outputPath string, jsonOutput bool) error {
	files, err := expandPaths(paths, "--merge")
	if err != nil {
		return refuseIngestExpansion(jsonOutput, err)
	}

	var results []ingest.TestResult
	// Blocks, not rows. Each input's `streams` key carries whether it was
	// declared at all, and appending the rows alone would drop that: an input
	// declaring an empty block contributes no rows and would vanish. A
	// declared empty block beside a labeled entry is the artifact C-44
	// rejects, so losing it here is what let `--merge` write one.
	var blocks []ingest.StreamBlock
	sources := streamSources{}
	for _, p := range files {
		r, block, readErr := ingest.ReadResultsFile(p)
		if readErr != nil {
			return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, fmt.Sprintf("read %s: %v", p, readErr))
		}
		results = append(results, r...)
		blocks = append(blocks, block)
		if jsonOutput {
			sources.addFile(p, r, block)
		}
	}

	merged := ingest.MergeStreams(blocks)
	// C-15: the artifact is checked before it is written, so a merge never
	// produces one `coverage` refuses and never destroys the output already
	// there when it declines to.
	if err := ingest.WriteMergedResultsFile(outputPath, results, merged); err != nil {
		if errors.Is(err, ingest.ErrMergeWouldBeRefused) || errors.Is(err, ingest.ErrMergeTooLarge) {
			detail := fmt.Sprintf("       %s was not written, and any existing file at that path is unchanged.", outputPath)
			return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, err.Error(), detail)
		}
		return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, fmt.Sprintf("write %s: %v", outputPath, err))
	}

	survivors := ingest.MergeResults(results)
	entries := len(survivors)
	fmt.Fprintf(os.Stderr, "Merged %d file(s) into %d result entries across %d stream(s).\n", len(files), entries, merged.Len())
	report := ingestReport{Mode: "merge", OutputFile: outputPath, EntriesWritten: entries, InputFiles: files}
	if jsonOutput {
		report.Totals = map[string]*int{"scanned": nil, "extracted": nil, "dropped": nil}
		report.Streams = sources.rows(survivors, merged)
	}
	return report.render(jsonOutput)
}
