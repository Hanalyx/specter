// check_go_raw_string_test.go -- how the check --test annotation scan ends a
// Go raw string, spec-check C-09.
//
// The scan follows the rule of spec-coverage C-11: a Go raw string ends at
// the next backtick, and a backslash in a TypeScript template literal still
// escapes the next character. Each case puts a reference to a spec that does
// not exist after the string, so a scan that loses its place drops the
// unknown_spec_ref diagnostic.
//
// Fixture lines are interpreted Go strings, as in
// coverage_go_raw_string_test.go, so the repository's own scan of this file
// reads only the annotations above each test.
//
// @spec spec-check
package main

import (
	"fmt"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

// nosuchProblems checks a check --test --json result: exactly one
// diagnostic, an unknown_spec_ref error for nosuch whose message names
// file:line as a whole token.
func nosuchProblems(report checker.CheckResult, file string, line int) []string {
	if len(report.Diagnostics) != 1 {
		return []string{fmt.Sprintf("want one unknown_spec_ref, got %+v", report.Diagnostics)}
	}
	d := report.Diagnostics[0]
	if d.Kind != "unknown_spec_ref" || d.Severity != "error" || d.SpecID != "nosuch" ||
		!namesLocation(d.Message, file, line) {
		return []string{fmt.Sprintf("want an unknown_spec_ref error for nosuch naming %s:%d, got %+v", file, line, d)}
	}
	return nil
}

// requireNosuchRef runs check --test --json and requires exit 1 with the one
// diagnostic nosuchProblems describes.
func requireNosuchRef(t *testing.T, dir, file string, line int) {
	t.Helper()
	stdout, stderr, code := runCLISplit(t, dir, "check", "--test", "--json")
	report := readWalkDocument[checker.CheckResult](t, stdout)
	if code != 1 {
		t.Errorf("want exit 1, got %d:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	for _, p := range nosuchProblems(report, file, line) {
		t.Error(p)
	}
}

// @ac AC-84
func TestCheckGoRawStringEndsAtBacktick(t *testing.T) {
	for _, tc := range []struct{ name, lit string }{
		// The raw string holding one backslash. It is red until the scanner
		// stops reading the backslash as an escape of the closing backtick.
		{"raw string", "`\\`"},
		// The same one-byte value as an interpreted string, the control.
		{"interpreted string", "\"\\\\\""},
	} {
		t.Run("spec-check/AC-84/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "x_test.go", fixtureLines(
				"package x",
				goImports,
				"// @spec demo",
				"// @ac AC-01",
				testAWith(tc.lit),
				"// @spec nosuch",
				"func TestB(t *testing.T) { t.Run(\"nosuch\", func(t *testing.T) {}) }",
			))
			requireNosuchRef(t, dir, "x_test.go", 6)
		})
	}

	// In TypeScript the backslash escapes the backtick, so the template
	// literal closes at the last backtick on line 3 and line 4 is a comment.
	t.Run("spec-check/AC-84/escaped backtick in a TypeScript template literal", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(
			"// @spec demo",
			"// @ac AC-01",
			"test('demo/AC-01', () => { const s = `a\\`b`; });",
			"// @spec nosuch",
			"test('nosuch', () => {});",
		))
		requireNosuchRef(t, dir, "a.test.ts", 4)
	})
}
