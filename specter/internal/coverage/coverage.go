// Package coverage implements spec-coverage: traceability matrix.
//
// Pure functions. No CLI deps, no I/O.
//
// @spec spec-coverage
package coverage

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Hanalyx/specter/internal/annotation"
	"github.com/Hanalyx/specter/internal/schema"
	"github.com/Hanalyx/specter/internal/textfmt"
	"github.com/Hanalyx/specter/internal/textscan"
)

// ErrMissingResults is returned by BuildCoverageReportStrict when strict mode
// is requested with no results file. See C-20 / AC-20.
var ErrMissingResults = errors.New("--strict requires .specter-results.json — run 'specter ingest' first")

// AnnotationMatch represents annotations found in a test file.
//
// Lines maps each ac_id in ACIDs to the 1-based line number of its first
// occurrence in the source file. Used by DiagnoseSourceOnlyACs (spec-coverage
// C-28) to produce file:line precision in the source-only hint. Older
// callers that don't care about line numbers can ignore the field; ACIDs
// remains the canonical list.
type AnnotationMatch struct {
	File   string         `json:"file"`
	SpecID string         `json:"spec_id"`
	ACIDs  []string       `json:"ac_ids"`
	Lines  map[string]int `json:"lines,omitempty"`
}

// SpecCoverageEntry is coverage data for a single spec.
type SpecCoverageEntry struct {
	SpecID       string   `json:"spec_id"`
	Tier         int      `json:"tier"`
	TotalACs     int      `json:"total_acs"`
	CoveredACs   []string `json:"covered_acs"`
	UncoveredACs []string `json:"uncovered_acs"`
	// NoTestACs lists criteria carrying no source annotation at all. C-38(a):
	// a rule-1 violation is a different failure from an uncovered criterion
	// and is reported separately. Always emitted as [] rather than null, per
	// C-14's convention for arrays a consumer reads.
	NoTestACs       []string `json:"no_test_acs"`
	CoveragePct     float64  `json:"coverage_pct"`
	Threshold       int      `json:"threshold"`
	PassesThreshold bool     `json:"passes_threshold"`
	TestFiles       []string `json:"test_files"`
	// SpecFile is the path to the .spec.yaml that declared this spec.
	// Populated by the CLI after report construction (the pure builder
	// doesn't have file-path context). Used by downstream consumers that
	// want to open the source file — e.g. the VS Code coverage sidebar's
	// click-to-open on a spec node.
	SpecFile string         `json:"spec_file,omitempty"`
	Criteria []CriterionRow `json:"criteria"`
}

// CoverageReport is the full coverage result.
// StopKind names why a run stopped before it measured anything,
// spec-coverage C-10. The set is closed and lives here alone: a second
// declaration is a copy of policy that cannot know when this one changes.
type StopKind string

const (
	// StopManifestError: the manifest failed to load.
	StopManifestError StopKind = "manifest_error"
	// StopInvalidFlag: a flag value or a combination of flags is not usable.
	StopInvalidFlag StopKind = "invalid_flag"
	// StopUnknownScope: a named selection matches nothing (a --scope domain, or explain's spec or criterion ID).
	StopUnknownScope StopKind = "unknown_scope"
	// StopUnmetPrecondition: the run needs something it does not have, such as
	// a results artifact or an annotated test file.
	StopUnmetPrecondition StopKind = "unmet_precondition"
)

// StopReason says why a run produced no measurements.
//
// Two fields, both required. `kind` is what a consumer branches on and
// `message` is what a person reads; collapsing them into one string forces
// every consumer to parse prose to decide what happened.
type StopReason struct {
	Kind    StopKind `json:"kind"`
	Message string   `json:"message"`
}

