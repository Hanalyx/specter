// @spec spec-classify
package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/Hanalyx/specter/internal/textfmt"
	"github.com/spf13/cobra"
)

const (
	exitForbiddenBucket = 11
	exitCompareFailure  = 12
)

var pushBucketOrder = []string{"test", "spec", "doc", "implementation", "other"}

type pushBucket struct {
	Count int      `json:"count"`
	Files []string `json:"files"`
}

type pushRangeReport struct {
	Buckets          map[string]pushBucket         `json:"buckets"`
	FormattingOnly   []string                      `json:"formatting_only"`
	ForbiddenBuckets []string                      `json:"forbidden_buckets"`
	CompareFailures  []manifest.PushCompareFailure `json:"compare_failures"`
}

func classifyCmd() *cobra.Command {
	var jsonOutput bool
	var forbid []string
	cmd := &cobra.Command{
		Use:   "classify BASE..HEAD",
		Short: "List changed paths by pre-push bucket",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return refuseCoverage(jsonOutput, false, coverage.StopInvalidFlag, "classify requires exactly one BASE..HEAD range")
			}
			rev := args[0]
			base, head, ok := strings.Cut(rev, "..")
			if !ok || base == "" || head == "" || strings.Contains(rev, "...") || strings.Contains(head, "..") {
				return refuseCoverage(jsonOutput, false, coverage.StopInvalidFlag, fmt.Sprintf("invalid range %q: expected BASE..HEAD", rev))
			}
			selected := make(map[string]bool)
			for _, list := range forbid {
				for name := range strings.SplitSeq(list, ",") {
					if !slices.Contains(pushBucketOrder, name) {
						return refuseCoverage(jsonOutput, false, coverage.StopInvalidFlag,
							fmt.Sprintf("invalid bucket %q in --forbid %q: choose from %s", name, list, strings.Join(pushBucketOrder, ", ")))
					}
					selected[name] = true
				}
			}
			base, err := classifyCommit(base)
			if err != nil {
				return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, err.Error())
			}
			head, err = classifyCommit(head)
			if err != nil {
				return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, err.Error())
			}
			changes, err := gitDiffChanges(base, head)
			if err != nil {
				return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition, fmt.Sprintf("cannot list changes in %s: %v", rev, err))
			}
			var invalidPaths []string
			for _, change := range changes {
				if !utf8.ValidString(change.Path) {
					invalidPaths = append(invalidPaths, strconv.QuoteToASCII(change.Path))
				}
			}
			if len(invalidPaths) > 0 {
				slices.Sort(invalidPaths)
				return refuseCoverage(jsonOutput, false, coverage.StopUnmetPrecondition,
					"changed paths contain invalid UTF-8: "+strings.Join(invalidPaths, ", "))
			}
			// Only the hook's verdict uses the annotation delta from the unified diff.
			report := newPushRangeReport(manifest.SummarizePushDiff(changes, ""), selected)
			if err := report.render(cmd.OutOrStdout(), jsonOutput); err != nil {
				return fmt.Errorf("write classify report: %w", err)
			}
			if len(report.CompareFailures) > 0 {
				os.Exit(exitCompareFailure)
			}
			if len(report.ForbiddenBuckets) > 0 {
				os.Exit(exitForbiddenBucket)
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		// Cobra stops at the first error. Recover the format from the full
		// command arguments, including options after the one it rejected.
		_, args, _ := cmd.Root().Find(os.Args[1:])
		return refuseCoverage(classifyJSONRequested(args), false, coverage.StopInvalidFlag, err.Error())
	})
	cmd.Flags().StringArrayVar(&forbid, "forbid", nil, "Refuse changes in these comma-separated buckets")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Write the range report as JSON")
	return cmd
}

func classifyJSONRequested(args []string) bool {
	enabled := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			return enabled
		case "--forbid":
			i++ // The next argument is the selector, even if it starts with "--".
		case "--json":
			enabled = true
		default:
			if value, ok := strings.CutPrefix(args[i], "--json="); ok {
				if parsed, err := strconv.ParseBool(value); err == nil {
					enabled = parsed
				}
			}
		}
	}
	return enabled
}

func classifyCommit(rev string) (string, error) {
	out, err := exec.Command("git", "rev-parse", "--verify", "--end-of-options", rev).Output()
	if err == nil {
		// A :/message search would treat the peel suffix as part of its pattern.
		id := strings.TrimSpace(string(out))
		out, err = exec.Command("git", "rev-parse", "--verify", "--end-of-options", id+"^{commit}").Output()
	}
	if err != nil {
		return "", fmt.Errorf("cannot resolve commit %q: %w", rev, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// Sort the measured lists for the public report, independent of Git's diff order.
func newPushRangeReport(s manifest.PushDiffSummary, selected map[string]bool) pushRangeReport {
	report := pushRangeReport{
		Buckets:          make(map[string]pushBucket),
		FormattingOnly:   append([]string{}, s.FormattingOnly...),
		ForbiddenBuckets: []string{},
		CompareFailures:  append([]manifest.PushCompareFailure{}, s.FailureDetails...),
	}
	slices.Sort(report.FormattingOnly)
	slices.SortFunc(report.CompareFailures, func(a, b manifest.PushCompareFailure) int { return cmp.Compare(a.Path, b.Path) })
	files := map[string][]string{
		"test": s.TestFilesChanged, "spec": s.SpecFilesChanged, "doc": s.DocFilesChanged,
		"implementation": s.ImplFilesChanged, "other": s.OtherFilesChanged,
	}
	for _, name := range pushBucketOrder {
		paths := append([]string{}, files[name]...)
		slices.Sort(paths)
		report.Buckets[name] = pushBucket{Count: len(paths), Files: paths}
		if selected[name] && len(paths) > 0 {
			report.ForbiddenBuckets = append(report.ForbiddenBuckets, name)
		}
	}
	return report
}

func (r pushRangeReport) render(out io.Writer, jsonOutput bool) error {
	if jsonOutput {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	// Flush returns the first buffered write error, including one from an earlier line.
	w := bufio.NewWriter(out)
	for _, name := range pushBucketOrder {
		row := r.Buckets[name]
		fmt.Fprintf(w, "%s: %d\n", name, row.Count)
		for _, path := range row.Files {
			fmt.Fprintf(w, "  - %s\n", textfmt.SingleLine(path))
		}
	}
	fmt.Fprintln(w, "formatting_only:")
	for _, path := range r.FormattingOnly {
		fmt.Fprintf(w, "  - %s\n", textfmt.SingleLine(path))
	}
	fmt.Fprintf(w, "forbidden_buckets: %s\n", strings.Join(r.ForbiddenBuckets, ", "))
	fmt.Fprintln(w, "compare_failures:")
	for _, f := range r.CompareFailures {
		fmt.Fprintf(w, "  - %s: %s\n", textfmt.SingleLine(f.Path), textfmt.SingleLine(f.Reason))
	}
	return w.Flush()
}
