// Go tests that the runner cut off before a terminal event are recorded as
// errored for the criteria they select.
//
// The inputs are saved go test -json captures in
// testdata/ingest-go-interrupted. generate.sh there records how each one was
// produced; these tests never run the go toolchain.
//
// @spec spec-ingest
package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const interruptedFixtures = "../../testdata/ingest-go-interrupted"

// interruptedCapture returns the saved runner.json for a case after checking
// that the saved go exit code is the one the criterion states.
func interruptedCapture(t *testing.T, name string, wantGoExit int) string {
	t.Helper()
	dir := filepath.Join(interruptedFixtures, name)
	exitText, err := os.ReadFile(filepath.Join(dir, "go.exit"))
	if err != nil {
		t.Fatalf("read %s/go.exit: %v", name, err)
	}
	goExit, err := strconv.Atoi(strings.TrimSpace(string(exitText)))
	if err != nil || goExit != wantGoExit {
		t.Fatalf("fixture %s: saved go exit %q, want %d", name, exitText, wantGoExit)
	}
	data, err := os.ReadFile(filepath.Join(dir, "runner.json"))
	if err != nil {
		t.Fatalf("read %s/runner.json: %v", name, err)
	}
	return string(data)
}

// truncatedAllPass builds the eof_truncation input: the all_pass capture up
// to and including the first output event of TestCases/demo-spec/AC-01/problem.
func truncatedAllPass(t *testing.T) string {
	t.Helper()
	full := interruptedCapture(t, "all_pass", 0)
	var kept strings.Builder
	for line := range strings.SplitAfterSeq(full, "\n") {
		kept.WriteString(line)
		var ev struct{ Action, Test string }
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.Action == "output" && ev.Test == "TestCases/demo-spec/AC-01/problem" {
			return kept.String()
		}
	}
	t.Fatal("fixture all_pass: no output event for TestCases/demo-spec/AC-01/problem")
	return ""
}

// interruptedWorkspace copies a saved case (module source, runner.json and
// go.exit) into a fresh directory outside any tree that holds a specter.yaml.
func interruptedWorkspace(t *testing.T, name string, wantGoExit int) string {
	t.Helper()
	interruptedCapture(t, name, wantGoExit)
	src := filepath.Join(interruptedFixtures, name)
	dir := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		writeRawFile(t, dir, filepath.ToSlash(rel), string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("copy fixture %s: %v", name, err)
	}
	return dir
}

// ingestSummary is the C-09 summary line.
func ingestSummary(scanned, extracted, dropped int) string {
	return fmt.Sprintf("Scanned %d test cases; extracted %d (spec_id, ac_id) pairs; dropped %d with no runner-visible annotation.", scanned, extracted, dropped)
}

// interruptedWarning is the C-24 stderr line for one interrupted test.
func interruptedWarning(pkg, test string) string {
	return fmt.Sprintf("warn: test %q in package %q started but did not finish; counted as errored", test, pkg)
}