type CoverageReport struct {
	Entries       []SpecCoverageEntry `json:"entries"`
	Summary       CoverageSummary     `json:"summary"`
	Tier1Evidence []Tier1Evidence     `json:"tier1_evidence,omitempty"`
	// StopReason is present only when the run stopped before measuring, C-10.
	//
	// Entries and Summary stay required and are emitted as an empty list and a
	// zeroed summary beside it. Those are uncomputed placeholders, and this
	// field is the only thing that distinguishes them from a clean empty
	// workspace, which is why a consumer must read it first.
	StopReason *StopReason `json:"stop_reason,omitempty"`
	// Nil omits the opt-in view. An explicitly requested empty view encodes as [].
	Constraints []ConstraintEvidence `json:"constraints,omitzero"`
	ParseErrors []ParseErrorEntry    `json:"parse_errors,omitempty"`
	// Verdicts carries the per-criterion classification every field above was
	// derived from, in spec order and then declaration order. It is how a
	// caller computes a guard over the same answers the report used, rather
	// than recomputing them from the specs and reaching a different one.
	//
	// Deliberately not serialized. It is an internal carrier, and adding it to
	// the JSON would change a published contract for no consumer's benefit.
	Verdicts []CriterionVerdict `json:"-"`
	// SpecCandidatesCount is the number of .spec.yaml files discovered on
	// disk before any parse was attempted. When > 0 but len(Entries) == 0,
	// the workspace has specs but none parsed — almost certainly a schema
	// mismatch, not an empty workspace. Used by downstream consumers to
	// give a targeted diagnosis instead of suggesting `specter init`.
	SpecCandidatesCount int `json:"spec_candidates_count"`
	// ParseErrorPatterns groups ParseErrors by (type, path) so downstream
	// consumers can name "all 20 specs are missing `objective`" in one
	// breath instead of 20 individual messages. Sorted by count descending.
	ParseErrorPatterns []ParseErrorPattern `json:"parse_error_patterns,omitempty"`
	// DiagnosticHints carries spec-coverage C-28 source-only hints (v0.12 /
	// GH #80). When --strict is on and an annotated AC has source-file
	// annotations but no matching .specter-results.json entry, an entry is
	// added here naming the (spec_id, ac_id, file, line). The CLI surfaces
	// these on stderr (above the table) when --strict and not --quiet, OR
	// in the JSON document when --json. Limited to the first 5 affected
	// pairs to keep CI logs compact.
	DiagnosticHints []SourceOnlyHint `json:"diagnostic_hints,omitempty"`
	// InvalidStatusWarnings carries spec-coverage C-30 (v0.13 D2)
	// diagnostics for `.specter-results.json` entries whose `status` field
	// falls outside the documented enum (passed | failed | skipped |
	// errored). Each entry names a unique unrecognized value plus the
	// number of result entries that used it. The CLI emits one stderr
	// line per entry (suppressed under --quiet) and surfaces this array
	// under --json regardless of --quiet. Populated by the CLI from
	// ResultsFile.InvalidStatuses() — the builder is pure and doesn't
	// own the results-file lifecycle.
	InvalidStatusWarnings []InvalidStatusWarning `json:"invalid_status_warnings,omitempty"`
	// ResultsValidationErrors carries every spec-coverage C-44 violation the
	// results file's streams block produced. Absent when the block is absent
	// or consistent, which is why it is omitempty: a legacy artifact must
	// marshal exactly as it did before this field existed.
	//
	// Validation records here rather than aborting, so C-10's document still
	// exists in a refusal and the gates still have something to run on.
	ResultsValidationErrors []ResultsValidationError `json:"results_validation_errors,omitempty"`
}

// MaxCoverageReportBytes caps the on-disk size of a CoverageReport JSON
// file before json.Unmarshal allocates on it. Mirrors MaxResultsFileBytes
// (16 MiB) on .specter-results.json. Defense against the same DoS class
// — a malicious or accidentally huge CoverageReport buffered fully into
// memory before decode would OOM the process. Consumed by
// `specter diff coverage` per spec-diff C-12 (v2.1.0).
const MaxCoverageReportBytes = 16 << 20 // 16 MiB

// InvalidStatusWarning names an unrecognized `status` value observed in
// `.specter-results.json` plus the number of result entries that used it.
// Spec-coverage C-30 / AC-35.
type InvalidStatusWarning struct {
	Status string `json:"status"`
	Count  int    `json:"count"`
}

// SourceOnlyHint names a (spec_id, ac_id) pair that has source-file
// annotations but no matching .specter-results.json entry — i.e., the test
// has the source comment but never produced runner-visible output that
// `specter ingest` can pick up. Spec-coverage C-28 / GH #80.
type SourceOnlyHint struct {
	SpecID string `json:"spec_id"`
	ACID   string `json:"ac_id"`
	File   string `json:"file"`
	Line   int    `json:"line"`
}

// MaxSourceOnlyHints caps the per-run hint count so a workspace with many
// annotated-but-untracked ACs doesn't drown CI logs. Per spec-coverage C-28.
const MaxSourceOnlyHints = 5

