// ts_regex_statement_test.go -- a fourth set of regression cases for how
// both annotation scans read a TypeScript statement around a regex literal
// or division slash, spec-coverage C-11 and spec-check C-09 and C-23.
//
// The cases extend spec-coverage AC-104 and spec-check AC-85 and AC-86 with
// more shapes from a review: a variable named of that starts a statement
// after a call with no semicolon, a regex that starts a for-of iterable
// after a plain or destructuring binding, division after an assigned async
// function expression, a registration passed to a call whose name ends an
// if line, a complete regex assignment as an if body, and a regex member
// call split after its dot and followed by a registration. The helpers come
// from coverage_go_raw_string_test.go, coverage_ts_regex_test.go,
// check_ts_regex_test.go, ts_regex_regression_test.go,
// ts_regex_context_test.go and ts_regex_if_body_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import "testing"

// statementVisible are the files where a slash starts a regex, so nothing
// before the AC-02 annotation on line 6 opens a string. Each is lines 1 to
// 3, the listed lines 4 and 5, the annotation and its test.
var statementVisible = []struct {
	name   string
	middle []string
}{
	{"regex starting the iterable after of with a plain binding", []string{
		"for (const ch of",
		" /`/.source) {}",
	}},
	{"regex starting the iterable after of with a destructuring binding", []string{
		"for (const {length} of",
		" /`/.source) {}",
	}},
}

// statementHidden are the files where a slash is division, so the backtick
// after it opens a template literal and the AC-02 annotation is payload.
// Each is lines 1 to 3, opener, the annotation, the closing line and the
// test.
var statementHidden = []struct {
	name   string
	opener []string
}{
	{"division of a variable named of after a call with no semicolon", []string{
		"const of=4; Math.abs(2)",
		"of",
		" / 2; const t=`a/",
	}},
	{"division on the line after an assigned async function expression", []string{
		"const half=async function () {}",
		" / 2; const t=`a/",
	}},
}

// @ac AC-104
func TestCoverageTSRegexStatement(t *testing.T) {
	for _, tc := range statementVisible {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(tc.middle...)...))
			requireAnnotationCoverage(t, dir, 0, 100, []string{"AC-01", "AC-02"}, []string{})
		})
	}
	for _, tc := range statementHidden {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regressionPayload(tc.opener, []string{"`;"})...))
			requireAnnotationCoverage(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}
}

// @spec spec-check
// @ac AC-85
func TestCheckTSRegexReferenceStatement(t *testing.T) {
	// The reference on line 6 is read and reported.
	for _, tc := range statementVisible {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regexFixture(tc.middle...))...))
			requireOneNosuchRef(t, dir, "a.test.ts", 6)
		})
	}
	// The reference is payload, so the run is clean.
	for _, tc := range statementHidden {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regressionPayload(tc.opener, []string{"`;"}))...))
			requireNoDiagnostic(t, dir)
		})
	}
}

// statementVerdict is what check --test --json must report for one AC-86
// file in a zero-tolerance workspace.
type statementVerdict int

const (
	// statementClean is exit 0 and no diagnostic.
	statementClean statementVerdict = iota
	// statementUnreachable is exit 1 and one definite unreachable_annotation
	// for line 11.
	statementUnreachable
	// statementUnknown is exit 0 and one unreachable_annotation_unknown for
	// line 11.
	statementUnknown
)

