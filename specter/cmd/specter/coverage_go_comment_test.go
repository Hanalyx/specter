// coverage_go_comment_test.go -- Go regression cases for how the annotation
// scans treat block comments and lines that start with an asterisk,
// spec-coverage C-11 and C-53 and spec-check C-09.
//
// A backtick inside a block comment opens no string. A line whose trimmed
// text starts with an asterisk is still Go code when it is a pointer
// assignment, so a raw string that opens on it is a real raw string. The
// helpers come from coverage_go_raw_string_test.go and
// check_go_raw_string_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Each Go fixture compiles, apart from the raw strings that are left
// open on purpose.
//
// @spec spec-coverage
package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

// commentFixtureHead is lines 1 to 5 of the block comment fixtures: the
// package, the import, the demo annotations and TestA for AC-01.
var commentFixtureHead = []string{
	"package x",
	"import \"testing\"",
	"// @spec demo",
	"// @ac AC-01",
	"func TestA(t *testing.T) { t.Run(\"demo/AC-01\", func(t *testing.T) {}) }",
}

// rowFileProblems compares the files of each criterion row with want.
func rowFileProblems(v demoView, want map[string][]string) []string {
	var p []string
	for _, ac := range []string{"AC-01", "AC-02"} {
		if got := v.rowFiles(ac); !slices.Equal(got, want[ac]) {
			p = append(p, fmt.Sprintf("want %s files %v, got %q", ac, want[ac], v.rows[ac]))
		}
	}
	return p
}

// @ac AC-102
func TestCoverageGoBlockCommentBacktick(t *testing.T) {
	for _, tc := range []struct {
		name    string
		comment []string
	}{
		{"backtick in a single-line block comment", []string{"/* see the ` mark */"}},
		// The backtick sits on the middle line, which does not start with an
		// asterisk.
		{"backtick in a multiline block comment", []string{"/*", "see the ` mark", "*/"}},
	} {
		t.Run("spec-coverage/AC-102/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			lines := append(slices.Clone(commentFixtureHead), tc.comment...)
			lines = append(lines, "// @ac AC-02", testBLine)
			writeRawFile(t, dir, "x_test.go", fixtureLines(lines...))

			code, v, stderr := runDemo(t, dir)
			if code != 0 {
				t.Errorf("want exit 0, got %d", code)
			}
			if stderr != "" {
				t.Errorf("want an empty stderr, got:\n%s", stderr)
			}
			p := verdictProblems(v, 100, []string{"AC-01", "AC-02"}, []string{})
			p = append(p, rowFileProblems(v, map[string][]string{
				"AC-01": {"x_test.go"},
				"AC-02": {"x_test.go"},
			})...)
			for _, msg := range p {
				t.Error(msg)
			}
		})
	}

	// The block comment on line 6 ends on that line, so the raw string that
	// opens on line 7 is real and the AC-02 line inside it is payload.
	t.Run("spec-coverage/AC-102/raw string after a block comment holding a backtick", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		lines := append(slices.Clone(commentFixtureHead),
			"/* see the ` mark */",
			"var _ = `payload",
			"// @ac AC-02",
			"`",
			testBLine,
		)
		writeRawFile(t, dir, "x_test.go", fixtureLines(lines...))

		code, v, stderr := runDemo(t, dir)
		if code != 1 {
			t.Errorf("want exit 1, got %d", code)
		}
		if stderr != "" {
			t.Errorf("want an empty stderr, got:\n%s", stderr)
		}
		p := verdictProblems(v, 50, []string{"AC-01"}, []string{"AC-02"})
		if got := v.rowFiles("AC-01"); !slices.Equal(got, []string{"x_test.go"}) {
			p = append(p, fmt.Sprintf("want AC-01 files [x_test.go], got %q", v.rows["AC-01"]))
		}
		if !emptyArray(v.rows["AC-02"]) {
			p = append(p, fmt.Sprintf("want AC-02 files [], got %q", v.rows["AC-02"]))
		}
		for _, msg := range p {
			t.Error(msg)
		}
	})
}

// pointerFixtureHead is lines 1 to 15 of the AC-103 pointer fixtures. Line 16
// opens the raw string on a line whose trimmed text starts with an asterisk.
var pointerFixtureHead = []string{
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
	"var s string",
	"var p = &s",
	"",
	"func init() {",
	"\t*p = `first line",
}

// pointerOpenLine is the fixture line where the pointer raw string opens.
const pointerOpenLine = 16

// reopenFixture is an AC-103 fixture whose raw string opens on line 12 and
// closes on line 13, where a second raw string opens and never closes.
var reopenFixture = []string{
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
	"var a = `one",
	"two` + `three",
}

// coverageYFile is the y_test.go of the AC-103 fixtures: it annotates AC-02.
var coverageYFile = fixtureLines(
	"package x",
	"",
	"import \"testing\"",
	"",
	"// @spec demo",
	"// @ac AC-02",
	"func TestC(t *testing.T) { t.Run(\"demo/AC-02\", func(t *testing.T) {}) }",
)