// DiagnoseSourceOnlyACs returns the (spec_id, ac_id, file, line) tuples for
// annotated ACs that have no matching entry in the results file. Used by
// `specter coverage --strict` to surface the missing-runtime-channel cause
// when a test carries source comments but no runner-visible annotation
// reaches `specter ingest`.
//
// Capped at MaxSourceOnlyHints entries; sorted by (spec_id, ac_id, file)
// for deterministic output. Restricted to ACs that actually exist in the
// provided specs — phantom AC IDs from typo'd source comments are not
// part of this diagnostic (they would just produce a noisy hint about a
// non-existent AC; the regular coverage report already catches them).
func DiagnoseSourceOnlyACs(annotations []AnnotationMatch, results *ResultsFile, specs []schema.SpecAST) []SourceOnlyHint {
	// Set of (spec_id, ac_id) that have at least one results entry.
	hasEntry := make(map[string]bool)
	if results != nil {
		for _, r := range results.Results {
			hasEntry[r.SpecID+"/"+r.ACID] = true
		}
	}

	// Set of valid AC IDs per spec.
	validACs := make(map[string]map[string]bool, len(specs))
	for i := range specs {
		s := &specs[i]
		validACs[s.ID] = make(map[string]bool, len(s.AcceptanceCriteria))
		for _, ac := range s.AcceptanceCriteria {
			validACs[s.ID][ac.ID] = true
		}
	}

	var hints []SourceOnlyHint
	added := make(map[string]bool)
	for _, ann := range annotations {
		if validACs[ann.SpecID] == nil {
			continue
		}
		for _, acID := range ann.ACIDs {
			if !validACs[ann.SpecID][acID] {
				continue
			}
			key := ann.SpecID + "/" + acID
			if hasEntry[key] || added[key] {
				continue
			}
			line := 0
			if ann.Lines != nil {
				line = ann.Lines[acID]
			}
			hints = append(hints, SourceOnlyHint{
				SpecID: ann.SpecID,
				ACID:   acID,
				File:   ann.File,
				Line:   line,
			})
			added[key] = true
		}
	}

	// Deterministic order: by (spec_id, ac_id, file).
	sort.Slice(hints, func(i, j int) bool {
		if hints[i].SpecID != hints[j].SpecID {
			return hints[i].SpecID < hints[j].SpecID
		}
		if hints[i].ACID != hints[j].ACID {
			return hints[i].ACID < hints[j].ACID
		}
		return hints[i].File < hints[j].File
	})

	if len(hints) > MaxSourceOnlyHints {
		hints = hints[:MaxSourceOnlyHints]
	}
	return hints
}

// ParseErrorEntry carries a single parse failure through --json output so
// downstream consumers (VS Code extension, CI, scripts) can render something
// useful even when the specs didn't parse. Shape mirrors parser.ParseError but
// is redeclared here to keep the coverage package free of a parser dependency.
type ParseErrorEntry struct {
	File    string `json:"file"`
	Path    string `json:"path,omitempty"`
	Type    string `json:"type,omitempty"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
}

// ParseErrorPattern is a grouping of parse errors that share the same
// (type, path) signature. When the same missing/invalid field shows up in
// many specs, it's almost always schema drift, not independent typos. The
// pattern surfaces that shape at the CLI layer so consumers don't need to
// re-group.
type ParseErrorPattern struct {
	Type        string   `json:"type"`           // e.g. "required", "enum"
	Path        string   `json:"path,omitempty"` // e.g. "spec.objective"
	Count       int      `json:"count"`          // parse errors matching the pattern, not specs (spec-coverage C-13); Files holds the distinct files
	ExampleFile string   `json:"example_file,omitempty"`
	Files       []string `json:"files,omitempty"`
}

// SortParseErrors returns a copy of the entries in a total order: by file,
// then path, then type, then message. Pure: the input slice is not mutated.
//
// The schema validator reports the failures of one file by walking a tree
// whose branches it visits in map order, so a file with three failures
// emits them in a different order on each run. That reaches `coverage
// --json` as the `parse_errors` array and breaks the byte-comparability
// C-37 requires of the document, even after the arrays C-37 names by hand
// are ordered. The four keys together are a total order, because two
// entries alike in all four are indistinguishable to a reader.
func SortParseErrors(errs []ParseErrorEntry) []ParseErrorEntry {
	if len(errs) == 0 {
		return errs
	}
	out := make([]ParseErrorEntry, len(errs))
	copy(out, errs)
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Message < out[j].Message
	})
	return out
}

// SummarizeParseErrors groups a flat list of parse errors by (type, path).
// Patterns are ranked by occurrence count. One file can contribute several
// occurrences of the same pattern.
//
// C-37: the order is total, not just by count. Ties break by type ascending
// and then by path ascending, and the file list inside each pattern is sorted
// ascending. Ordering by count alone left patterns with equal counts in map
// order, so five runs on one workspace produced five different documents.
func SummarizeParseErrors(errs []ParseErrorEntry) []ParseErrorPattern {
	if len(errs) == 0 {
		return nil
	}
	type key struct{ t, p string }
	seen := map[key]*ParseErrorPattern{}
	order := []key{}
	for _, e := range errs {
		k := key{t: e.Type, p: e.Path}
		p, ok := seen[k]
		if !ok {
			p = &ParseErrorPattern{Type: e.Type, Path: e.Path, ExampleFile: e.File}
			seen[k] = p
			order = append(order, k)
		}
		p.Count++
		// Dedupe files within the same pattern; order preserved.
		already := false
		for _, f := range p.Files {
			if f == e.File {
				already = true
				break
			}
		}
		if !already {
			p.Files = append(p.Files, e.File)
		}
	}
	out := make([]ParseErrorPattern, 0, len(order))
	for _, k := range order {
		p := *seen[k]
		sort.Strings(p.Files)
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Path < out[j].Path
	})
	return out
}

