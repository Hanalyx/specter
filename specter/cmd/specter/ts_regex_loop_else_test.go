// ts_regex_loop_else_test.go -- regression cases for do...while loops,
// else bodies and property names, and for a variable named of inside a
// function expression, spec-coverage C-11 and spec-check C-09 and C-23.
//
// The cases extend spec-coverage AC-104 and spec-check AC-85 and AC-86. A
// completed do...while ends at its while condition, so the while is not a
// loop over the next statement. An else statement ends at its semicolon. A
// property or method named else, bare or quoted, is not a keyword. Inside
// a function expression, in a for-of head or in an ordinary array, of is a
// variable, so a slash after it is division. The helpers come from
// coverage_go_raw_string_test.go, check_ts_regex_test.go,
// ts_regex_regression_test.go, ts_regex_context_test.go,
// ts_regex_if_body_test.go and ts_regex_statement_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import "testing"

// ofCallbackHidden are files where a function expression declares a local
// variable named of and divides it on a later line, so the backtick after
// the slash opens a template literal that hides line 8. Each is lines 1 to
// 3, opener, the annotation on line 8, closer and the test.
var ofCallbackHidden = []struct {
	name           string
	opener, closer []string
}{
	{"division of a variable named of in a function in a for-of head", []string{
		"for (const fn of [function () {",
		"  const of=4; Math.abs(2)",
		"  of",
		"  / 2; const t=`a/",
	}, []string{"`;", "}]) {}"}},
	{"division of a variable named of in a function in an array", []string{
		"const callbacks = [function () {",
		"  const of=4; Math.abs(2)",
		"  of",
		"  / 2; const t=`a/",
	}, []string{"`;", "}];"}},
	// The function body wraps the code in a block. A block nested in the
	// function is still not in the for head, so of is a name.
	{"division of a variable named of in a block in a function in a for-of head", []string{
		"for (const fn of [function () { if (true) {",
		"  const of=4; Math.abs(2)",
		"  of",
		"  / 2; const t=`a/",
	}, []string{"`;", "} }]) {}"}},
}

// @ac AC-104
func TestCoverageTSOfInFunction(t *testing.T) {
	for _, tc := range ofCallbackHidden {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regressionPayload(tc.opener, tc.closer)...))
			requireAnnotationCoverage(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}
}

// @spec spec-check
// @ac AC-85
func TestCheckTSOfInFunctionReference(t *testing.T) {
	// The nosuch reference is inside the template literal, so the run is
	// clean.
	for _, tc := range ofCallbackHidden {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regressionPayload(tc.opener, tc.closer))...))
			requireNoDiagnostic(t, dir)
		})
	}
}

// loopElseLine9 is line 9 of the fixtures that define wrap, y and z.
const loopElseLine9 = "function wrap(x) {}; let y = 0, z = 0;"

// loopElseCase is one AC-86 case. When pair is true, the case runs twice:
// with the pair title, expecting paired, and with the negative control
// title, expecting control. Otherwise it runs once with the pair title.
type loopElseCase struct {
	name            string
	file            func(control bool) []string
	pair            bool
	paired, control statementVerdict
}

// withRest returns lines followed by the body and close of the test
// registered on the last of them.
func withRest(lines ...string) []string {
	return append(lines, reachRest...)
}

// doKeyLines returns the 14-line fixture with an object holding a key
// named do on line 9 and a describe callback whose while loop has the test
// as its body.
func doKeyLines(control bool) []string {
	return []string{
		"// @spec demo",
		"import { test, expect, describe } from 'vitest';",
		"",
		"// @ac AC-01",
		"test('demo/AC-01 before', () => {",
		"  expect(1).toBe(1);",
		"});",
		"",
		"let z = 0; const o = { do: 1 };",
		"describe('group', () => {",
		"// @ac AC-02",
		"while (z)",
		"  " + ifEndTest(control) + ";",
		"});",
	}
}