// warningLines returns the stderr lines that start with "warning:" and name
// x_test.go at line as a whole token.
func warningLines(stderr string, line int) []string {
	var out []string
	for _, l := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(l, "warning:") && namesLocation(l, "x_test.go", line) {
			out = append(out, l)
		}
	}
	return out
}

// @ac AC-103
func TestCoverageGoPointerAndReopenedRawString(t *testing.T) {
	build := func(t *testing.T, x []string) string {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", fixtureLines(x...))
		writeRawFile(t, dir, "y_test.go", coverageYFile)
		return dir
	}

	// The raw string opens on line 16 and closes on line 17, so both files
	// count and nothing is written to stderr.
	t.Run("spec-coverage/AC-103/closed raw string after a pointer dereference/coverage --json", func(t *testing.T) {
		dir := build(t, append(slices.Clone(pointerFixtureHead), "second line`", "}"))
		code, v, stderr := runDemo(t, dir)
		if code != 0 {
			t.Errorf("want exit 0, got %d", code)
		}
		if stderr != "" {
			t.Errorf("want an empty stderr, got:\n%s", stderr)
		}
		for _, msg := range closedFixtureProblems(v) {
			t.Error(msg)
		}
	})

	for _, tc := range []struct {
		name string
		x    []string
		// open is the line the warning must name; other is a line it must not.
		open, other int
	}{
		// The file ends right after line 16, so the raw string never closes.
		{"open raw string after a pointer dereference", pointerFixtureHead, pointerOpenLine, 0},
		// The first raw string closes on line 13; the one left open starts there.
		{"raw string reopened on its closing line", reopenFixture, 13, 12},
	} {
		warn := func(t *testing.T, stderr string) {
			t.Helper()
			if len(warningLines(stderr, tc.open)) == 0 {
				t.Errorf("want a stderr line starting with warning: that names x_test.go:%d, got:\n%s", tc.open, stderr)
			}
			if tc.other != 0 && len(warningLines(stderr, tc.other)) != 0 {
				t.Errorf("want no warning that names x_test.go:%d, got:\n%s", tc.other, stderr)
			}
		}

		t.Run("spec-coverage/AC-103/"+tc.name+"/coverage --json", func(t *testing.T) {
			dir := build(t, tc.x)
			code, v, stderr := runDemo(t, dir)
			warn(t, stderr)
			if code != 1 {
				t.Errorf("want exit 1, got %d", code)
			}
			for _, msg := range openFixtureProblems(v) {
				t.Error(msg)
			}
		})

		t.Run("spec-coverage/AC-103/"+tc.name+"/coverage", func(t *testing.T) {
			dir := build(t, tc.x)
			stdout, stderr, code := runCLISplit(t, dir, "coverage")
			warn(t, stderr)
			if code != 1 {
				t.Errorf("want exit 1, got %d", code)
			}
			for _, msg := range textProblems(stdout, "1", "50%", []string{"AC-01"}) {
				t.Errorf("%s\nstdout:\n%s", msg, stdout)
			}
		})
	}
}

// checkPointerFixture returns a check fixture whose lines 9 to 11 are body.
// Line 10 holds the nosuch annotation.
func checkPointerFixture(body ...string) string {
	lines := append(slices.Clone(commentFixtureHead),
		"var s string",
		"var p = &s",
		"func init() {",
	)
	lines = append(lines, body...)
	lines = append(lines, "}")
	return fixtureLines(lines...)
}

// @spec spec-check
// @ac AC-84
func TestCheckGoBlockCommentAndPointerRawString(t *testing.T) {
	// The backtick in the block comment on line 6 opens no string, so the
	// reference on line 7 is read and reported.
	t.Run("spec-check/AC-84/backtick in a block comment", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		lines := append(slices.Clone(commentFixtureHead),
			"/* a ` mark */",
			"// @spec nosuch",
			"func TestB(t *testing.T) { t.Run(\"nosuch\", func(t *testing.T) {}) }",
		)
		writeRawFile(t, dir, "x_test.go", fixtureLines(lines...))
		requireNosuchRef(t, dir, "x_test.go", 7)
	})

	// The raw string opens on line 9 and closes on line 11, so the line 10
	// reference is payload.
	t.Run("spec-check/AC-84/annotation inside a raw string after a pointer dereference", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", checkPointerFixture(
			"\t*p = `first",
			"// @spec nosuch",
			"last`",
		))
		stdout, stderr, code := runCLISplit(t, dir, "check", "--test", "--json")
		report := readWalkDocument[checker.CheckResult](t, stdout)
		if code != 0 {
			t.Errorf("want exit 0, got %d:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		for _, d := range report.Diagnostics {
			if d.SpecID == "nosuch" || strings.Contains(d.Message, "nosuch") {
				t.Errorf("want no diagnostic for nosuch, got %+v", d)
			}
		}
	})

	// The control: the same lines with each raw string closed where it opens,
	// so line 10 is a real reference and is reported.
	t.Run("spec-check/AC-84/annotation between closed raw strings after a pointer dereference", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", checkPointerFixture(
			"\t*p = `first`",
			"// @spec nosuch",
			"\t*p = `last`",
		))
		requireNosuchRef(t, dir, "x_test.go", 10)
	})
}