// SharedParseErrorPattern returns the first ranked pattern present in every
// file in a population of two or more files.
func SharedParseErrorPattern(patterns []ParseErrorPattern, fileCount int) *ParseErrorPattern {
	if fileCount >= 2 {
		for i := range patterns {
			if len(patterns[i].Files) == fileCount {
				return &patterns[i]
			}
		}
	}
	return nil
}

type CoverageSummary struct {
	TotalSpecs       int `json:"total_specs"`
	FullyCovered     int `json:"fully_covered"`
	PartiallyCovered int `json:"partially_covered"`
	Uncovered        int `json:"uncovered"`
	Passing          int `json:"passing"`
	Failing          int `json:"failing"`
}

// ExtractAnnotations scans test file content for @spec and @ac annotations.
//
// C-01: Supports // @spec, # @spec, * @spec
// C-02: Supports // @ac, # @ac, * @ac
// C-11 (v1.5.0): Respects multi-line string literals so `// @spec foo`
// appearing inside a TypeScript/JS template literal (backtick), a Go raw
// string (backtick), or a Python triple-quoted string is NOT treated as a
// real annotation. Previously, any line whose trimmed text began with //
// was parsed as a comment, which caused annotation bleed in any test file
// containing an example payload that happened to start with `//`.
//
// A Go file follows the Go raw string rule (C-11): a raw string ends at the
// next backtick, and a backslash inside it is ordinary text. A Go file whose
// scan ends inside a raw string still returns the annotations read before
// the string. Only specter coverage drops them, through
// ExtractAnnotationsChecked (C-53).
func ExtractAnnotations(fileContent, filePath string) []AnnotationMatch {
	matches, _ := scanAnnotations(fileContent, filePath, nil)
	return matches
}

// UnclosedRawString names a Go test file whose annotation scan reached the
// end of the file inside a raw string, and the 1-based line where that raw
// string opens.
type UnclosedRawString struct {
	File string
	Line int
}

// ExtractAnnotationsChecked is ExtractAnnotations for specter coverage
// (C-53). When the scan of a Go file ends inside a raw string, it returns no
// annotations and names the line where the raw string opens, because a scan
// that lost its place gives no reliable evidence. An unclosed TypeScript
// template literal or Python triple-quoted string is outside C-53 and
// returns its annotations as before.
func ExtractAnnotationsChecked(fileContent, filePath string) ([]AnnotationMatch, *UnclosedRawString) {
	matches, open := scanAnnotations(fileContent, filePath, nil)
	if open != nil {
		return nil, open
	}
	return matches, nil
}

// ExtractEvidenceAnnotations retains every source location for a scoped report.
// Ordinary coverage needs just one annotation per file and criterion, but two
// tests in the same file may independently link to the same requirement.
func ExtractEvidenceAnnotations(content, path string) ([]AnnotationMatch, *UnclosedRawString) {
	var links []AnnotationMatch
	matches, open := scanAnnotations(content, path, func(spec, ac string, line int) {
		links = append(links, AnnotationMatch{File: path, SpecID: spec, ACIDs: []string{ac}, Lines: map[string]int{ac: line}})
	})
	if open != nil {
		return nil, open
	}
	// A spec-only marker still contributes to workspace annotation discovery.
	for _, match := range matches {
		if len(match.ACIDs) == 0 {
			links = append(links, match)
		}
	}
	return links, nil
}

