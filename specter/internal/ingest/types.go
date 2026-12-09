// Package ingest consumes CI-native test output formats (JUnit XML, go test
// -json) and converts them into the .specter-results.json shape that
// spec-coverage reads under --strict mode.
//
// The package is pure — parsers take []byte, writers take paths. cmd/specter
// is the thin I/O wrapper. (spec-ingest C-06)
//
// @spec spec-ingest
package ingest

// Status is the outcome of a single test relative to an acceptance criterion.
// Values follow spec-ingest C-05.
type Status string

const (
	StatusPassed  Status = "passed"
	StatusFailed  Status = "failed"
	StatusSkipped Status = "skipped"
	StatusErrored Status = "errored"
)

// TestResult is a single (spec, AC) → status mapping extracted from a runner's
// output. Tests that don't map to a (spec, AC) pair are dropped at parse time
// (C-04), so every TestResult has both SpecID and ACID populated.
type TestResult struct {
	SpecID string
	ACID   string
	Status Status
	Name   string // original test name, for diagnostics

	// Stream names the body of evidence this result came from. Empty means
	// DefaultStream. spec-coverage C-41: the label is opaque, so nothing here
	// branches on its value.
	Stream string
}

// DefaultStream is what a result with no stream label belongs to, matching
// spec-coverage C-41 so a file written here and a file read there agree.
const DefaultStream = "default"

// StreamOf resolves the empty label to DefaultStream. Callers compare through
// this rather than the raw field, or an unlabeled result and one naming
// default explicitly would merge as two streams instead of one.
func (r TestResult) StreamOf() string {
	if r.Stream == "" {
		return DefaultStream
	}
	return r.Stream
}

// worstOrder ranks statuses from best (passed) to worst (errored). MergeResults
// picks the worst when multiple results collide on the same (spec, AC) pair.
// C-08.
var worstOrder = map[Status]int{
	StatusPassed:  0,
	StatusSkipped: 1,
	StatusFailed:  2,
	StatusErrored: 3,
}

// RunnerFile holds the test occurrences observed before criterion pairs are merged.
// One completed case may select several pairs but contributes just one test name.
type RunnerFile struct {
	Results               []TestResult
	ExtractedTests        []string
	DroppedTests          []string
	ZeroTestEventPackages int
	// Interrupted lists the Go tests that started and never finished
	// (spec-ingest C-24), in the order of the run events that opened them.
	// They are also counted in ExtractedTests or DroppedTests.
	Interrupted []InterruptedTest
}

// InterruptedTest names a Go test whose run event had no later terminal
// event for the same (Package, Test) before the end of its input file.
type InterruptedTest struct {
	Package string
	Test    string
}

func (f RunnerFile) Scanned() int {
	return len(f.ExtractedTests) + len(f.DroppedTests)
}

func (f *RunnerFile) record(name string, selected []TestResult) {
	if len(selected) == 0 {
		f.DroppedTests = append(f.DroppedTests, name)
		return
	}
	f.ExtractedTests = append(f.ExtractedTests, name)
	f.Results = append(f.Results, selected...)
}
