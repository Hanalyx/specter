// ts_regex_context_test.go -- a second set of regression cases for how both
// annotation scans tell a TypeScript regex literal from division, spec-coverage
// C-11 and spec-check C-09 and C-23.
//
// The cases extend spec-coverage AC-104 and spec-check AC-85 and AC-86 with
// more contexts from a review: a regex after the keyword of in a for-of
// loop, after an else block or an arrow body, division after a function or
// class expression or a private field, a regex method call split around its
// dot, a comment inside a registration call, and a registration that is the
// body of an if statement. The helpers come from
// coverage_go_raw_string_test.go, coverage_go_comment_test.go,
// coverage_ts_regex_test.go, check_ts_regex_test.go and
// ts_regex_regression_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import (
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

// contextVisible are the files where a slash starts a regex, so nothing
// before the AC-02 annotation on line 6 opens a string. Each is lines 1 to
// 3, the listed lines 4 and 5, the annotation and its test.
var contextVisible = []struct {
	name   string
	middle []string
}{
	{"regex starting the iterable on the line after of", []string{
		"for (const ch of",
		" /`/.source) {}",
	}},
	{"regex starting a grouped iterable on the line after of", []string{
		"for (const ch of (",
		" /`/.source)) {}",
	}},
	{"regex on the line after an else block", []string{
		"if (false) {} else {}",
		" /`/.test(\"x\");",
	}},
	{"regex on the line after an arrow function body", []string{
		"const fn = () => {}",
		" /`/.test(\"x\");",
	}},
}

// contextHidden are the files where a slash is division, so the backtick
// after it opens a template literal and the AC-02 annotation on line 6 is
// payload. Each is lines 1 to 3, opener, the annotation, closer and the test.
var contextHidden = []struct {
	name           string
	opener, closer []string
}{
	{"division on the line after a function expression", []string{
		"const half = function () {}",
		" / 2; const t=`a/",
	}, []string{"`;"}},
	{"division on the line after a class expression", []string{
		"const half = class {}",
		" / 2; const t=`a/",
	}, []string{"`;"}},
	{"division after a private field", []string{
		"class C { #n = 4; half() { const half = this.#n",
		" / 2; const t=`a/",
	}, []string{"`; } }"}},
	{"division after a private field named return", []string{
		"class C { #return = 4; half() { const half = this.#return",
		" / 2; const t=`a/",
	}, []string{"`; } }"}},
}

// requireAnnotationCoverage runs coverage --strictness annotation --json and
// requires the exit code, the demo percent and both AC lists. When
// uncovered is empty, the raw uncovered_acs must be [].
func requireAnnotationCoverage(t *testing.T, dir string, exit int, pct float64, covered, uncovered []string) {
	t.Helper()
	stdout, stderr, code := runCLISplit(t, dir, "coverage", "--strictness", "annotation", "--json")
	v, err := parseDemo(stdout)
	if err != nil {
		t.Fatalf("%v (exit %d):\n%s\nstderr:\n%s", err, code, stdout, stderr)
	}
	if code != exit {
		t.Errorf("want exit %d, got %d\nstderr:\n%s", exit, code, stderr)
	}
	for _, p := range verdictProblems(v, pct, covered, uncovered) {
		t.Error(p)
	}
}

// @ac AC-104
func TestCoverageTSRegexContext(t *testing.T) {
	for _, tc := range contextVisible {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(tc.middle...)...))
			requireAnnotationCoverage(t, dir, 0, 100, []string{"AC-01", "AC-02"}, []string{})
		})
	}
	for _, tc := range contextHidden {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regressionPayload(tc.opener, tc.closer)...))
			requireAnnotationCoverage(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}
}

// @spec spec-check
// @ac AC-85
func TestCheckTSRegexReferenceContext(t *testing.T) {
	// The reference on line 6 is read and reported.
	for _, tc := range contextVisible {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regexFixture(tc.middle...))...))
			requireOneNosuchRef(t, dir, "a.test.ts", 6)
		})
	}
	// The reference on line 6 is payload, so the run is clean.
	for _, tc := range contextHidden {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regressionPayload(tc.opener, tc.closer))...))
			requireNoDiagnostic(t, dir)
		})
	}
}