// scanAnnotations reads the annotations in one test file. For a Go file
// whose scan ends inside a raw string, it also reports where that string
// opens.
func scanAnnotations(fileContent, filePath string, observe func(string, string, int)) ([]AnnotationMatch, *UnclosedRawString) {
	matchMap := make(map[string]map[string]bool)
	// lineMap[spec_id][ac_id] → 1-based line number of the first @ac
	// occurrence for that pair. Spec-coverage C-28 (v0.12 / GH #80) uses
	// this to surface file:line precision in source-only hints.
	lineMap := make(map[string]map[string]int)

	// Parse the original text so the shared grammar retains CRLF boundaries
	// and treats a lone final carriage return as candidate content.
	records := annotation.Source(fileContent).Records
	recordIndex := 0
	lines := strings.Split(fileContent, "\n")
	var currentSpecID string

	// A Go file is read with Go's raw string and block comment rules, and a
	// TypeScript or JavaScript file with its regex literal and block comment
	// rules (C-11). rawOpenLine is the line where the open Go raw string
	// starts (C-53).
	var state textscan.State
	lang := textscan.LangOf(filePath)
	rawOpenLine := 0

	for i, line := range lines {
		lineNum := i + 1
		var record annotation.Record
		if recordIndex < len(records) && records[recordIndex].Line == lineNum {
			record = records[recordIndex]
			recordIndex++
		}
		trimmed := strings.TrimSpace(line)
		isCommentLine := !state.InString() && (strings.HasPrefix(trimmed, "//") ||
			strings.HasPrefix(trimmed, "#") ||
			strings.HasPrefix(trimmed, "*"))

		if isCommentLine {
			switch record.Tag {
			case "spec":
				// Recognition is independent of validity: an explicit invalid or
				// empty selection clears ownership without losing prior evidence.
				currentSpecID = ""
				if len(record.Raw) > 0 && record.Valid[0] {
					currentSpecID = record.Raw[0]
					if matchMap[currentSpecID] == nil {
						matchMap[currentSpecID] = make(map[string]bool)
						lineMap[currentSpecID] = make(map[string]int)
					}
				}
			case "ac":
				if currentSpecID != "" {
					for j, acID := range record.Raw {
						if !record.Valid[j] {
							continue
						}
						if observe != nil {
							observe(currentSpecID, acID, lineNum)
						}
						matchMap[currentSpecID][acID] = true
						// First occurrence wins, including after reselecting a spec.
						if _, seen := lineMap[currentSpecID][acID]; !seen {
							lineMap[currentSpecID][acID] = lineNum
						}
					}
				}
			}
		}

		if lang != textscan.Neutral {
			// Go and TS/JS comment lines are walked too. A block comment's
			// end must be seen, and a line that starts with `*` or `#` may be
			// code: a Go pointer assignment, a TS/JS multiplication or a
			// private field. A recognized annotation line is comment text and
			// opens nothing. In Go any backtick inside a raw string closes it,
			// so a raw string still open after a line that has a backtick
			// opened on that line.
			wasRaw := state.Backtick
			if isCommentLine && record.Tag != "" {
				state = textscan.AfterComment(line, lang, state)
			} else {
				state = textscan.Scan(line, lang, state)
			}
			if lang == textscan.Go && state.Backtick && (!wasRaw || strings.Contains(line, "`")) {
				rawOpenLine = lineNum
			}
			continue
		}
		// Line comments consume the rest of the line in all supported
		// languages (//, #) and we don't flip multi-line string state
		// inside JSDoc (*) blocks — so the string-literal scanner can
		// skip this line entirely.
		if !isCommentLine {
			state = textscan.Scan(line, lang, state)
		}
	}

	var results []AnnotationMatch
	for specID, acSet := range matchMap {
		var acIDs []string
		for id := range acSet {
			acIDs = append(acIDs, id)
		}
		// Snapshot the line map for this spec; nil if unused so existing
		// callers serializing the struct without lines still see omitempty.
		var linesCopy map[string]int
		if len(lineMap[specID]) > 0 {
			linesCopy = make(map[string]int, len(lineMap[specID]))
			for k, v := range lineMap[specID] {
				linesCopy[k] = v
			}
		}
		results = append(results, AnnotationMatch{
			File:   filePath,
			SpecID: specID,
			ACIDs:  acIDs,
			Lines:  linesCopy,
		})
	}

	if lang == textscan.Go && state.Backtick {
		return results, &UnclosedRawString{File: filePath, Line: rawOpenLine}
	}
	return results, nil
}

// BuildCoverageReport creates a coverage report from specs and test annotations.
//
// C-03: Reports coverage as percentage.
// C-04: Flags specs below tier threshold.
// C-05: Pure function.
func BuildCoverageReport(specs []schema.SpecAST, annotations []AnnotationMatch, thresholds map[int]int) *CoverageReport {
	return BuildCoverageReportWithResults(specs, annotations, thresholds, nil)
}