// @ac AC-86
func TestCheckTSRegexReachabilityStatement(t *testing.T) {
	// Each case is a pair whose only difference is the line 12 or 13 title.
	// paired is the verdict with the pair title, and control the verdict
	// with the negative control title.
	for _, tc := range []struct {
		name            string
		file            func(control bool) []string
		paired, control statementVerdict
	}{
		// The assignment is the whole if body without its semicolon, so the
		// test after it is unconditional.
		{"complete regex assignment as an if body without a semicolon", func(c bool) []string {
			return ifBodyLines("let pattern; if (true) pattern = /x/", reachPair("", c), reachRest[0], reachRest[1])
		}, statementClean, statementUnreachable},
		// The same with its semicolon.
		{"complete regex assignment as an if body with a semicolon", func(c bool) []string {
			return ifBodyLines("let pattern; if (true) pattern = /x/;", reachPair("", c), reachRest[0], reachRest[1])
		}, statementClean, statementUnreachable},
		// The registration is an argument of the call in the if body.
		{"registration passed to a call whose name ends an if line", func(c bool) []string {
			return ifBodyLines("function wrap(x) {}", "if (true) wrap", reachPair("(", c), reachRest[0], "}));")
		}, statementUnknown, statementUnknown},
		// The regex member call continues after its dot, and && makes the
		// registration after it conditional.
		{"registration after a logical and following a regex member call split after the dot", func(c bool) []string {
			return ifBodyLines("const m=3;", "const yes = /a/.", reachPair(" test('a') && ", c), reachRest[0], reachRest[1])
		}, statementUnknown, statementUnknown},
		// The same member call ends at its semicolon, so the registration
		// after it is unconditional.
		{"registration after a semicolon following a regex member call split after the dot", func(c bool) []string {
			return ifBodyLines("const m=3;", "const yes = /a/.", reachPair(" test('a'); ", c), reachRest[0], reachRest[1])
		}, statementClean, statementUnreachable},
	} {
		for _, control := range []bool{false, true} {
			name := "spec-check/AC-86/" + tc.name
			want := tc.paired
			if control {
				name += "/negative control"
				want = tc.control
			}
			t.Run(name, func(t *testing.T) {
				dir := reachWorkspace(t)
				writeRawFile(t, dir, "a.test.ts", fixtureLines(tc.file(control)...))
				switch want {
				case statementClean:
					requireNoDiagnostic(t, dir)
				case statementUnreachable:
					requireOnlyUnreachable(t, dir)
				case statementUnknown:
					requireOneUnknownAt11(t, dir)
				}
			})
		}
	}
}

// slashHeadVisible are files where a slash after a for head starts a regex,
// so the AC-02 annotation on line 6 counts. Each is lines 1 to 3, the
// listed lines 4 and 5, the annotation and its test.
var slashHeadVisible = []struct {
	name   string
	middle []string
}{
	{"regex starting the iterable after of in a for await loop", []string{
		"async function f(xs) { for await (const ch of",
		" /`/.source) {} }",
	}},
	{"regex starting the iterable after a binding named of", []string{
		"for (const of of",
		" /`/.source) {}",
	}},
}

// slashHeadHidden are files where the slash is division, so the backtick
// after it opens a template literal and the AC-02 annotation is payload.
var slashHeadHidden = []struct {
	name   string
	opener []string
}{
	{"division of a variable named of inside a call in a for head", []string{
		"for (const x of f(of",
		" / 2)) {} const t=`a/",
	}},
	{"division after a destructuring declaration list", []string{
		"const {a} = {a: 4}, b = a",
		" / 2; const t=`a/",
	}},
	{"division on the line after an assigned generator function expression", []string{
		"const g=function* () {}",
		" / 2; const t=`a/",
	}},
}

// The workspaces of these cases declare settings.strictness zero-tolerance,
// and the command sets --strictness annotation, so they use reachWorkspace
// with requireAnnotationCoverage.
//
// @spec spec-coverage
// @ac AC-104
func TestCoverageTSSlashAfterForHead(t *testing.T) {
	for _, tc := range slashHeadVisible {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(tc.middle...)...))
			requireAnnotationCoverage(t, dir, 0, 100, []string{"AC-01", "AC-02"}, []string{})
		})
	}
	for _, tc := range slashHeadHidden {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regressionPayload(tc.opener, []string{"`;"})...))
			requireAnnotationCoverage(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}
}

// ifEndLine9 is line 9 of the if-body end fixtures.
const ifEndLine9 = "function wrap(x) {}; let y = 0;"

// ifEndCall is the one-line registration call with the pair title, and
// ifEndPaired is the same call as a statement.
const (
	ifEndCall   = "test('demo/AC-02 after', () => {})"
	ifEndPaired = ifEndCall + ";"
)

