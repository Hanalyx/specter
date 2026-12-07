// coverage_star_annotation_test.go -- regression cases for annotations that
// start with an asterisk, and for a TypeScript doc comment before a template
// literal, spec-coverage C-11 and spec-check C-09.
//
// A star annotation is a comment line, so a backtick in its prose opens no
// string, and a star annotation that ends a block comment still selects its
// spec. A JSDoc block in TypeScript does not hide the template literal that
// follows it. The helpers come from coverage_go_raw_string_test.go,
// coverage_go_comment_test.go and check_go_raw_string_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test.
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

// starProseFixture is the four-line x_test.go whose first line is a star
// annotation with a backtick in its prose. It is text, not compiled Go.
var starProseFixture = fixtureLines(
	"* @spec demo see the ` mark",
	"// @ac AC-01",
	"// @ac AC-02",
	"// @spec nosuch",
)

// jsdocFixture is the a.test.ts whose template literal opens on line 6 and
// closes on line 9, after a JSDoc block on lines 3 to 5.
var jsdocFixture = fixtureLines(
	"// @spec demo",
	"// @ac AC-01",
	"/**",
	" * words",
	" */",
	"const s = `payload",
	"// @ac AC-02",
	"// @spec nosuch",
	"`;",
)

// requireAC02Payload runs coverage --json and requires the verdict of a file
// whose only AC-02 line is payload: exit 1, 50 percent, AC-01 credited to
// x_test.go, AC-02 files [], and an empty stderr.
func requireAC02Payload(t *testing.T, dir string) {
	t.Helper()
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
}

// @ac AC-102
func TestCoverageStarAnnotationAndDocComment(t *testing.T) {
	// The backtick on line 1 is prose in a comment, so lines 2 and 3 count.
	t.Run("spec-coverage/AC-102/star annotation whose prose holds a backtick", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", starProseFixture)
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

	// Line 6 selects demo and ends the block comment, so the raw string that
	// opens on line 7 is real, line 8 is payload, and line 10 counts.
	t.Run("spec-coverage/AC-102/star annotation that closes a block comment", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", fixtureLines(
			"package x",
			"",
			"import \"testing\"",
			"",
			"/*",
			" * @spec demo */",
			"var _ = `payload",
			"// @ac AC-02",
			"`",
			"// @ac AC-01",
			"func TestA(t *testing.T) { t.Run(\"demo/AC-01\", func(t *testing.T) {}) }",
			testBLine,
		))
		requireAC02Payload(t, dir)
	})

	// Line 6 selects demo, ends the block comment, and then opens a raw
	// string in the code after the comment, so line 7 is payload and line 9
	// counts.
	t.Run("spec-coverage/AC-102/code after the end of a block comment on a star annotation line", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", fixtureLines(
			"package x",
			"",
			"import \"testing\"",
			"",
			"/*",
			" * @spec demo */ var _ = `payload",
			"// @ac AC-02",
			"`",
			"// @ac AC-01",
			"func TestA(t *testing.T) { t.Run(\"demo/AC-01\", func(t *testing.T) {}) }",
			testBLine,
		))
		requireAC02Payload(t, dir)
	})

	// The JSDoc block ends on line 5, so the template literal on lines 6 to 9
	// is real and the AC-02 line inside it is payload.
	t.Run("spec-coverage/AC-102/TypeScript JSDoc comment before a template literal", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", jsdocFixture)
		code, v, stderr := runDemo(t, dir)
		if code != 1 {
			t.Errorf("want exit 1, got %d\nstderr:\n%s", code, stderr)
		}
		for _, msg := range verdictProblems(v, 50, []string{"AC-01"}, []string{"AC-02"}) {
			t.Error(msg)
		}
	})
}

// @spec spec-check
// @ac AC-84
func TestCheckStarAnnotationAndDocComment(t *testing.T) {
	// The backtick on line 1 opens no string, so the line 4 reference is read.
	// The fixture has no test functions, so reachability diagnostics for its
	// @ac lines may also appear; only the unknown_spec_ref set is checked.
	t.Run("spec-check/AC-84/star annotation whose prose holds a backtick", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "x_test.go", starProseFixture)
		stdout, stderr, code := runCLISplit(t, dir, "check", "--test", "--json")
		report := readWalkDocument[checker.CheckResult](t, stdout)
		if code != 1 {
			t.Errorf("want exit 1, got %d:\n%s\nstderr:\n%s", code, stdout, stderr)
		}
		var refs checker.CheckResult
		for _, d := range report.Diagnostics {
			if d.Kind == "unknown_spec_ref" {
				refs.Diagnostics = append(refs.Diagnostics, d)
			}
		}
		for _, msg := range nosuchProblems(refs, "x_test.go", 4) {
			t.Error(msg)
		}
	})

	// The line 8 reference sits inside the template literal, so it is payload.
	t.Run("spec-check/AC-84/TypeScript JSDoc comment before a template literal", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", jsdocFixture)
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
}
