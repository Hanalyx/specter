// ts_regex_regression_test.go -- regression cases for how both annotation
// scans read a TypeScript regex literal, block comment and division slash,
// spec-coverage C-11 and spec-check C-09 and C-23.
//
// The cases extend spec-coverage AC-104 and spec-check AC-85 and AC-86 with
// the shapes a review found: a regex after an if condition written across
// lines or around a comment, a block comment opened after an operator,
// division after operands a keyword check can misread, and registrations
// that sit next to comments, templates, strings and regex literals. The
// helpers come from coverage_go_raw_string_test.go, coverage_ts_regex_test.go
// and check_ts_regex_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

// regressionAC02Test is the test below the AC-02 annotation in the AC-104
// regression fixtures.
const regressionAC02Test = "test('demo/AC-02', () => { expect(1).toBe(1); });"

// regressionPayload returns lines 1 to 3 of the AC-104 fixtures, then
// opener, which leaves a template literal open, then the AC-02 annotation
// inside it, then closer and the test for AC-02.
func regressionPayload(opener, closer []string) []string {
	lines := slices.Clone(regexHead)
	lines = append(lines, opener...)
	lines = append(lines, "// @ac AC-02")
	lines = append(lines, closer...)
	return append(lines, regressionAC02Test)
}

// regressionVisible are the files where nothing before the AC-02 annotation
// opens a string, so it counts. Each is lines 1 to 3, the listed lines, the
// AC-02 annotation and its test.
var regressionVisible = []struct {
	name   string
	middle []string
}{
	{"regex after an if condition on one line", []string{
		"const ok=true; if (ok) /`/.test('a');",
	}},
	{"regex after an if condition on the line after the keyword", []string{
		"const ok=true; if",
		"(ok) /`/.test('a');",
	}},
	{"regex after an if condition with a block comment before it", []string{
		"const ok=true; if /* a",
		"comment */ (ok) /`/.test('a');",
	}},
	{"block comment holding a backtick on a line starting with an operator", []string{
		"const n=2",
		" * /* masked comment",
		"    a ` here",
		" */ 3;",
	}},
	{"block comment holding a backtick after an operator", []string{
		"const n=2 * /* masked comment",
		"    a ` here",
		" */ 3;",
	}},
}

// regressionHidden are the files where a slash is division or a field opens
// a template literal, so the AC-02 annotation inside it is payload. Each is
// lines 1 to 3, opener, the annotation, closer and the test.
var regressionHidden = []struct {
	name           string
	opener, closer []string
}{
	{"division of a property named return on one line", []string{
		"const obj={return:4}; const v=obj.return / 2; const t=`a/",
	}, []string{"`;"}},
	{"division of a property named return split after the dot", []string{
		"const obj={return:4}; const v=obj.",
		"return / 2; const t=`a/",
	}, []string{"`;"}},
	{"division of an object literal on the next line", []string{
		"const v={}",
		"  / 2; const t=`a/",
	}, []string{"`;"}},
	{"division of a variable named of", []string{
		"const of=4; const v=of",
		"  / 2; const t=`a/",
	}, []string{"`;"}},
	{"template literal opened by a private field", []string{
		"class C {",
		"  #value = `text",
	}, []string{"`;", "}"}},
	{"division continuing after a template literal", []string{
		"const v=`4`",
		"  / 2; const t=`a/",
	}, []string{"`;"}},
	{"division continuing after a closing bracket", []string{
		"const v=[4][0]",
		"  / 2; const t=`a/",
	}, []string{"`;"}},
	{"division continuing after a string", []string{
		"const v='4'",
		"  / 2; const t=`a/",
	}, []string{"`;"}},
	{"division continuing after an increment", []string{
		"let i=4; const v=i++",
		"  / 2; const t=`a/",
	}, []string{"`;"}},
	{"division continuing after an inline block comment", []string{
		"const total=4; const v=total /* comment */",
		"  / 2; const t=`a/",
	}, []string{"`;"}},
}

// @ac AC-104
func TestCoverageTSRegexRegression(t *testing.T) {
	both := []string{"AC-01", "AC-02"}
	for _, tc := range regressionVisible {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(tc.middle...)...))
			requireDemo(t, dir, 0, 100, both, []string{})
		})
	}

	// A slash at the start of the line after a statement block starts a
	// regex. Line 4 ends with a space.
	t.Run("spec-coverage/AC-104/regex on the line after a statement block", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture("{} ", "/`/.test(\"a\");")...))
		requireDemo(t, dir, 0, 100, both, []string{})
	})

	for _, tc := range regressionHidden {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regressionPayload(tc.opener, tc.closer)...))
			requireDemo(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}
}

