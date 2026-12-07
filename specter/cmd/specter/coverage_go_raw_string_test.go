// coverage_go_raw_string_test.go -- how the coverage annotation scan ends a
// Go raw string, spec-coverage C-11 and C-53.
//
// A Go raw string has no escapes, so it ends at the next backtick. A
// TypeScript template literal keeps its escapes, so an escaped backtick does
// not end it. The cases run through the CLI and read the exit code, stdout
// and stderr, because the criteria state their results there.
//
// Every fixture line is an interpreted Go string in a slice. No line of this
// file starts with a comment marker unless it is a real annotation, and no
// raw string appears here, so the repository's own scan of this file reads
// only the annotations above each test.
//
// @spec spec-coverage
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/coverage"
)

// rawStringWorkspace writes the workspace the criteria share: a Tier 1 spec
// demo declaring AC-01 and AC-02, and a manifest with settings.strictness
// annotation and no tests_glob.
func rawStringWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeManifestWithStrictness(t, dir, "annotation")
	writeSpec(t, dir, "demo.spec.yaml", minimalValidSpec("demo", 1, "AC-01", "AC-02"))
	return dir
}

// fixtureLines joins fixture lines with a newline after each one.
func fixtureLines(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// namesLocation reports whether text names file:line as a whole token. A
// path separator or other punctuation may come before the file name, but not
// a character that would make it part of a longer name. The line number must
// not be followed by another digit, so x_test.go:12 does not match
// x_test.go:120.
func namesLocation(text, file string, line int) bool {
	re := regexp.MustCompile("(^|[^A-Za-z0-9_.-])" + regexp.QuoteMeta(file) + ":" + strconv.Itoa(line) + "($|[^0-9])")
	return re.MatchString(filepath.ToSlash(text))
}

// goImports is line 2 of the Go fixtures that call strings.HasPrefix.
const goImports = "import (\"strings\"; \"testing\")"

// testAWith returns line 5 of the AC-101 and AC-102 Go fixtures: TestA, whose
// subtest demo/AC-01 passes lit to strings.HasPrefix.
func testAWith(lit string) string {
	return "func TestA(t *testing.T) { t.Run(\"demo/AC-01\", func(t *testing.T) { strings.HasPrefix(\"a\", " + lit + ") }) }"
}

const testBLine = "func TestB(t *testing.T) { t.Run(\"demo/AC-02\", func(t *testing.T) {}) }"

// demoView is the demo row of a coverage --json document, decoded twice: as
// the typed entry, and as raw JSON so a test can tell [] from null or from a
// missing key, which the typed form cannot.
type demoView struct {
	entry coverage.SpecCoverageEntry
	raw   map[string]json.RawMessage
	rows  map[string]json.RawMessage // criterion id to its raw files value
}

// parseDemo decodes stdout as one coverage --json document and returns the
// demo row. json.Unmarshal rejects trailing data, so stdout must hold a
// single document.
func parseDemo(stdout string) (demoView, error) {
	var typed coverage.CoverageReport
	if err := json.Unmarshal([]byte(stdout), &typed); err != nil {
		return demoView{}, fmt.Errorf("stdout is not one JSON document: %v", err)
	}
	var raw struct {
		Entries []map[string]json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		return demoView{}, err
	}
	for i, e := range typed.Entries {
		if e.SpecID != "demo" {
			continue
		}
		v := demoView{entry: e, raw: raw.Entries[i], rows: map[string]json.RawMessage{}}
		var rows []map[string]json.RawMessage
		if err := json.Unmarshal(v.raw["criteria"], &rows); err != nil {
			return demoView{}, fmt.Errorf("demo criteria: %v", err)
		}
		for _, r := range rows {
			var id string
			if err := json.Unmarshal(r["ac_id"], &id); err != nil {
				return demoView{}, fmt.Errorf("criterion ac_id: %v", err)
			}
			v.rows[id] = r["files"]
		}
		return v, nil
	}
	return demoView{}, fmt.Errorf("no demo entry")
}

// emptyArray reports whether raw is present and is the JSON array [].
// spec-coverage C-14 requires [] rather than null for these fields.
func emptyArray(raw json.RawMessage) bool {
	return string(bytes.Join(bytes.Fields(raw), nil)) == "[]"
}

// rowFiles returns the decoded files of one criterion row.
func (v demoView) rowFiles(ac string) []string {
	var files []string
	_ = json.Unmarshal(v.rows[ac], &files)
	return files
}

// verdictProblems compares the demo row with the expected percent and AC
// lists. When uncovered is empty, the raw uncovered_acs must be [].
func verdictProblems(v demoView, pct float64, covered, uncovered []string) []string {
	var p []string
	e := v.entry
	if e.CoveragePct != pct || !slices.Equal(e.CoveredACs, covered) || !slices.Equal(e.UncoveredACs, uncovered) {
		p = append(p, fmt.Sprintf("want %v percent, covered %v, uncovered %v; got %v percent, covered %v, uncovered %v",
			pct, covered, uncovered, e.CoveragePct, e.CoveredACs, e.UncoveredACs))
	}
	if len(uncovered) == 0 && !emptyArray(v.raw["uncovered_acs"]) {
		p = append(p, fmt.Sprintf("want uncovered_acs present as [], got %q", v.raw["uncovered_acs"]))
	}
	return p
}

// runDemo runs coverage --json and returns the exit code, the demo row and
// stderr. A stdout that is not one JSON document stops the test.
func runDemo(t *testing.T, dir string) (int, demoView, string) {
	t.Helper()
	stdout, stderr, code := runCLISplit(t, dir, "coverage", "--json")
	v, err := parseDemo(stdout)
	if err != nil {
		t.Fatalf("%v (exit %d):\n%s\nstderr:\n%s", err, code, stdout, stderr)
	}
	return code, v, stderr
}

// requireDemo asserts the exit code, percent and both AC lists of the demo row.
func requireDemo(t *testing.T, dir string, exit int, pct float64, covered, uncovered []string) {
	t.Helper()
	code, v, stderr := runDemo(t, dir)
	if code != exit {
		t.Errorf("want exit %d, got %d\nstderr:\n%s", exit, code, stderr)
	}
	for _, p := range verdictProblems(v, pct, covered, uncovered) {
		t.Error(p)
	}
}

// @ac AC-101
func TestCoverageGoRawStringEndsAtBacktick(t *testing.T) {
	both := []string{"AC-01", "AC-02"}
	for _, tc := range []struct{ name, lit string }{
		// The raw string holding one backslash. It is red until the scanner
		// stops reading the backslash as an escape of the closing backtick.
		{"raw string", "`\\`"},
		// The same one-byte value as an interpreted string, the control.
		{"interpreted string", "\"\\\\\""},
	} {
		t.Run("spec-coverage/AC-101/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "x_test.go", fixtureLines(
				"package x",
				goImports,
				"// @spec demo",
				"// @ac AC-01",
				testAWith(tc.lit),
				"// @ac AC-02",
				testBLine,
			))
			requireDemo(t, dir, 0, 100, both, []string{})
		})
	}
}

