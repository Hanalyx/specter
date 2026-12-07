// ts_regex_unicode_space_test.go -- regression cases for white space,
// ASCII or Unicode, between a keyword or call and what comes before it,
// spec-coverage C-11 and spec-check C-09 and C-23.
//
// The cases extend spec-coverage AC-104 and spec-check AC-85 and AC-86.
// White space ends a name; it never joins one. A no-break space, an em
// space or U+FEFF before while or test, or after do or typeof, separates
// tokens the way an ASCII space does. The helpers come from
// coverage_go_raw_string_test.go, check_ts_regex_test.go,
// ts_regex_regression_test.go, ts_regex_context_test.go,
// ts_regex_statement_test.go, ts_regex_loop_else_test.go,
// ts_regex_do_while_test.go and ts_regex_name_chars_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Non-ASCII characters are written as \u escapes: \u00a0 is a no-break
// space, \u2003 an em space, \ufeff U+FEFF and \u03c0 pi. The fixtures hold
// their UTF-8 bytes. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import "testing"

// typeofLine is line 4 of the typeof fixtures: typeof, a no-break space,
// then a regex holding a backtick.
const typeofLine = "const kind = typeof\u00a0/`/;"

// @ac AC-104
func TestCoverageTSRegexAfterTypeofSpace(t *testing.T) {
	// The slash after typeof starts a regex, so the backtick in it opens
	// nothing and the AC-02 annotation on line 5 counts.
	t.Run("spec-coverage/AC-104/regex after typeof and a no-break space", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(typeofLine)...))
		requireAnnotationCoverage(t, dir, 0, 100, []string{"AC-01", "AC-02"}, []string{})
	})
}

// @spec spec-check
// @ac AC-85
func TestCheckTSRegexAfterTypeofSpaceReference(t *testing.T) {
	// The reference on line 5 is read and reported.
	t.Run("spec-check/AC-85/regex after typeof and a no-break space", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regexFixture(typeofLine))...))
		requireOneNosuchRef(t, dir, "a.test.ts", 5)
	})
}

// spaceWhileLines returns the fixture whose line 12 is space, then a while
// loop on flag, with the test as its body on line 13.
func spaceWhileLines(space string, control bool) []string {
	return doWhileLines(doWhileImport, flagLine9, "",
		withRest("// @ac AC-02", space+"while (flag)", "  "+reachPair("", control))...)
}

// spaceTestLines returns the fixture whose line 12 is before, then the
// test header.
func spaceTestLines(line9, before string, control bool) []string {
	return doWhileLines(doWhileImport, line9, "", withRest("// @ac AC-02", reachPair(before, control))...)
}