// asNosuchFixture returns lines with the AC-02 annotation replaced by a
// reference to the spec that does not exist, and the AC-02 test replaced by
// a test named nosuch, as the AC-85 fixtures have them.
func asNosuchFixture(lines []string) []string {
	out := slices.Clone(lines)
	for i, l := range out {
		switch l {
		case "// @ac AC-02":
			out[i] = "// @spec nosuch"
		case regressionAC02Test:
			out[i] = "test('nosuch', () => { expect(1).toBe(1); });"
		}
	}
	return out
}

// @spec spec-check
// @ac AC-85
func TestCheckTSRegexReferenceRegression(t *testing.T) {
	// Nothing before the nosuch line opens a string, so the reference is read
	// and reported at its own line, which is the line after the middle.
	for _, tc := range regressionVisible {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regexFixture(tc.middle...))...))
			requireOneNosuchRef(t, dir, "a.test.ts", len(regexHead)+len(tc.middle)+1)
		})
	}

	// The nosuch line is inside a template literal, so it is payload.
	for _, tc := range regressionHidden {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regressionPayload(tc.opener, tc.closer))...))
			stdout, stderr, code := runCLISplit(t, dir, "check", "--test", "--json")
			report := readWalkDocument[checker.CheckResult](t, stdout)
			if code != 0 {
				t.Errorf("want exit 0, got %d:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			for _, d := range report.Diagnostics {
				if d.SpecID == "nosuch" || strings.Contains(d.Message, "nosuch") {
					t.Errorf("want no diagnostic that names nosuch, got %+v", d)
				}
			}
		})
	}
}

// reachLines returns lines 1 to 11 of the AC-86 shape with line 9
// "const m=3;", ending with the AC-02 annotation, then tail.
func reachLines(tail ...string) []string {
	lines := []string{
		"// @spec demo",
		"import { test, expect } from 'vitest';",
		"",
		"// @ac AC-01",
		"test('demo/AC-01 before', () => {",
		"  expect(1).toBe(1);",
		"});",
		"",
		"const m=3;",
		"",
		"// @ac AC-02",
	}
	return append(lines, tail...)
}

// reachRest is the body and close of the test registered after the AC-02
// annotation.
var reachRest = []string{"  expect(1).toBe(1);", "});"}

// reachPair returns the registration line for the AC-86 regression pairs:
// before, then the test header with the pair title or, for the negative
// control, the title that carries no pair.
func reachPair(before string, control bool) string {
	title := reachTitle
	if control {
		title = reachNoPairTitle
	}
	return before + "test('" + title + "', () => {"
}