// @ac AC-102
func TestCoverageQuotesAndBackticksKeepVerdicts(t *testing.T) {
	both := []string{"AC-01", "AC-02"}
	for _, tc := range []struct {
		name, lit, comment string
	}{
		{"escaped double quote", "\"\\\"\"", ""},
		{"escaped single-quote rune", "'\\''", ""},
		{"backtick in interpreted string", "\"`\"", ""},
		{"backtick rune", "'`'", ""},
		{"backtick in comment", "\"a\"", "// a comment with a ` backtick"},
	} {
		t.Run("spec-coverage/AC-102/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			lines := []string{"package x", goImports, "// @spec demo", "// @ac AC-01", testAWith(tc.lit)}
			if tc.comment != "" {
				lines = append(lines, tc.comment)
			}
			lines = append(lines, "// @ac AC-02", testBLine)
			writeRawFile(t, dir, "x_test.go", fixtureLines(lines...))
			requireDemo(t, dir, 0, 100, both, []string{})
		})
	}

	// The annotation on line 6 sits inside a raw string that opens on line 5
	// and closes on line 7, so it is payload and AC-02 stays uncovered.
	t.Run("spec-coverage/AC-102/annotation inside a multi-line raw string", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", fixtureLines(
			"package x",
			goImports,
			"// @spec demo",
			"// @ac AC-01",
			"func TestA(t *testing.T) { t.Run(\"demo/AC-01\", func(t *testing.T) { _ = `",
			"// @ac AC-02",
			"` }) }",
		))
		requireDemo(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
	})

	// The same payload, but a quoted literal holding an escaped quote comes
	// first on the line that opens the raw string. If the escape is misread,
	// the quote closes early, the backtick lands inside a quoted string, and
	// the annotation on line 7 is read as real. Each file is valid Go.
	for _, tc := range []struct{ name, first string }{
		{"escaped single quote before a multi-line raw string", "'\\''"},
		{"escaped double quote before a multi-line raw string", "\"\\\"\""},
	} {
		t.Run("spec-coverage/AC-102/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "x_test.go", fixtureLines(
				"package x",
				"import \"testing\"",
				"// @spec demo",
				"// @ac AC-01",
				"func TestA(t *testing.T) { t.Run(\"demo/AC-01\", func(t *testing.T) {}) }",
				"var _, _ = "+tc.first+", `payload",
				"// @ac AC-02",
				"`",
			))
			requireDemo(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}

	// In TypeScript the backslash escapes the backtick, so the template
	// literal closes at the last backtick on line 3 and line 4 is a comment.
	t.Run("spec-coverage/AC-102/escaped backtick in a TypeScript template literal", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(
			"// @spec demo",
			"// @ac AC-01",
			"test('demo/AC-01', () => { const s = `a\\`b`; });",
			"// @ac AC-02",
			"test('demo/AC-02', () => {});",
		))
		requireDemo(t, dir, 0, 100, both, []string{})
	})
}

