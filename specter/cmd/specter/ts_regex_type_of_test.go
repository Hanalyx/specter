// ts_regex_type_of_test.go -- a regression case for a TypeScript type named
// of used after as inside an ordinary parenthesis, spec-coverage C-11 and
// spec-check C-09.
//
// The case extends spec-coverage AC-104 and spec-check AC-85. of is the
// for-of keyword only inside a for head. Inside any other parenthesis it is
// a name, even right after an operand such as 4 as, so the slash on the
// next line is division and the backtick after it opens a template literal.
// The helpers come from coverage_go_raw_string_test.go,
// check_ts_regex_test.go, ts_regex_regression_test.go and
// ts_regex_context_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. The fixture is TypeScript, not JavaScript: it declares a type, so
// Node does not accept it, while TypeScript reads lines 5 and 6 as
// (4 as of) / 2.
//
// @spec spec-coverage
package main

import "testing"

// typeOfLines returns the fixture with the AC-02 annotation on line 7, in
// the template literal that opens after the division on line 6.
func typeOfLines() []string {
	return regressionPayload([]string{
		"type of = number;",
		"const r = (4 as of",
		" / 2); const t = `a/",
	}, []string{"`;"})
}

// typeOfName is the subtest name both criteria share.
const typeOfName = "division after a type named of following as in a parenthesis"

// @ac AC-104
func TestCoverageTSTypeNamedOf(t *testing.T) {
	t.Run("spec-coverage/AC-104/"+typeOfName, func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(typeOfLines()...))
		requireAnnotationCoverage(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
	})
}

// @spec spec-check
// @ac AC-85
func TestCheckTSTypeNamedOfReference(t *testing.T) {
	// The nosuch reference on line 7 is inside the template literal, so the
	// run is clean.
	t.Run("spec-check/AC-85/"+typeOfName, func(t *testing.T) {
		dir := rawStringWorkspace(t)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(asNosuchFixture(typeOfLines())...))
		requireNoDiagnostic(t, dir)
	})
}