// readResultsFile decodes a results file into its results and streams arrays.
func readResultsFile(t *testing.T, path string) (results, streams []any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read results: %v", err)
	}
	var doc struct {
		Results []any `json:"results"`
		Streams []any `json:"streams"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode results: %v\n%s", err, data)
	}
	return doc.Results, doc.Streams
}

// projectResults keeps only the named keys of each result object.
func projectResults(results []any, keys ...string) []map[string]any {
	out := make([]map[string]any, 0, len(results))
	for _, r := range results {
		obj, _ := r.(map[string]any)
		row := map[string]any{}
		for _, k := range keys {
			if v, ok := obj[k]; ok {
				row[k] = v
			}
		}
		out = append(out, row)
	}
	return out
}

// runIngest runs `ingest` with args in dir and requires exit 0. It returns the
// stderr lines.
func runIngest(t *testing.T, dir string, args ...string) []string {
	t.Helper()
	out, errOut, code := runCLISplit(t, dir, append([]string{"ingest"}, args...)...)
	if code != 0 {
		t.Fatalf("ingest %v exit %d, want 0\nstdout:\n%s\nstderr:\n%s", args, code, out, errOut)
	}
	return outputLines(errOut)
}

// checkSummary asserts that stderr holds the summary line exactly once.
func checkSummary(t *testing.T, stderr []string, want string) int {
	t.Helper()
	at, count := -1, 0
	for i, line := range stderr {
		if line == want {
			at = i
			count++
		}
	}
	if count != 1 {
		t.Errorf("stderr holds the summary %q %d time(s), want 1:\n%s", want, count, strings.Join(stderr, "\n"))
	}
	return at
}

// checkInterruptedWarnings asserts that the C-24 warning lines on stderr are
// exactly want, in order, in one block after the summary line.
func checkInterruptedWarnings(t *testing.T, stderr []string, summaryAt int, want []string) {
	t.Helper()
	var got []string
	first, last := -1, -1
	for i, line := range stderr {
		if strings.HasPrefix(line, "warn: test ") && strings.HasSuffix(line, " started but did not finish; counted as errored") {
			got = append(got, line)
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("interrupted-test warnings =\n%q\nwant\n%q\nstderr:\n%s", got, want, strings.Join(stderr, "\n"))
		return
	}
	if len(want) == 0 {
		return
	}
	if last-first+1 != len(want) {
		t.Errorf("interrupted-test warnings are not one block:\n%s", strings.Join(stderr, "\n"))
	}
	if summaryAt < 0 || first < summaryAt {
		t.Errorf("interrupted-test warnings do not follow the summary line:\n%s", strings.Join(stderr, "\n"))
	}
}

// @ac AC-49
func TestIngestGoInterruptedErrored(t *testing.T) {
	const pkg = "example.com/repro"
	standard := []string{
		interruptedWarning(pkg, "TestCases"),
		interruptedWarning(pkg, "TestCases/demo-spec/AC-01/problem"),
	}
	cases := []struct {
		name     string
		warnings []string
	}{
		{"timeout", standard},
		{"background_panic", standard},
		{"os_exit", standard},
		{"duplicate_os_exit", []string{
			interruptedWarning(pkg, "TestCases"),
			interruptedWarning(pkg, "TestCases/demo-spec/AC-01#01"),
		}},
		{"eof_truncation", standard},
	}
	for _, tc := range cases {
		t.Run("spec-ingest/AC-49/"+tc.name, func(t *testing.T) {
			var dir string
			if tc.name == "eof_truncation" {
				dir = interruptedWorkspace(t, "all_pass", 0)
				writeRawFile(t, dir, "runner.json", truncatedAllPass(t))
			} else {
				dir = interruptedWorkspace(t, tc.name, 1)
			}
			stderr := runIngest(t, dir, "--go-test", "runner.json", "--output", "out.json")

			results, _ := readResultsFile(t, filepath.Join(dir, "out.json"))
			want := []any{map[string]any{"spec_id": "demo-spec", "ac_id": "AC-01", "status": "errored", "passed": false}}
			if !reflect.DeepEqual(results, want) {
				t.Errorf("results = %#v, want %#v", results, want)
			}
			at := checkSummary(t, stderr, ingestSummary(3, 1, 1))
			checkInterruptedWarnings(t, stderr, at, tc.warnings)
		})
	}
}

// @ac AC-50
func TestIngestGoInterruptedAttribution(t *testing.T) {
	type row struct{ ac, status string }
	cases := []struct {
		name                        string
		pkg                         string
		results                     []row
		scanned, extracted, dropped int
		interrupted                 []string
	}{
		{"different_ac", "example.com/repro", []row{{"AC-01", "passed"}, {"AC-02", "errored"}}, 3, 2, 1,
			[]string{"TestCases", "TestCases/demo-spec/AC-02/problem"}},
		{"parallel_with_skip", "example.com/repro", []row{{"AC-01", "passed"}, {"AC-02", "errored"}, {"AC-03", "skipped"}}, 4, 3, 1,
			[]string{"TestCases", "TestCases/demo-spec/AC-02/slow"}},
		{"body_annotated", "example.com/repro", []row{{"AC-01", "passed"}, {"AC-02", "errored"}}, 3, 2, 1,
			[]string{"TestCases", "TestCases/problem"}},
		{"two_packages", "example.com/repro/a", []row{{"AC-01", "passed"}, {"AC-02", "errored"}, {"AC-03", "passed"}}, 5, 3, 2,
			[]string{"TestA", "TestA/demo-spec/AC-02/problem"}},
	}
	for _, tc := range cases {
		t.Run("spec-ingest/AC-50/"+tc.name, func(t *testing.T) {
			dir := interruptedWorkspace(t, tc.name, 1)
			stderr := runIngest(t, dir, "--go-test", "runner.json", "--output", "out.json")

			results, _ := readResultsFile(t, filepath.Join(dir, "out.json"))
			want := make([]map[string]any, 0, len(tc.results))
			for _, r := range tc.results {
				want = append(want, map[string]any{"spec_id": "demo-spec", "ac_id": r.ac, "status": r.status})
			}
			if got := projectResults(results, "spec_id", "ac_id", "status"); !reflect.DeepEqual(got, want) {
				t.Errorf("results = %#v, want %#v", got, want)
			}
			at := checkSummary(t, stderr, ingestSummary(tc.scanned, tc.extracted, tc.dropped))
			warnings := make([]string, 0, len(tc.interrupted))
			for _, test := range tc.interrupted {
				warnings = append(warnings, interruptedWarning(tc.pkg, test))
			}
			checkInterruptedWarnings(t, stderr, at, warnings)
		})
	}
}

// @ac AC-51
func TestIngestGoInterruptedControls(t *testing.T) {
	const pkg = "example.com/repro"
	cases := []struct {
		name                        string
		goExit                      int
		results                     []map[string]any
		scanned, extracted, dropped int
		onlySummary                 bool
		warnings                    []string
	}{
		{"inline_panic", 1, []map[string]any{{"spec_id": "demo-spec", "ac_id": "AC-01", "status": "failed"}}, 3, 1, 1, true, nil},
		{"all_pass", 0, []map[string]any{{"spec_id": "demo-spec", "ac_id": "AC-01", "status": "passed"}}, 3, 1, 1, true, nil},
		{"unannotated_interruption", 1, []map[string]any{{"spec_id": "demo-spec", "ac_id": "AC-01", "status": "passed"}}, 3, 1, 2, false, []string{
			interruptedWarning(pkg, "TestCases"),
			interruptedWarning(pkg, "TestCases/plain"),
		}},
		{"package_failure_without_test", 1, []map[string]any{}, 0, 0, 0, true, nil},
	}
	for _, tc := range cases {
		t.Run("spec-ingest/AC-51/"+tc.name, func(t *testing.T) {
			dir := interruptedWorkspace(t, tc.name, tc.goExit)
			stderr := runIngest(t, dir, "--go-test", "runner.json", "--output", "out.json")

			results, _ := readResultsFile(t, filepath.Join(dir, "out.json"))
			if got := projectResults(results, "spec_id", "ac_id", "status"); !reflect.DeepEqual(got, tc.results) {
				t.Errorf("results = %#v, want %#v", got, tc.results)
			}
			summary := ingestSummary(tc.scanned, tc.extracted, tc.dropped)
			if tc.onlySummary {
				if !reflect.DeepEqual(stderr, []string{summary}) {
					t.Errorf("stderr lines = %q, want only the summary %q", stderr, summary)
				}
			} else {
				at := checkSummary(t, stderr, summary)
				checkInterruptedWarnings(t, stderr, at, tc.warnings)
			}

			if tc.name == "package_failure_without_test" {
				runIngest(t, dir, "--go-test", "runner.json", "--stream", "unit", "--output", "unit.json")
				_, streams := readResultsFile(t, filepath.Join(dir, "unit.json"))
				want := []any{map[string]any{"name": "unit", "scanned": float64(0), "extracted": float64(0), "zero_test_event_packages": float64(1)}}
				if !reflect.DeepEqual(streams, want) {
					t.Errorf("streams = %#v, want %#v", streams, want)
				}
			}
		})
	}
}

// demoSpec is the AC-52 spec: approved, Tier 1, one criterion.
const demoSpec = `spec:
  id: demo-spec
  version: "1.0.0"
  status: approved
  tier: 1
  context:
    system: Fixture
  objective:
    summary: Fixture for interrupted Go tests.
  constraints:
    - id: C-01
      description: The system MUST work.
  acceptance_criteria:
    - id: AC-01
      description: The system works.
      references_constraints: ["C-01"]
`

// @ac AC-52
func TestIngestGoInterruptedStrictCoverage(t *testing.T) {
	t.Run("spec-ingest/AC-52/stream results and strict coverage", func(t *testing.T) {
		dir := interruptedWorkspace(t, "timeout", 1)
		writeSpec(t, dir, "demo-spec.spec.yaml", demoSpec)
		runIngest(t, dir, "--go-test", "runner.json", "--stream", "unit")

		results, streams := readResultsFile(t, filepath.Join(dir, ".specter-results.json"))
		wantResults := []any{map[string]any{"spec_id": "demo-spec", "ac_id": "AC-01", "status": "errored", "passed": false, "stream": "unit"}}
		if !reflect.DeepEqual(results, wantResults) {
			t.Errorf("results = %#v, want %#v", results, wantResults)
		}
		wantStreams := []any{map[string]any{"name": "unit", "scanned": float64(3), "extracted": float64(1)}}
		if !reflect.DeepEqual(streams, wantStreams) {
			t.Errorf("streams = %#v, want %#v", streams, wantStreams)
		}
		if out, errOut, code := runCLISplit(t, dir, "coverage", "--strict"); code != 1 {
			t.Errorf("coverage --strict after an interrupted run exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
	})

	t.Run("spec-ingest/AC-52/control all_pass passes strict coverage", func(t *testing.T) {
		dir := interruptedWorkspace(t, "all_pass", 0)
		writeSpec(t, dir, "demo-spec.spec.yaml", demoSpec)
		runIngest(t, dir, "--go-test", "runner.json", "--stream", "unit")
		if out, errOut, code := runCLISplit(t, dir, "coverage", "--strict"); code != 0 {
			t.Errorf("coverage --strict after a passing run exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
	})

	t.Run("spec-ingest/AC-52/json report counts", func(t *testing.T) {
		dir := interruptedWorkspace(t, "timeout", 1)
		writeSpec(t, dir, "demo-spec.spec.yaml", demoSpec)

		out, jsonErr, code := runCLISplit(t, dir, "ingest", "--go-test", "runner.json", "--json", "--output", "report.json")
		if code != 0 {
			t.Fatalf("ingest --json exit %d, want 0\nstderr:\n%s", code, jsonErr)
		}
		var report map[string]any
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("decode the JSON report: %v\n%s", err, out)
		}
		wantTotals := map[string]any{"scanned": float64(3), "extracted": float64(1), "dropped": float64(1)}
		if !reflect.DeepEqual(report["totals"], wantTotals) {
			t.Errorf("totals = %#v, want %#v", report["totals"], wantTotals)
		}
		wantInputs := []any{map[string]any{
			"file":                     "runner.json",
			"kind":                     "go-test",
			"scanned":                  float64(3),
			"extracted":                float64(1),
			"dropped":                  float64(1),
			"extracted_tests":          []any{"TestCases/demo-spec/AC-01/pass", "TestCases/demo-spec/AC-01/problem"},
			"dropped_tests":            []any{"TestCases"},
			"zero_test_event_packages": float64(0),
		}}
		if !reflect.DeepEqual(report["inputs"], wantInputs) {
			t.Errorf("inputs = %#v, want %#v", report["inputs"], wantInputs)
		}

		_, textErr, code := runCLISplit(t, dir, "ingest", "--go-test", "runner.json", "--output", "text.json")
		if code != 0 {
			t.Fatalf("text ingest exit %d, want 0\nstderr:\n%s", code, textErr)
		}
		if jsonErr != textErr {
			t.Errorf("--json stderr differs from text stderr\n--json:\n%s\ntext:\n%s", jsonErr, textErr)
		}
	})
}

// @ac AC-53
func TestIngestGoReopenedTest(t *testing.T) {
	t.Run("spec-ingest/AC-53/passed then reopened test is errored once", func(t *testing.T) {
		const name = "TestX/demo-spec/AC-01"
		runner := `{"Action":"run","Package":"p","Test":"` + name + `"}` + "\n" +
			`{"Action":"pass","Package":"p","Test":"` + name + `"}` + "\n" +
			`{"Action":"run","Package":"p","Test":"` + name + `"}` + "\n"
		dir := t.TempDir()
		writeRawFile(t, dir, "reopen.json", runner)

		stderr := runIngest(t, dir, "--go-test", "reopen.json", "--output", "text.json")
		at := checkSummary(t, stderr, ingestSummary(2, 1, 0))
		checkInterruptedWarnings(t, stderr, at, []string{interruptedWarning("p", name)})
		results, _ := readResultsFile(t, filepath.Join(dir, "text.json"))
		want := []any{map[string]any{"spec_id": "demo-spec", "ac_id": "AC-01", "status": "errored", "passed": false}}
		if !reflect.DeepEqual(results, want) {
			t.Errorf("results = %#v, want %#v", results, want)
		}

		out, errOut, code := runCLISplit(t, dir, "ingest", "--go-test", "reopen.json", "--json", "--output", "json.json")
		if code != 0 {
			t.Fatalf("ingest --json exit %d, want 0\nstderr:\n%s", code, errOut)
		}
		var report struct {
			Inputs []map[string]any `json:"inputs"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatalf("decode the JSON report: %v\n%s", err, out)
		}
		if len(report.Inputs) != 1 {
			t.Fatalf("inputs = %#v, want one row", report.Inputs)
		}
		row := map[string]any{}
		for _, k := range []string{"file", "kind", "scanned", "extracted", "dropped", "extracted_tests", "dropped_tests"} {
			row[k] = report.Inputs[0][k]
		}
		wantRow := map[string]any{
			"file": "reopen.json", "kind": "go-test",
			"scanned": float64(2), "extracted": float64(1), "dropped": float64(0),
			"extracted_tests": []any{name, name}, "dropped_tests": []any{},
		}
		if !reflect.DeepEqual(row, wantRow) {
			t.Errorf("input row = %#v, want %#v", row, wantRow)
		}
	})
}