// openFixtureProblems checks the AC-103 open variant: only y_test.go counts,
// so AC-02 is covered by it alone and x_test.go supplies nothing.
func openFixtureProblems(v demoView) []string {
	p := verdictProblems(v, 50, []string{"AC-02"}, []string{"AC-01"})
	if !emptyArray(v.rows["AC-01"]) {
		p = append(p, fmt.Sprintf("want AC-01 files [], got %q", v.rows["AC-01"]))
	}
	if got := v.rowFiles("AC-02"); !slices.Equal(got, []string{"y_test.go"}) {
		p = append(p, fmt.Sprintf("want AC-02 files [y_test.go], got %q", v.rows["AC-02"]))
	}
	return p
}

// closedFixtureProblems checks the AC-103 closed variant: both files count.
func closedFixtureProblems(v demoView) []string {
	p := verdictProblems(v, 100, []string{"AC-01", "AC-02"}, []string{})
	if got := v.rowFiles("AC-01"); !slices.Equal(got, []string{"x_test.go"}) {
		p = append(p, fmt.Sprintf("want AC-01 files [x_test.go], got %q", v.rows["AC-01"]))
	}
	if got := v.rowFiles("AC-02"); !slices.Equal(got, []string{"x_test.go", "y_test.go"}) {
		p = append(p, fmt.Sprintf("want AC-02 files [x_test.go y_test.go] in that order, got %q", v.rows["AC-02"]))
	}
	return p
}

// hasOpenStringWarning reports whether stderr has a line that starts with
// "warning:" and names the line where the raw string opens.
func hasOpenStringWarning(stderr string) bool {
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(line, "warning:") && namesLocation(line, "x_test.go", 12) {
			return true
		}
	}
	return false
}

// textUncovered returns the criterion ids on each "uncovered:" line of text
// coverage output, whatever the indentation.
func textUncovered(stdout string) [][]string {
	var out [][]string
	for _, line := range strings.Split(stdout, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "uncovered:")
		if !ok {
			continue
		}
		var ids []string
		for _, id := range strings.Split(rest, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
		out = append(out, ids)
	}
	return out
}