// @ac AC-86
func TestCheckTSRegexReachabilityRegression(t *testing.T) {
	// Pairs whose only difference is the line 12 or 13 title. With the pair
	// the test reaches demo/AC-02; with the negative control title it does
	// not, and the annotation on line 11 is a definite error.
	for _, tc := range []struct {
		name string
		file func(control bool) []string
	}{
		{"ordinary registration", func(c bool) []string {
			return reachLines(append([]string{reachPair("", c)}, reachRest...)...)
		}},
		{"registration after the end of a multi-line block comment", func(c bool) []string {
			return reachLines(append([]string{"/* comment", reachPair("*/ ", c)}, reachRest...)...)
		}},
		{"registration after the end of a template literal", func(c bool) []string {
			return reachLines(append([]string{"const s=`payload", reachPair("`; ", c)}, reachRest...)...)
		}},
		{"registration after a glob string on the same line", func(c bool) []string {
			return reachLines(append([]string{reachPair("const g='**/*.spec.yaml'; ", c)}, reachRest...)...)
		}},
	} {
		for _, control := range []bool{false, true} {
			name := "spec-check/AC-86/" + tc.name
			if control {
				name += "/negative control"
			}
			t.Run(name, func(t *testing.T) {
				dir := reachWorkspace(t)
				writeRawFile(t, dir, "a.test.ts", fixtureLines(tc.file(control)...))
				if control {
					requireOnlyUnreachable(t, dir)
				} else {
					requireNoDiagnostic(t, dir)
				}
			})
		}
	}

	// A regex holding a header-shaped call does not register a test, so the
	// real registration after it reaches demo/AC-02.
	t.Run("spec-check/AC-86/registration after a regex holding a header-shaped call", func(t *testing.T) {
		dir := reachWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(reachLines(append(
			[]string{"const r=/test('bait',)/; test('demo/AC-02 after', () => {"}, reachRest...)...)...))
		requireNoDiagnostic(t, dir)
	})

	// Files whose AC-02 annotation on line 11 has no supported route. A
	// string, regex or comment that looks like a registration, a control
	// statement before the test, or output-shaped text in a body must not
	// turn the definite error into unknown.
	for _, tc := range []struct {
		name  string
		lines []string
	}{
		{"registration after a string holding a header-shaped call with the pair", reachLines(append(
			[]string{"const s=\"test('demo/AC-02 decoy',\"; test('second case has no token', () => {"}, reachRest...)...)},
		{"regex test method call before the registration", reachLines(append(
			[]string{"const yes = /a/.test('a');", "test('second case has no token', () => {"}, reachRest...)...)},
		{"if statement with a regex before the annotation", []string{
			"// @spec demo",
			"import { test, expect } from 'vitest';",
			"",
			"// @ac AC-01",
			"test('demo/AC-01 before', () => {",
			"  expect(1).toBe(1);",
			"});",
			"",
			"if (true) /`/.test('a');",
			"",
			"// @ac AC-02",
			"test('second case has no token', () => {",
			"  expect(1).toBe(1);",
			"});",
		}},
		{"string holding a header-shaped call with the pair before the registration", reachLines(append(
			[]string{"const bait = \"test(\\'demo/AC-02\\',\";", "test('second case has no token', () => {"}, reachRest...)...)},
		{"regex holding an if condition before the registration", reachLines(append(
			[]string{"const r = /if (yes)/; test('second case has no token', () => {"}, reachRest...)...)},
		{"string holding a console call in each test body", []string{
			"// @spec demo",
			"import { test, expect } from 'vitest';",
			"",
			"// @ac AC-01",
			"test('demo/AC-01 before', () => {",
			"  const word = \"console.log(\"; expect(word.length).toBe(12);",
			"});",
			"",
			"const m=3;",
			"",
			"// @ac AC-02",
			"test('second case has no token', () => {",
			"  const word = \"console.log(\"; expect(word.length).toBe(12);",
			"});",
		}},
		{"regex holding a console call in the test body", reachLines(
			"test('second case has no token', () => {",
			"  const re = /console.log(x)/;",
			"  expect(1).toBe(1);",
			"});",
		)},
		{"title holding a glob", reachLines(append(
			[]string{"test('**/*.yaml second case has no token', () => {"}, reachRest...)...)},
		{"header-shaped call with the pair inside a block comment", reachLines(append(
			[]string{"/* test('demo/AC-02 fake', () => {}) */", "test('second case has no token', () => {"}, reachRest...)...)},
	} {
		t.Run("spec-check/AC-86/"+tc.name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(tc.lines...))
			requireOnlyUnreachable(t, dir)
		})
	}

	// The AC-02 line 10 sits inside a template literal, so it is payload. The
	// real annotation is on line 13, above a test with no pair, so it is the
	// one definite error, and nothing names line 10.
	t.Run("spec-check/AC-86/annotation inside a template literal before the real annotation", func(t *testing.T) {
		dir := reachWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(
			"// @spec demo",
			"import { test, expect } from 'vitest';",
			"",
			"// @ac AC-01",
			"test('demo/AC-01 before', () => {",
			"  expect(1).toBe(1);",
			"});",
			"",
			"const m=`example",
			"// @ac AC-02",
			"`;",
			"",
			"// @ac AC-02",
			"test('second case has no token', () => {",
			"  expect(1).toBe(1);",
			"});",
		))
		code, report := runCheckJSON(t, dir)
		if code != 1 {
			t.Errorf("want exit 1, got %d", code)
		}
		var found []checker.CheckDiagnostic
		for _, d := range report.Diagnostics {
			if reportsLocation(dir, d.Message, "a.test.ts", 10) {
				t.Errorf("want no diagnostic for line 10, got %+v", d)
			}
			if d.Kind == "unreachable_annotation" {
				found = append(found, d)
			}
		}
		if len(found) != 1 {
			t.Errorf("want exactly one unreachable_annotation, got %+v", report.Diagnostics)
			return
		}
		d := found[0]
		if d.Severity != "error" || !reportsLocation(dir, d.Message, "a.test.ts", 13) || !namesPair(d.Message, "demo/AC-02") {
			t.Errorf("want an unreachable_annotation error naming a.test.ts:13 and demo/AC-02, got %+v", d)
		}
	})
}