// @ac AC-54
func TestIngestGoInterruptedVerboseOrder(t *testing.T) {
	const (
		dropTail = " — no (spec_id, ac_id) pair found in name, classname, or output"
		pkg      = "example.com/repro"
	)
	warnings := []string{
		interruptedWarning(pkg, "TestCases"),
		interruptedWarning(pkg, "TestCases/plain"),
	}
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"go_only", []string{"--verbose", "--go-test", "runner.json"}, append(append(
			[]string{ingestSummary(3, 1, 2)}, warnings...),
			"  dropped: TestCases"+dropTail,
			"  dropped: TestCases/plain"+dropTail,
		)},
		{"mixed", []string{"--verbose", "--go-test", "runner.json", "--junit", "dup.xml"}, append(append(
			[]string{ingestSummary(4, 1, 3), `warn: input "dup.xml" scanned 1 test cases; extracted 0 results`}, warnings...),
			`Warning: dropped JUnit testcase "z/AC-01#01" has a Go-style duplicate suffix; ingest the original Go JSON with --go-test (go test -json or gotestsum --jsonfile output).`,
			"  dropped: z/AC-01#01"+dropTail,
			"  dropped: TestCases"+dropTail,
			"  dropped: TestCases/plain"+dropTail,
		)},
	}
	for _, tc := range cases {
		t.Run("spec-ingest/AC-54/"+tc.name, func(t *testing.T) {
			dir := interruptedWorkspace(t, "unannotated_interruption", 1)
			writeRawFile(t, dir, "dup.xml", `<testsuites><testsuite name="s"><testcase name="z/AC-01#01" classname="c"></testcase></testsuite></testsuites>`)
			stderr := runIngest(t, dir, append(tc.args, "--output", "out.json")...)
			if !reflect.DeepEqual(stderr, tc.want) {
				t.Errorf("stderr lines =\n%s\nwant\n%s", strings.Join(stderr, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