// @spec spec-check
// @ac AC-86
func TestCheckTSIfBodyEnd(t *testing.T) {
	// A semicolon ends the if body, so the registration in parentheses on
	// the next line is unconditional.
	for _, control := range []bool{false, true} {
		name := "spec-check/AC-86/registration in parentheses after an if body ended by a semicolon"
		title := reachTitle
		if control {
			name += "/negative control"
			title = reachNoPairTitle
		}
		t.Run(name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(ifBodyLines(ifEndLine9,
				"if (true) wrap;",
				"(test('"+title+"', () => {}));",
			)...))
			if control {
				requireOnlyUnreachable(t, dir)
			} else {
				requireNoDiagnostic(t, dir)
			}
		})
	}

	for _, tc := range []struct {
		name string
		tail []string
		want statementVerdict
	}{
		// The if body continues onto the registration line, so the
		// registration is conditional and unknown.
		{"if body call whose name and parenthesis are on their own lines", []string{
			"if (true)",
			"wrap",
			"(" + ifEndCall + ");",
		}, statementUnknown},
		{"if body call continued after a comment line", []string{
			"if (true) wrap",
			"// note",
			"(" + ifEndCall + ");",
		}, statementUnknown},
		{"if body continued through a member dot", []string{
			"if (true) wrap",
			".call(null, " + ifEndCall + ");",
		}, statementUnknown},
		{"nested if body continued through a parenthesis", []string{
			"if (true)",
			"  if (y) wrap",
			"(" + ifEndCall + ");",
		}, statementUnknown},
		// The if body ends before the registration, so it is unconditional
		// and reaches demo/AC-02.
		{"if body ended by a line starting with an increment", []string{
			"if (true) y",
			"++y; " + ifEndPaired,
		}, statementClean},
		{"if body continued by a tagged template that ends before the registration", []string{
			"if (true) wrap",
			"`x`; " + ifEndPaired,
		}, statementClean},
		{"multi-line if body call ending on the registration line", []string{
			"if (true) wrap(",
			"  1); " + ifEndPaired,
		}, statementClean},
		{"multi-line if body call ending before the registration line", []string{
			"if (true) wrap(",
			"  1,",
			"  2);",
			ifEndPaired,
		}, statementClean},
		{"if body call with an arrow function argument spanning lines", []string{
			"if (true) wrap(() => {",
			"  y++",
			"})",
			ifEndPaired,
		}, statementClean},
		{"if body on the line after the condition followed by a registration", []string{
			"if (true)",
			"  wrap(1); " + ifEndPaired,
		}, statementClean},
		{"nested if body ended by a line break", []string{
			"if (true)",
			"  if (y) wrap",
			ifEndPaired,
		}, statementClean},
		{"three nested if bodies ended by a line break", []string{
			"if (true)",
			"  if (y)",
			"    if (y) wrap",
			ifEndPaired,
		}, statementClean},
		{"nested if body ended by a block", []string{
			"if (true)",
			"  if (y) {",
			"    wrap(1)",
			"  }",
			ifEndPaired,
		}, statementClean},
	} {
		t.Run("spec-check/AC-86/"+tc.name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(ifBodyLines(ifEndLine9, tc.tail...)...))
			switch tc.want {
			case statementClean:
				requireNoDiagnostic(t, dir)
			case statementUnknown:
				requireOneUnknownAt11(t, dir)
			}
		})
	}
}

// @spec spec-coverage
// @ac AC-104
func TestCoverageTSSlashStatementStart(t *testing.T) {
	// Inside a function passed to a call, a variable named of starts a
	// statement after a call with no semicolon. of is a keyword only in a
	// for head, so the slash on the next line is division and the backtick
	// after it opens a template literal that hides the AC-02 annotation.
	t.Run("spec-coverage/AC-104/division of a variable named of inside a callback", func(t *testing.T) {
		dir := reachWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(regressionPayload([]string{
			"wrap(function () { const of = 4; Math.abs(2)",
			"of",
			" / 2; const t=`a/",
		}, []string{"`; })"})...))
		requireAnnotationCoverage(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
	})

	// An async function declaration is not an expression, so the slash on
	// the line after its body starts a regex.
	t.Run("spec-coverage/AC-104/regex on the line after an async function declaration", func(t *testing.T) {
		dir := reachWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(
			"async function load() {}",
			" /`/.test(\"x\");",
		)...))
		requireAnnotationCoverage(t, dir, 0, 100, []string{"AC-01", "AC-02"}, []string{})
	})
}

