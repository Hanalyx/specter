// ts_regex_do_while_test.go -- regression cases for where a do statement
// ends, for names that look like do or if, and for a regex in a nested
// for-of head, spec-coverage C-11 and spec-check C-09 and C-23.
//
// The cases extend spec-coverage AC-104 and spec-check AC-85 and AC-86. The
// while that ends a do comes after the do's body, so a while inside that
// body is a loop and the trailing while is not. A key named do, bare or
// quoted, and names such as $do, do$ and $if are not keywords. A regex
// that starts the iterable of a for-of loop inside a function in another
// for-of head is still a regex. The helpers come from
// coverage_go_raw_string_test.go, check_ts_regex_test.go,
// ts_regex_regression_test.go, ts_regex_context_test.go,
// ts_regex_statement_test.go and ts_regex_loop_else_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import "testing"

// nestedForVisible are the files where a regex starts the inner iterable on
// the line after of, so nothing opens a string before line 8.
var nestedForVisible = []struct {
	name, regexLine string
}{
	{"regex holding a backtick in a for-of head inside a function in a for-of head", "    /`/.source) {}"},
	{"regex holding an escaped backtick in a for-of head inside a function in a for-of head", "    /\\x60/.source) {}"},
}

// nestedForMiddle returns lines 4 to 7 of the nested for-of fixtures.
func nestedForMiddle(regexLine string) []string {
	return []string{
		"for (const callback of [function () {",
		"  for (const ch of",
		regexLine,
		"}]) { callback(); }",
	}
}

// @ac AC-104
func TestCoverageTSNestedForOfRegex(t *testing.T) {
	for _, tc := range nestedForVisible {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(nestedForMiddle(tc.regexLine)...)...))
			requireAnnotationCoverage(t, dir, 0, 100, []string{"AC-01", "AC-02"}, []string{})
		})
	}
}

// @spec spec-check
// @ac AC-85
func TestCheckTSNestedForOfRegexReference(t *testing.T) {
	// The reference on line 8 is read and reported.
	for _, tc := range nestedForVisible {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regexFixture(nestedForMiddle(tc.regexLine)...))...))
			requireOneNosuchRef(t, dir, "a.test.ts", 8)
		})
	}
}

// The import lines of the AC-86 fixtures, without and with describe.
const (
	doWhileImport         = "import { test, expect } from 'vitest';"
	doWhileImportDescribe = "import { test, expect, describe } from 'vitest';"
)

// doWhileLine9 is line 9 of most of the do fixtures: wrap, y, z, a function
// named $if and a variable named do$.
const doWhileLine9 = "function wrap(x) {}; let y = 0, z = 0; const $if = (v) => v, do$ = 0;"

// doWhileLines returns lines 1 to 8 of the AC-86 shape with importLine on
// line 2, then line9, line10 and tail, which starts on line 11.
func doWhileLines(importLine, line9, line10 string, tail ...string) []string {
	lines := []string{
		"// @spec demo",
		importLine,
		"",
		"// @ac AC-01",
		"test('demo/AC-01 before', () => {",
		"  expect(1).toBe(1);",
		"});",
		"",
		line9,
		line10,
	}
	return append(lines, tail...)
}

// doKeyLoopTail is lines 11 to 14 of the fixtures whose describe callback
// holds a while loop with the test as its body.
func doKeyLoopTail(control bool) []string {
	return []string{"// @ac AC-02", "while (z)", "  " + ifEndTest(control) + ";", "});"}
}

// @ac AC-86
func TestCheckTSDoWhileReachability(t *testing.T) {
	for _, tc := range []loopElseCase{
		// A key named do, bare or quoted, is not a do statement, so the while
		// in the describe callback is a loop whose body is the test.
		{"registration as a while body after a key named do on the line before the callback", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, "let z = 0; const o = { do: 1 };", "describe('group', () => {", doKeyLoopTail(c)...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after a key named do on the callback line", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, "", "let z = 0; const o = { do: 1 }; describe('group', () => {", doKeyLoopTail(c)...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after a quoted key named do on the callback line", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, "", "let z = 0; const o = { \"do\": 1 }; describe('group', () => {", doKeyLoopTail(c)...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after a key named do and a statement in the callback", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, "let z = 0; function wrap(x) {}", "const o = { do: 1 }; describe('group', () => { wrap(1);", doKeyLoopTail(c)...)
		}, true, statementUnknown, statementUnknown},

		// The first while inside a do body is a loop whose body is the test,
		// with or without braces around the do body.
		{"registration as a while body inside an unbraced do body", func(c bool) []string {
			return doWhileLines(doWhileImport, "let y = 0;", "",
				append(withRest("// @ac AC-02", "do", "  while (y)", "    "+reachPair("", c)), "while (false);")...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body inside a braced do body", func(c bool) []string {
			return doWhileLines(doWhileImport, "let y = 0;", "",
				append(withRest("// @ac AC-02", "do {", "  while (y)", "    "+reachPair("", c)), "} while (false);")...)
		}, true, statementUnknown, statementUnknown},

		// $do and an ordinary name in a while condition guard the test.
		{"registration as a while body whose condition is a name starting with a dollar", func(c bool) []string {
			return doWhileLines(doWhileImport, "const $do = 0;", "", withRest("// @ac AC-02", "while ($do)", "  "+reachPair("", c))...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body whose condition is an ordinary name", func(c bool) []string {
			return doWhileLines(doWhileImport, "const flag = 0;", "", withRest("// @ac AC-02", "while (flag)", "  "+reachPair("", c))...)
		}, true, statementUnknown, statementUnknown},

		// do$ is a name, so the while after it is a loop.
		{"registration as a while body after a name ending in do", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, doWhileLine9, "", "// @ac AC-02", "y = do$;", "while (z)", "  "+ifEndTest(c)+";")
		}, true, statementUnknown, statementUnknown},

		// The while that ends the do comes after the do's body, so the test
		// after it is unconditional.
		{"registration after a do whose body ends at a line break", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, doWhileLine9, "", "// @ac AC-02", "do wrap(1)", "while (y)", ifEndTest(c)+";")
		}, true, statementClean, statementUnreachable},
		{"registration after a do whose body is a while loop on the same line", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, doWhileLine9, "", "// @ac AC-02", "do while (z) z--; while (y)", ifEndTest(c)+";")
		}, true, statementClean, statementUnreachable},
		{"registration after a do whose body ends at a semicolon before the while line", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, doWhileLine9, "", "// @ac AC-02", "do y++;", "while (y < 2)", ifEndTest(c)+";")
		}, true, statementClean, statementUnreachable},
		{"registration after a do block holding a statement and a while loop", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, "function wrap(x) {}; let y = 0, z = 0;", "",
				"// @ac AC-02", "do {", "  wrap(1);", "  while (z) z--", "} while (y)", ifEndTest(c)+";")
		}, true, statementClean, statementUnreachable},

		// $if (y) is a call to a function named $if, not an if.
		{"registration after a call to a function named with a dollar and if", func(c bool) []string {
			return doWhileLines(doWhileImportDescribe, doWhileLine9, "", "// @ac AC-02", "$if (y)", ifEndTest(c)+";")
		}, true, statementClean, statementUnreachable},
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