// requireOneUnknownAt11 runs check --test --json and requires exit 0,
// exactly one unreachable_annotation_unknown, whose message names
// a.test.ts:11 and AC-02, and no unreachable_annotation. Diagnostics of
// other kinds are not counted.
func requireOneUnknownAt11(t *testing.T, dir string) {
	t.Helper()
	code, report := runCheckJSON(t, dir)
	if code != 0 {
		t.Errorf("want exit 0, got %d", code)
	}
	var unknown []checker.CheckDiagnostic
	for _, d := range report.Diagnostics {
		switch d.Kind {
		case "unreachable_annotation":
			t.Errorf("want no unreachable_annotation, got %+v", d)
		case "unreachable_annotation_unknown":
			unknown = append(unknown, d)
		}
	}
	if len(unknown) != 1 {
		t.Errorf("want exactly one unreachable_annotation_unknown, got %+v", report.Diagnostics)
		return
	}
	if d := unknown[0]; !unknownAt11(dir, d) {
		t.Errorf("want an unreachable_annotation_unknown naming a.test.ts:11 and AC-02, got %+v", d)
	}
}

// unknownAt11 reports whether d is an unreachable_annotation_unknown for the
// AC-02 annotation on line 11.
func unknownAt11(dir string, d checker.CheckDiagnostic) bool {
	return d.Kind == "unreachable_annotation_unknown" &&
		reportsLocation(dir, d.Message, "a.test.ts", 11) && namesPair(d.Message, "AC-02")
}

// contextIfLine9 returns the AC-86 shape whose line 9 is an if statement
// with a regex call as its body, before a test with no pair.
func contextIfLine9(statement string) []string {
	return []string{
		"// @spec demo",
		"import { test, expect } from 'vitest';",
		"",
		"// @ac AC-01",
		"test('demo/AC-01 before', () => {",
		"  expect(1).toBe(1);",
		"});",
		"",
		statement,
		"",
		"// @ac AC-02",
		"test('second case has no token', () => {",
		"  expect(1).toBe(1);",
		"});",
	}
}

// @ac AC-86
func TestCheckTSRegexReachabilityContext(t *testing.T) {
	// Pairs whose only difference is the test title. With the pair the test
	// reaches demo/AC-02 and the run is clean; with the negative control
	// title the AC-02 annotation on line 11 is a definite error.
	for _, tc := range []struct {
		name string
		file func(control bool) []string
	}{
		{"regex method call with the dot on the next line", func(c bool) []string {
			return reachLines(append([]string{"const yes = /a/", " .test('a');", reachPair("", c)}, reachRest...)...)
		}},
		{"regex method call with the dot before the line break", func(c bool) []string {
			return reachLines(append([]string{"const yes = /a/.", " test('a');", reachPair("", c)}, reachRest...)...)
		}},
		{"regex method call with a block comment after the dot", func(c bool) []string {
			return reachLines(append([]string{"const yes = /a/. /* comment */", " test('a');", reachPair("", c)}, reachRest...)...)
		}},
		{"block comment between the call and the title", func(c bool) []string {
			title := reachTitle
			if c {
				title = reachNoPairTitle
			}
			return reachLines(append([]string{"test(/* note */ '" + title + "', () => {"}, reachRest...)...)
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

	// An if statement whose body is a regex call ends before the test, with
	// or without its semicolon, so the test is not conditional and the
	// annotation on line 11 is a definite error.
	for _, tc := range []struct{ name, statement string }{
		{"if statement whose body is a regex call ending in a semicolon", "if (true) /`/.test(\"a\");"},
		{"if statement whose body is a regex call without a semicolon", "if (true) /`/.test(\"a\")"},
	} {
		t.Run("spec-check/AC-86/"+tc.name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(contextIfLine9(tc.statement)...))
			requireOnlyUnreachable(t, dir)
		})
	}

	// A test registered as the body of an if statement is an unsupported
	// registration, so the annotation on line 11 is unknown whether or not
	// the title carries the pair.
	for _, tc := range []struct{ name, condition string }{
		{"registration as the body of an if with a block comment before the condition", "if /* a */ (true)"},
		{"registration as the body of an if", "if (true)"},
	} {
		for _, control := range []bool{false, true} {
			name := "spec-check/AC-86/" + tc.name
			if control {
				name += "/negative control"
			}
			t.Run(name, func(t *testing.T) {
				dir := reachWorkspace(t)
				lines := reachLines(append([]string{tc.condition, reachPair("", control)}, reachRest...)...)
				writeRawFile(t, dir, "a.test.ts", fixtureLines(lines...))
				requireOneUnknownAt11(t, dir)
			})
		}
	}
}