// ifEndTest returns the one-line registration call with the pair title or,
// for the negative control, the title that carries no pair.
func ifEndTest(control bool) string {
	title := reachTitle
	if control {
		title = reachNoPairTitle
	}
	return "test('" + title + "', () => {})"
}

// @spec spec-check
// @ac AC-86
func TestCheckTSIfBodyBoundary(t *testing.T) {
	// Each case is a pair whose only difference is the registration title.
	for _, tc := range []struct {
		name            string
		tail            func(control bool) []string
		paired, control statementVerdict
	}{
		// The if body is still inside the open call and array when the 1
		// line ends, so the registration is an argument of the body.
		{"registration in an if body call after an array spanning lines", func(c bool) []string {
			return []string{"if (true) wrap([", "  1", "], " + ifEndTest(c) + ");"}
		}, statementUnknown, statementUnknown},
		// A line starting with ++ starts a new statement, so the if body
		// ended and the registration is unconditional.
		{"registration after a comma on a line starting with an increment", func(c bool) []string {
			return []string{"if (true) y", "++y, " + ifEndTest(c) + ";"}
		}, statementClean, statementUnreachable},
		// The closing brace of the enclosing function ends the if body.
		{"registration after an if body ended by the enclosing block", func(c bool) []string {
			return []string{"function set() { if (true) y = 1 }", ifEndTest(c) + ";"}
		}, statementClean, statementUnreachable},
	} {
		for _, control := range []bool{false, true} {
			name := "spec-check/AC-86/" + tc.name
			want := tc.paired
			if control {
				name += "/negative control"
				want = tc.control
			}
			t.Run(name, func(t *testing.T) {
				dir := reachWorkspace(t)
				writeRawFile(t, dir, "a.test.ts", fixtureLines(ifBodyLines(ifEndLine9, tc.tail(control)...)...))
				switch want {
				case statementClean:
					requireNoDiagnostic(t, dir)
				case statementUnreachable:
					requireOnlyUnreachable(t, dir)
				case statementUnknown:
					requireOneUnknownAt11(t, dir)
				}
			})
		}
	}
}

// callbackBraceLines returns the 16-line fixture whose describe callback
// opens its brace at the start of line 11, where an if block also opens.
// The if block closes on line 13, the AC-02 annotation is on line 14, and
// the test registered on line 15 is in the callback after the block.
func callbackBraceLines(control bool) []string {
	return []string{
		"// @spec demo",
		"import { test, expect, describe } from 'vitest';",
		"",
		"// @ac AC-01",
		"test('demo/AC-01 before', () => {",
		"  expect(1).toBe(1);",
		"});",
		"",
		"let y = 0;",
		"describe('group', () =>",
		"{ if (y) {",
		"  y = 1",
		"}",
		"// @ac AC-02",
		ifEndTest(control) + ";",
		"});",
	}
}

// @spec spec-check
// @ac AC-86
func TestCheckTSIfBlockAfterCallbackBrace(t *testing.T) {
	// The if keyword takes the brace depth at its own position on line 11,
	// after the callback's brace, so its block ends on line 13 and the test
	// on line 15 is unconditional.
	for _, control := range []bool{false, true} {
		name := "spec-check/AC-86/registration after an if block opened after a callback brace"
		if control {
			name += "/negative control"
		}
		t.Run(name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(callbackBraceLines(control)...))
			if !control {
				requireNoDiagnostic(t, dir)
				return
			}
			code, report := runCheckJSON(t, dir)
			if code != 1 {
				t.Errorf("want exit 1, got %d", code)
			}
			if len(report.Diagnostics) != 1 {
				t.Errorf("want exactly one diagnostic, got %+v", report.Diagnostics)
				return
			}
			d := report.Diagnostics[0]
			if d.Kind != "unreachable_annotation" || d.Severity != "error" ||
				!reportsLocation(dir, d.Message, "a.test.ts", 14) || !namesPair(d.Message, "demo/AC-02") {
				t.Errorf("want an unreachable_annotation error naming a.test.ts:14 and demo/AC-02, got %+v", d)
			}
		})
	}
}