// BuildCoverageReportStrict is like BuildCoverageReportWithResults but applies
// v0.10 --strict semantics across all tiers: any annotated AC whose result
// status is not "passed" (including "unknown" = no entry) is reported as
// uncovered. Under strict=true, a nil results file is a hard error. An empty
// results file (parseable, zero entries) is NOT an error — it will demote
// every annotated AC, which is correct; the CLI emits a self-diagnosing
// warning (C-22) before the report so operators see why.
//
// scopedSpecs, when non-nil and non-empty, narrows --strict's demand to the
// specs in the set (C-23). Specs outside the set fall back to v0.9 boolean-
// passed semantics (tier 1 needs a passing result, tier 2/3 annotation alone).
// nil or empty scopedSpecs = original behavior (all specs under strict).
//
// C-19 / C-20 / C-22 / C-23 / AC-19 / AC-20 / AC-23 / AC-24.
func BuildCoverageReportStrict(specs []schema.SpecAST, annotations []AnnotationMatch, thresholds map[int]int, results *ResultsFile, strict bool, scopedSpecs map[string]bool) (*CoverageReport, error) {
	if strict && results == nil {
		return nil, ErrMissingResults
	}
	if !strict {
		return BuildCoverageReportWithResults(specs, annotations, thresholds, results), nil
	}
	return buildCoverageReportCore(specs, annotations, thresholds, results,
		ClassifyMode{Strict: true, ScopedSpecs: scopedSpecs}), nil
}

// BuildCoverageReportWithResults is like BuildCoverageReport but additionally
// enforces pass-rate-aware coverage for Tier 1 specs:
// a Tier 1 AC is covered only if the annotation exists AND the result entry passed.
//
// C-07: Pass-rate-aware coverage for Tier 1
func BuildCoverageReportWithResults(specs []schema.SpecAST, annotations []AnnotationMatch, thresholds map[int]int, results *ResultsFile) *CoverageReport {
	return buildCoverageReportCore(specs, annotations, thresholds, results, ClassifyMode{})
}

// BuildCoverageReportMode is the entry point that carries the full
// ClassifyMode, including zero-tolerance. The three older constructors are
// wrappers over it and stay for callers that do not need the mode.
//
// C-39: zero-tolerance reaches classification here rather than through a
// second pass over the finished report, which is what roadmap item 1C removed.
// A nil results file under Strict is the same hard error C-20 describes.
func BuildCoverageReportMode(specs []schema.SpecAST, annotations []AnnotationMatch, thresholds map[int]int, results *ResultsFile, mode ClassifyMode) (*CoverageReport, error) {
	if mode.Strict && results == nil {
		return nil, ErrMissingResults
	}
	return buildCoverageReportCore(specs, annotations, thresholds, results, mode), nil
}