// @ac AC-86
func TestCheckTSLoopAndElseReachability(t *testing.T) {
	for _, tc := range []loopElseCase{
		// An else statement ends at its semicolon, so a test after it on the
		// same line or the next is unconditional.
		{"registration after an else statement following a single-statement if", func(c bool) []string {
			return reachLines(withRest("let y=0; if (y) y=1", reachPair("else y=2; ", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration after an else statement following a braced if", func(c bool) []string {
			return reachLines(withRest("let y=0; if (y) { y=1; }", reachPair("else y=2; ", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration on the line after an else statement", func(c bool) []string {
			return reachLines(withRest("let y=0; if (y) { y=1; }", "else y=2;", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},

		// A property named else, bare or quoted, before the test or inside its
		// body, is not a keyword.
		{"registration after an object with a property named else", func(c bool) []string {
			return reachLines(withRest(reachPair("const branch = { else: 0 }; ", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration whose body holds an object with a property named else", func(c bool) []string {
			return reachLines(withRest(reachPair("", c) + " const branch = { else: 0 };")...)
		}, true, statementClean, statementUnreachable},
		{"registration after an object with a quoted property named else", func(c bool) []string {
			return reachLines(withRest(reachPair("const branch = { 'else': 0 }; ", c))...)
		}, true, statementClean, statementUnreachable},

		// A completed do...while is not a while loop over the next statement.
		{"registration after a do while loop ended by a semicolon", func(c bool) []string {
			return reachLines(withRest("let y=0; do { y++; } while (y < 2);", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration after a do while loop without a semicolon", func(c bool) []string {
			return reachLines(withRest("let y=0; do { y++; } while (y < 2)", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration after a do while loop spanning lines", func(c bool) []string {
			return reachLines(withRest("let y=0; do {", "  y++;", "} while (y < 2)", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration after a do while loop whose while is on its own line", func(c bool) []string {
			return reachLines(withRest("let y=0; do { y++; }", "while (y < 2)", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},

		// The if body is the do statement, which ends at its while condition.
		{"registration after an if whose body is a do while loop", func(c bool) []string {
			return ifBodyLines(loopElseLine9, "if (z) do y++; while (y < 2)", ifEndTest(c)+";")
		}, true, statementClean, statementUnreachable},
		// The if is inside the test's own body, so the test is unconditional.
		{"registration whose one-line body holds an if", func(c bool) []string {
			return ifBodyLines(loopElseLine9, reachPair("", c)+" if (y) wrap(1) });")
		}, true, statementClean, statementUnreachable},

		// A key named do is not a do statement, so the while inside the
		// describe callback is a loop whose body is the test, and the AC-02
		// annotation on line 11, inside the callback, is unknown.
		{"registration as a while body in a callback after an object with a key named do", doKeyLines,
			true, statementUnknown, statementUnknown},

		// An else after a comment line is still a keyword, so the test is its
		// body and is unknown.
		{"registration as an else body after a comment line", func(bool) []string {
			return ifBodyLines(loopElseLine9, "if (y) wrap(1)", "// note", "else "+ifEndPaired)
		}, false, statementUnknown, 0},
		// A key or method named else in an object literal is not a keyword.
		{"registration after an object whose else key starts the next line", func(bool) []string {
			return ifBodyLines(loopElseLine9, "const o = {", "  else: 1 }; "+ifEndPaired)
		}, false, statementClean, 0},
		{"registration after an object with a method named else", func(bool) []string {
			return ifBodyLines(loopElseLine9, "const o = { else() { return 1 } }; "+ifEndPaired)
		}, false, statementClean, 0},
		// A while loop inside the do block does not leave a loop open.
		{"registration after a do block holding a while loop", func(bool) []string {
			return ifBodyLines(loopElseLine9, "do {", "  while (z) z--", "} while (y++ < 2)", ifEndPaired)
		}, false, statementClean, 0},
		// After the completed do...while, a real while loop's body is the
		// test on the next line, so the test is unknown.
		{"registration as the body of a while loop after a do while loop", func(bool) []string {
			return ifBodyLines(loopElseLine9, "do { y++ } while (y < 2); while (z)", "  "+ifEndPaired)
		}, false, statementUnknown, 0},
	} {
		controls := []bool{false}
		if tc.pair {
			controls = append(controls, true)
		}
		for _, control := range controls {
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
