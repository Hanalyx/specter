// ts_regex_name_chars_test.go -- regression cases for keywords joined to
// more name characters, for do statements around a real while loop, and
// for division after a non-ASCII name, spec-coverage C-11 and spec-check
// C-09 and C-23.
//
// The cases extend spec-coverage AC-104 and spec-check AC-85 and AC-86. A
// keyword joined to more name characters is part of that name: a $, a \
// that starts a Unicode escape, or a non-ASCII character such as pi or a
// combining mark, before or after it. A do statement that ends before a
// real while loop, or holds one, does not make that loop the end of the
// do. The helpers come from coverage_go_raw_string_test.go,
// check_ts_regex_test.go, ts_regex_regression_test.go,
// ts_regex_context_test.go, ts_regex_statement_test.go,
// ts_regex_loop_else_test.go and ts_regex_do_while_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Non-ASCII characters are written as \u escapes, so \u03c0 is pi and
// \u0301 is a combining acute accent; the fixture holds their UTF-8 bytes.
// A \\u03c0 is a backslash, a u and four digits in the fixture, which is a
// Unicode escape in JavaScript. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import "testing"

// nameCharsHidden are files where real division follows a name that holds
// a non-ASCII character, so the backtick after the slash opens a template
// literal that hides line 6. Each is lines 1 to 3, opener, the annotation,
// the closing line and the test.
var nameCharsHidden = []struct {
	name   string
	opener []string
}{
	{"division after a name made of pi and do", []string{
		"const \u03c0do=4; const v=\u03c0do",
		"  / 2; const t=`a/",
	}},
	{"division after a name made of do and pi", []string{
		"const do\u03c0=4; const v=do\u03c0",
		"  / 2; const t=`a/",
	}},
}

// @ac AC-104
func TestCoverageTSNonASCIIName(t *testing.T) {
	for _, tc := range nameCharsHidden {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regressionPayload(tc.opener, []string{"`;"})...))
			requireAnnotationCoverage(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}
}

// @spec spec-check
// @ac AC-85
func TestCheckTSNonASCIINameReference(t *testing.T) {
	// The nosuch reference is inside the template literal, so the run is
	// clean.
	for _, tc := range nameCharsHidden {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regressionPayload(tc.opener, []string{"`;"}))...))
			requireNoDiagnostic(t, dir)
		})
	}
}

// whileGuardLines returns the fixture whose line 9 is line9 and whose line
// 12 is a while loop on cond, with the test as its body on line 13.
func whileGuardLines(line9, cond string, control bool) []string {
	return doWhileLines(doWhileImport, line9, "",
		withRest("// @ac AC-02", "while ("+cond+")", "  "+reachPair("", control))...)
}

// flagLine9 is line 9 of the fixtures that loop on flag.
const flagLine9 = "let flag = 0;"

// @ac AC-86
func TestCheckTSNameCharsReachability(t *testing.T) {
	for _, tc := range []loopElseCase{
		// A keyword joined to more name characters is part of the name, so
		// each condition is a name and the while is a real loop whose body is
		// the test.
		{"registration as a while body whose condition is an ordinary name", func(c bool) []string {
			return whileGuardLines(flagLine9, "flag", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body whose condition is do after a dollar", func(c bool) []string {
			return whileGuardLines("let $do = 0;", "$do", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body whose condition is do after pi", func(c bool) []string {
			return whileGuardLines("let \u03c0do = 0;", "\u03c0do", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body whose condition is do before pi", func(c bool) []string {
			return whileGuardLines("let do\u03c0 = 0;", "do\u03c0", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body whose condition is do after pi and an underscore", func(c bool) []string {
			return whileGuardLines("let \u03c0_do = 0;", "\u03c0_do", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body whose condition is do before a combining accent", func(c bool) []string {
			return whileGuardLines("const do\u0301 = 0;", "do\u0301", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body whose condition is do before a Unicode escape", func(c bool) []string {
			return whileGuardLines("const do\\u03c0 = 0;", "do\\u03c0", c)
		}, true, statementUnknown, statementUnknown},

		// A do statement that ends before a real while loop, or holds one,
		// leaves that loop guarding the test.
		{"registration as a while body after a do with an empty body", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				withRest("// @ac AC-02", "do ; while (false)", "while (flag)", "  "+reachPair("", c))...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after a do whose body is a do", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				withRest("// @ac AC-02", "do do {} while (false); while (false)", "while (flag)", "  "+reachPair("", c))...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after a do whose body is a labeled block", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				withRest("// @ac AC-02", "do label: {} while (false);", "while (flag)", "  "+reachPair("", c))...)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body inside an unbraced do body after a comment", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				append(withRest("// @ac AC-02", "do /* body */", "  while (flag)", "    "+reachPair("", c)), "while (false);")...)
		}, true, statementUnknown, statementUnknown},

		// The do body ends at its line break, so the while on the next line
		// ends the do and the test after it is unconditional.
		{"registration after a do whose body is an increment without a semicolon", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				withRest("// @ac AC-02", "do flag++", "while (false)", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration after a do whose body is a string without a semicolon", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				withRest("// @ac AC-02", "do \"ok\"", "while (false)", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		// A completed for-of loop with an empty object binding leaves the
		// test unconditional.
		{"registration after a for-of loop with an empty object binding", func(c bool) []string {
			return doWhileLines(doWhileImport, "const arr = [{}];", "",
				withRest("// @ac AC-02", "for (const {} of arr) {}", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		// A call to a function named pi joined to test is not a
		// registration, so the real test after it is the one the AC-02
		// annotation documents.
		{"registration after a call to a function named pi joined to test", func(c bool) []string {
			return doWhileLines(doWhileImport, "const \u03c0test = (name, fn) => fn();", "",
				"// @ac AC-02", "\u03c0test('demo/AC-02 decoy', () => {}); "+ifEndTest(c)+";")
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