func buildCoverageReportCore(specs []schema.SpecAST, annotations []AnnotationMatch, thresholds map[int]int, results *ResultsFile, mode ClassifyMode) *CoverageReport {
	// Group annotations by spec ID
	type annotationsForSpec struct {
		files          map[string]bool
		criterionFiles map[string][]string
	}
	annotBySpec := make(map[string]*annotationsForSpec)
	for _, ann := range annotations {
		entry := annotBySpec[ann.SpecID]
		if entry == nil {
			entry = &annotationsForSpec{files: map[string]bool{}, criterionFiles: map[string][]string{}}
			annotBySpec[ann.SpecID] = entry
		}
		entry.files[ann.File] = true
		for _, id := range ann.ACIDs {
			entry.criterionFiles[id] = append(entry.criterionFiles[id], ann.File)
		}
	}

	report := &CoverageReport{}

	for _, spec := range specs {
		// Every declared AC counts toward coverage, including gap: true. An
		// unreviewed reverse-compiled spec must fail coverage until a human
		// triages its gaps, otherwise the source-of-truth invariant is broken
		// (a 100%-gap spec would silently pass with zero captured intent).
		ann := annotBySpec[spec.ID]
		var criterionFiles map[string][]string
		if ann != nil {
			criterionFiles = ann.criterionFiles
		}
		// C-14 (v1.7.0): initialize as empty slices so JSON marshals `[]`,
		// not `null`, for entries where one side ends up empty (e.g.
		// 100%-covered spec has zero uncovered ACs). Downstream TS
		// consumers declare these as non-nullable arrays.
		coveredACs := []string{}
		uncoveredACs := []string{}
		// C-39 / roadmap 1C: one verdict per criterion, and one function
		// deciding what it means. The covered and uncovered lists are built by
		// walking the verdicts in declaration order, so a criterion demoted
		// under zero-tolerance lands where it was declared rather than
		// appended after the rest (AC-64).
		verdicts := buildVerdictsWithFiles(spec, criterionFiles, results, mode)
		report.Verdicts = append(report.Verdicts, verdicts...)

		if mode.Strict && results == nil {
			continue
		}

		noTestACs := []string{}
		criteria := make([]CriterionRow, 0, len(verdicts))
		for _, v := range verdicts {
			// C-38(a): rule 1 asks only whether a test exists. It is
			// evaluated for every spec; the CLI decides what to do with it
			// based on whether an annotation block is declared.
			if !v.HasAnnotation {
				noTestACs = append(noTestACs, v.ACID)
			}
			row := v.Row(mode, false)
			criteria = append(criteria, row)
			if row.Status == "covered" {
				coveredACs = append(coveredACs, v.ACID)
			} else {
				uncoveredACs = append(uncoveredACs, v.ACID)
			}
		}

		totalACs := len(spec.AcceptanceCriteria)
		coveragePct := CoveragePercent(len(coveredACs), totalACs)

		// C-06: Per-spec threshold override.
		//
		// C-36: presence decides whether an override applies, not a
		// greater-than-zero test. A declared 0 means zero at both layers.
		// The tier map is read with comma-ok for the same reason: a manifest
		// setting settings.coverage.tier2 to 0 used to fall through to the
		// built-in default. The !ok branch keeps the historical flat fallback
		// for a tier the map does not name at all.
		threshold, ok := thresholds[spec.Tier]
		if !ok {
			threshold = 80
		}
		// CoverageThresholdSet is only populated by the parser. Specs built in
		// process (tests, the reverse compiler) leave it false, so the
		// greater-than-zero test still honors an override set by hand.
		if hasThresholdOverride(spec) {
			threshold = spec.CoverageThreshold
		}

		// C-37: test_files ascending by path. The set is built from a map, so
		// without the sort the array carries map iteration order and two runs
		// on an unchanged workspace emit different documents.
		testFiles := []string{}
		if ann != nil {
			for f := range ann.files {
				testFiles = append(testFiles, f)
			}
			sort.Strings(testFiles)
		}

		// Schema requires minItems: 1 for acceptance_criteria, so totalACs
		// should always be >= 1. Guard against empty just in case (defensive,
		// not a supported path).
		passesThreshold := totalACs == 0 || coveragePct >= float64(threshold)

		entry := SpecCoverageEntry{
			SpecID:          spec.ID,
			Tier:            spec.Tier,
			TotalACs:        totalACs,
			CoveredACs:      coveredACs,
			UncoveredACs:    uncoveredACs,
			NoTestACs:       noTestACs,
			Criteria:        criteria,
			CoveragePct:     coveragePct,
			Threshold:       threshold,
			PassesThreshold: passesThreshold,
			TestFiles:       testFiles,
		}
		report.Entries = append(report.Entries, entry)

		switch {
		case coveragePct == 100:
			report.Summary.FullyCovered++
		case coveragePct > 0:
			report.Summary.PartiallyCovered++
		default:
			report.Summary.Uncovered++
		}

		if entry.PassesThreshold {
			report.Summary.Passing++
		} else {
			report.Summary.Failing++
		}
	}

	report.Summary.TotalSpecs = len(specs)

	// C-44, in the core rather than in a constructor. The annotation path
	// reaches the builder through a different constructor than the two ladder
	// paths, so a rule added one level up would reach two modes of three while
	// a surface count still read four. That is annotation gate enforcement one layer
	// down, and spec-sync AC-20 exists to keep it from happening again.
	report.ResultsValidationErrors = ValidateStreams(results)

	return report
}

// DependencyCoverageWarning is emitted when a spec's dependency has uncovered ACs.
type DependencyCoverageWarning struct {
	Kind         string   // "dependency_coverage"
	Severity     string   // "warning"
	SpecID       string   // the spec that has the failing dependency
	DependsOn    string   // the dependency spec ID
	UncoveredACs []string // uncovered ACs in the dependency
	Message      string
}

// DepEdge represents a directed dependency edge (From depends on To).
type DepEdge struct {
	From string
	To   string
}

// CheckDependencyCoverage checks whether any spec's dependencies have uncovered ACs.
// It takes edges as simple From/To pairs to avoid importing the resolver package.
//
// C-08: dependency_coverage warnings
func CheckDependencyCoverage(edges []DepEdge, report *CoverageReport) []DependencyCoverageWarning {
	// Build lookup map from specID -> coverage entry
	coverageByID := make(map[string]*SpecCoverageEntry)
	for i := range report.Entries {
		coverageByID[report.Entries[i].SpecID] = &report.Entries[i]
	}

	var warnings []DependencyCoverageWarning
	for _, edge := range edges {
		dep, ok := coverageByID[edge.To]
		if !ok || dep.PassesThreshold {
			continue
		}
		warnings = append(warnings, DependencyCoverageWarning{
			Kind:         "dependency_coverage",
			Severity:     "warning",
			SpecID:       edge.From,
			DependsOn:    edge.To,
			UncoveredACs: dep.UncoveredACs,
			Message: fmt.Sprintf(
				"spec %q depends on %q which has %d uncovered AC(s): %s",
				edge.From, edge.To, len(dep.UncoveredACs), strings.Join(dep.UncoveredACs, ", "),
			),
		})
	}
	return warnings
}