// textProblems checks the demo row of text coverage output: the covered
// count, the percent cell and the uncovered ids.
func textProblems(stdout, covered, pct string, uncovered []string) []string {
	var p []string
	row := demoTextRow(stdout)
	if row == nil || row[3] != covered || row[4] != pct {
		p = append(p, fmt.Sprintf("want demo with %s covered at %s, got row %q", covered, pct, row))
	}
	lists := textUncovered(stdout)
	switch {
	case len(uncovered) == 0 && len(lists) != 0:
		p = append(p, fmt.Sprintf("want no uncovered line, got %v", lists))
	case len(uncovered) != 0 && (len(lists) != 1 || !slices.Equal(lists[0], uncovered)):
		p = append(p, fmt.Sprintf("want one uncovered line listing %v, got %v", uncovered, lists))
	}
	return p
}

// @ac AC-103
func TestCoverageUnclosedGoRawStringDropsFile(t *testing.T) {
	xLines := []string{
		"package x",
		"",
		"import \"testing\"",
		"",
		"// @spec demo",
		"// @ac AC-01",
		"func TestA(t *testing.T) { t.Run(\"demo/AC-01\", func(t *testing.T) {}) }",
		"",
		"// @ac AC-02",
		testBLine,
		"",
		"var payload = `first line",
		"second line",
	}
	yFile := fixtureLines(
		"package x",
		"",
		"import \"testing\"",
		"",
		"// @spec demo",
		"// @ac AC-02",
		"func TestC(t *testing.T) { t.Run(\"demo/AC-02\", func(t *testing.T) {}) }",
	)

	for _, open := range []bool{true, false} {
		variant := "closed raw string"
		lines := append(slices.Clone(xLines), "`")
		if open {
			variant = "open raw string"
			lines = slices.Clone(xLines)
		}
		build := func(t *testing.T) string {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "x_test.go", fixtureLines(lines...))
			writeRawFile(t, dir, "y_test.go", yFile)
			return dir
		}

		t.Run("spec-coverage/AC-103/"+variant+"/coverage --json", func(t *testing.T) {
			dir := build(t)
			code, v, stderr := runDemo(t, dir)
			if open {
				if !hasOpenStringWarning(stderr) {
					t.Errorf("want a stderr line starting with warning: that names x_test.go:12, got:\n%s", stderr)
				}
				if code != 1 {
					t.Errorf("want exit 1, got %d", code)
				}
				for _, p := range openFixtureProblems(v) {
					t.Error(p)
				}
				return
			}
			if stderr != "" {
				t.Errorf("want an empty stderr for the closed raw string, got:\n%s", stderr)
			}
			if code != 0 {
				t.Errorf("want exit 0, got %d", code)
			}
			for _, p := range closedFixtureProblems(v) {
				t.Error(p)
			}
		})

		t.Run("spec-coverage/AC-103/"+variant+"/coverage", func(t *testing.T) {
			dir := build(t)
			stdout, stderr, code := runCLISplit(t, dir, "coverage")
			want, problems := 0, textProblems(stdout, "2", "100%", nil)
			if open {
				if !hasOpenStringWarning(stderr) {
					t.Errorf("want a stderr line starting with warning: that names x_test.go:12, got:\n%s", stderr)
				}
				want, problems = 1, textProblems(stdout, "1", "50%", []string{"AC-01"})
			} else if stderr != "" {
				t.Errorf("want an empty stderr for the closed raw string, got:\n%s", stderr)
			}
			if code != want {
				t.Errorf("want exit %d, got %d", want, code)
			}
			for _, p := range problems {
				t.Errorf("%s\nstdout:\n%s", p, stdout)
			}
		})
	}
}

// demoTextRow returns the fields of the demo row in the text coverage table:
// spec id, tier, ACs, covered, coverage and status. It returns nil when there
// is no such row.
func demoTextRow(stdout string) []string {
	for _, line := range strings.Split(stdout, "\n") {
		if f := strings.Fields(line); len(f) == 6 && f[0] == "demo" {
			return f
		}
	}
	return nil
}