// @ac AC-86
func TestCheckTSUnicodeSpaceReachability(t *testing.T) {
	for _, tc := range []loopElseCase{
		// White space before while leaves while a keyword, so the loop's body
		// is the test.
		{"registration as a while body after a space before while", func(c bool) []string {
			return spaceWhileLines(" ", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after a no-break space before while", func(c bool) []string {
			return spaceWhileLines("\u00a0", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after an em space before while", func(c bool) []string {
			return spaceWhileLines("\u2003", c)
		}, true, statementUnknown, statementUnknown},
		{"registration as a while body after U+FEFF before while", func(c bool) []string {
			return spaceWhileLines("\ufeff", c)
		}, true, statementUnknown, statementUnknown},
		// A name made of pi and do is a name, so the while is a loop.
		{"registration as a while body whose condition is a name made of pi and do", func(c bool) []string {
			return whileGuardLines("let \u03c0do = 0;", "\u03c0do", c)
		}, true, statementUnknown, statementUnknown},

		// White space or a block before test leaves a real registration.
		{"registration after a space", func(c bool) []string {
			return spaceTestLines(flagLine9, " ", c)
		}, true, statementClean, statementUnreachable},
		{"registration after a no-break space", func(c bool) []string {
			return spaceTestLines(flagLine9, "\u00a0", c)
		}, true, statementClean, statementUnreachable},
		{"registration after an em space", func(c bool) []string {
			return spaceTestLines(flagLine9, "\u2003", c)
		}, true, statementClean, statementUnreachable},
		{"registration after U+FEFF", func(c bool) []string {
			return spaceTestLines(flagLine9, "\ufeff", c)
		}, true, statementClean, statementUnreachable},
		{"registration after an empty block", func(c bool) []string {
			return spaceTestLines(flagLine9, "{}", c)
		}, true, statementClean, statementUnreachable},
		// A call to pi joined to test, or to a member named test after a dot
		// and a no-break space, is not a registration, so the real test after
		// it is the one the AC-02 annotation documents.
		{"registration after a call to a function named pi joined to test", func(c bool) []string {
			return spaceTestLines("const \u03c0test = (name, fn) => fn();", "\u03c0test('demo/AC-02 decoy', () => {}); ", c)
		}, true, statementClean, statementUnreachable},
		{"registration after a member call with a no-break space after the dot", func(c bool) []string {
			return spaceTestLines("const o = { test: (name, fn) => fn() };", "o.\u00a0test('demo/AC-02 decoy', () => {}); ", c)
		}, true, statementClean, statementUnreachable},

		// White space after do, or before the while that ends a do, leaves
		// the do complete, so the test after it is unconditional.
		{"registration after a do with a space before its block", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				withRest("// @ac AC-02", "do {} while (flag)", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration after a do with a no-break space before its block", func(c bool) []string {
			return doWhileLines(doWhileImport, flagLine9, "",
				withRest("// @ac AC-02", "do\u00a0{} while (flag)", reachPair("", c))...)
		}, true, statementClean, statementUnreachable},
		{"registration after a do with a no-break space before its while", func(c bool) []string {
			return doWhileLines(doWhileImport, "let y = 0;", "",
				"// @ac AC-02", "do y++;\u00a0while (y < 2)", ifEndTest(c)+";")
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

// @ac AC-86
func TestCheckTSMemberKeywordAfterSpace(t *testing.T) {
	// A keyword after a member dot and a no-break space is a property, so
	// o.<nbsp>while (y) calls a method named while. It is not a loop, so
	// the test on the next line is unconditional.
	for _, control := range []bool{false, true} {
		name := "spec-check/AC-86/registration after a method named while called after a no-break space"
		if control {
			name += "/negative control"
		}
		t.Run(name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(doWhileLines(doWhileImport,
				"const o = { while: (v) => v }; let y = 0;", "",
				"// @ac AC-02", "o.\u00a0while (y)", ifEndTest(control)+";")...))
			if control {
				requireOnlyUnreachable(t, dir)
			} else {
				requireNoDiagnostic(t, dir)
			}
		})
	}
}

// regexFlagsLine is line 4 of the regex flag fixtures: a regex with the
// flag i, a no-break space, instanceof, then a regex holding a backtick.
const regexFlagsLine = "const kind = /x/i\u00a0instanceof /`/.constructor;"

// regexFlagsName is the subtest name both criteria share.
const regexFlagsName = "regex after instanceof following regex flags and a no-break space"

// @spec spec-coverage
// @ac AC-104
func TestCoverageTSRegexFlagsBeforeSpace(t *testing.T) {
	// The no-break space is white space, not a flag, so it ends the flags
	// of /x/i. instanceof is then an operator, the next slash starts a
	// regex, and the backtick in it opens nothing, so line 5 counts.
	t.Run("spec-coverage/AC-104/"+regexFlagsName, func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture(regexFlagsLine)...))
		requireAnnotationCoverage(t, dir, 0, 100, []string{"AC-01", "AC-02"}, []string{})
	})
}

// @spec spec-check
// @ac AC-85
func TestCheckTSRegexFlagsBeforeSpaceReference(t *testing.T) {
	// The reference on line 5 is read and reported.
	t.Run("spec-check/AC-85/"+regexFlagsName, func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(regexFixture(regexFlagsLine))...))
		requireOneNosuchRef(t, dir, "a.test.ts", 5)
	})
}