// ---------------------------------------------------------------------------
// v1.8.0 — table output UX helpers
// ---------------------------------------------------------------------------

// specCoverageBucket groups an entry for display-sort. 0 = failing below
// threshold, 1 = partial (below 100% but above threshold, "PASS" status),
// 2 = fully covered at 100%. Sort order is bucket asc, tier desc.
func specCoverageBucket(e SpecCoverageEntry) int {
	if e.CoveragePct >= 100 {
		return 2
	}
	if !e.PassesThreshold {
		return 0
	}
	return 1
}

// SortCoverageEntriesForDisplay returns a copy of entries sorted worst-first
// for human-readable table rendering: failing → partial → 100%, with tier
// descending within each bucket so T1 (highest risk) surfaces above T3.
// Implements C-15. Pure: the input slice is not mutated.
func SortCoverageEntriesForDisplay(entries []SpecCoverageEntry) []SpecCoverageEntry {
	out := make([]SpecCoverageEntry, len(entries))
	copy(out, entries)
	// Simple selection-style stable sort for determinism; O(n²) is fine at
	// the scales Specter targets (thousands of specs is already large, and
	// the sort runs once per `specter coverage`).
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			bi, bj := specCoverageBucket(out[j]), specCoverageBucket(out[j-1])
			if bi < bj {
				out[j-1], out[j] = out[j], out[j-1]
				continue
			}
			if bi == bj && out[j].Tier < out[j-1].Tier {
				out[j-1], out[j] = out[j], out[j-1]
				continue
			}
			break
		}
	}
	return out
}

// BuildSummaryHeader produces the multi-line header block rendered above the
// coverage table. Implements C-16. Pure.
//
//	Spec Coverage Report — N specs · P% avg coverage
//	  Tier K: X/Y passing (Z%)
//	  ...
//
// Tiers with zero specs are omitted. Avg coverage is the exact arithmetic mean
// of per-spec CoveragePct values (not weighted by AC count, which matches what
// the old footer was effectively reporting).
//
// C-35(e): the average goes through FormatMeanCoveragePct, so the header
// never disagrees with the Coverage column below it. It used to round while
// the column floored, which read as 67% above a row of 66%. The header is not
// a per-spec value, so it has its own rule and its own formatter.
func BuildSummaryHeader(report *CoverageReport) string {
	entries := report.Entries
	if len(entries) == 0 {
		return "Spec Coverage Report — 0 specs"
	}
	pcts := make([]float64, 0, len(entries))
	byTier := map[int]*struct{ total, passing int }{}
	for _, e := range entries {
		pcts = append(pcts, e.CoveragePct)
		t := byTier[e.Tier]
		if t == nil {
			t = &struct{ total, passing int }{}
			byTier[e.Tier] = t
		}
		t.total++
		if e.PassesThreshold {
			t.passing++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Spec Coverage Report — %d specs · %s avg coverage\n", len(entries), FormatMeanCoveragePct(pcts))
	for tier := 1; tier <= 3; tier++ {
		t := byTier[tier]
		if t == nil {
			continue
		}
		pct := 0
		if t.total > 0 {
			pct = int(float64(t.passing) / float64(t.total) * 100)
		}
		fmt.Fprintf(&b, "  Tier %d: %d/%d passing (%d%%)\n", tier, t.passing, t.total, pct)
	}
	return b.String()
}

// FilterFailing returns the subset of entries below 100% coverage — whether
// below threshold ("FAIL") or partial but above threshold ("PASS"). Implements
// the selection half of C-17. Pure.
func FilterFailing(entries []SpecCoverageEntry) []SpecCoverageEntry {
	out := make([]SpecCoverageEntry, 0, len(entries))
	for _, e := range entries {
		if e.CoveragePct < 100 {
			out = append(out, e)
		}
	}
	return out
}

// maxSpecIDDisplayLen is the cap enforced by the default table. Spec IDs
// longer than this are truncated to maxLen-1 characters plus an ellipsis so
// subsequent columns stay aligned. Implements C-18.
const maxSpecIDDisplayLen = 40

// TruncateSpecID trims a spec ID to maxLen characters, replacing the trailing
// character with `…` when truncation was needed. Pure.
func TruncateSpecID(id string, maxLen int) string {
	if maxLen < 2 {
		return id
	}
	return textfmt.Truncate(id, maxLen, "…")
}

// DisplaySpecID is the default-cap convenience wrapper.
func DisplaySpecID(id string) string {
	return TruncateSpecID(id, maxSpecIDDisplayLen)
}
