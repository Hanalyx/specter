// ts_regex_else_test.go -- regression cases for else bodies in the
// reachability scan, spec-check C-23.
//
// The cases extend spec-check AC-86. An else body is conditional, like an
// if body, so a test registered in one is an unsupported registration. An
// else statement or block that ends before the test leaves the test
// unconditional. else after a member dot is a property name, not a
// keyword. The helpers come from coverage_go_raw_string_test.go,
// check_ts_regex_test.go, ts_regex_context_test.go,
// ts_regex_if_body_test.go and ts_regex_statement_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-check
package main

import "testing"

// elseLine9 is line 9 of the else fixtures: wrap, y and an object with a
// property named else.
const elseLine9 = "function wrap(x) {}; let y = 0; const o = { else: 1 };"

// @ac AC-86
func TestCheckTSElseBody(t *testing.T) {
	// The registration is the else body, or inside it, so the AC-02
	// annotation on line 11 is unknown.
	for _, tc := range []struct {
		name string
		tail []string
	}{
		{"registration as an else body after an if statement", []string{
			"if (y) y = 1",
			"else " + ifEndPaired,
		}},
		{"registration as the final else body of an else if chain", []string{
			"if (y) y = 1",
			"else if (y > 1) y = 2",
			"else " + ifEndPaired,
		}},
		{"registration as an else body on the line after else", []string{
			"if (y) {",
			"  y = 1",
			"} else",
			"  " + ifEndPaired,
		}},
		{"registration inside an else block", []string{
			"if (y) {",
			"  y = 1",
			"} else {",
			"  " + ifEndPaired,
			"}",
		}},
	} {
		t.Run("spec-check/AC-86/"+tc.name, func(t *testing.T) {
			dir := reachWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(ifBodyLines(elseLine9, tc.tail...)...))
			requireOneUnknownAt11(t, dir)
		})
	}

	// The else body ends before the registration, so the registration is
	// unconditional. With the pair it reaches demo/AC-02; with the negative
	// control title the annotation on line 11 is a definite error.
	for _, tc := range []struct {
		name string
		tail func(control bool) []string
	}{
		{"registration after an else statement ended by a line break", func(c bool) []string {
			return []string{"if (y) y = 1", "else y = 2", ifEndTest(c) + ";"}
		}},
		{"registration after an else block", func(c bool) []string {
			return []string{"if (y) {", "  y = 1", "} else {", "  y = 2", "}", ifEndTest(c) + ";"}
		}},
		// else after the member dot is the property o.else, so line 13
		// ends the if body and no else follows.
		{"registration after a property named else", func(c bool) []string {
			return []string{"if (y) y = o.", "else", ifEndTest(c) + ";"}
		}},
	} {
		for _, control := range []bool{false, true} {
			name := "spec-check/AC-86/" + tc.name
			if control {
				name += "/negative control"
			}
			t.Run(name, func(t *testing.T) {
				dir := reachWorkspace(t)
				writeRawFile(t, dir, "a.test.ts", fixtureLines(ifBodyLines(elseLine9, tc.tail(control)...)...))
				if control {
					requireOnlyUnreachable(t, dir)
				} else {
					requireNoDiagnostic(t, dir)
				}
			})
		}
	}
}
