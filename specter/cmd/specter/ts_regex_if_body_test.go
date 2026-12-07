// ts_regex_if_body_test.go -- regression cases for a test registration that
// continues the single statement of an if body, spec-check C-23.
//
// The cases extend spec-check AC-86. In each file, line 12 is an if whose
// statement does not end on that line: it continues after an operator or
// inside an open call, so the registration on line 13 is part of the if
// body. That registration is unsupported, so the AC-02 annotation on line
// 11 is unknown whether or not the title carries the pair. The helpers come
// from coverage_go_raw_string_test.go, check_ts_regex_test.go,
// ts_regex_regression_test.go and ts_regex_context_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-check
package main

import "testing"

// ifBodyLines returns lines 1 to 8 of the AC-86 shape, then line 9, a blank
// line 10, the AC-02 annotation on line 11, and tail.
func ifBodyLines(line9 string, tail ...string) []string {
	lines := []string{
		"// @spec demo",
		"import { test, expect } from 'vitest';",
		"",
		"// @ac AC-01",
		"test('demo/AC-01 before', () => {",
		"  expect(1).toBe(1);",
		"});",
		"",
		line9,
		"",
		"// @ac AC-02",
	}
	return append(lines, tail...)
}

// @ac AC-86
func TestCheckTSIfBodyContinuedRegistration(t *testing.T) {
	for _, tc := range []struct {
		name string
		file func(control bool) []string
	}{
		{"registration continuing an if body after an operator", func(c bool) []string {
			return ifBodyLines("let x;",
				"if (true) x = 1 +",
				reachPair("", c),
				"  expect(1).toBe(1);",
				"});",
			)
		}},
		{"registration continuing an if body inside an open call", func(c bool) []string {
			return ifBodyLines("const x = 1; function wrap() {}",
				"if (true) wrap(x",
				reachPair(", ", c),
				"  expect(1).toBe(1);",
				"}));",
			)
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
				requireOneUnknownAt11(t, dir)
			})
		}
	}
}
