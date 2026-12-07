// coverage_ts_regex_test.go -- how the coverage annotation scan reads a
// TypeScript or JavaScript regex literal and block comment, spec-coverage
// C-11.
//
// A regex literal is data, like a string, so a backtick, quote or triple
// quote inside it opens no string. A block comment opens no string either,
// and scanning resumes after its end, so a backtick after the end of the
// comment on the same line opens a real template literal. A division slash
// starts no regex, so a backtick after it opens a real template literal and
// the annotation inside that literal is payload. The cases run through the
// CLI and read the exit code and the coverage --json document, because the
// criterion states its results there. The helpers come from
// coverage_go_raw_string_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-coverage
package main

import (
	"slices"
	"testing"
)

// regexHead is lines 1 to 3 of the AC-104 fixtures: the demo annotations and
// the test for AC-01.
var regexHead = []string{
	"// @spec demo",
	"// @ac AC-01",
	"test('demo/AC-01', () => { expect(1).toBe(1); });",
}

// regexTail is the AC-02 annotation and the test it sits above.
var regexTail = []string{
	"// @ac AC-02",
	"test('demo/AC-02', () => { expect(1).toBe(1); });",
}

// regexFixture returns lines 1 to 3, then middle, then the AC-02 lines.
func regexFixture(middle ...string) []string {
	lines := slices.Clone(regexHead)
	lines = append(lines, middle...)
	return append(lines, regexTail...)
}

// divisionFixture returns the AC-104 division file whose lines 4 onward are
// middle, followed by the line that annotates AC-02, the line that closes the
// template literal, and the test for AC-02. The check criteria put another
// annotation in place of the AC-02 line, so it is a parameter.
func divisionFixture(annotation string, middle ...string) []string {
	lines := slices.Clone(regexHead)
	lines = append(lines, middle...)
	return append(lines,
		annotation,
		"`;",
		"test('demo/AC-02', () => { expect(half).toBe(2); });",
	)
}

// divisionMiddles are lines 4 onward of the three division files, up to the
// annotation line. Each slash is division, so the backtick after it opens a
// template literal that the line holding a backtick and a semicolon closes.
var divisionMiddles = []struct {
	name  string
	lines []string
}{
	{"division of an operand", []string{
		"const total = 4;",
		"const half = total / 2; const t = `a/",
	}},
	{"division of a property named return", []string{
		"const obj = { return: 4 };",
		"const half = obj.return / 2; const t = `a/",
	}},
	{"division at the start of a continued line", []string{
		"const total = 4;",
		"const half = total",
		"  / 2; const t = `a/",
	}},
}

// @ac AC-104
func TestCoverageTSRegexLiteral(t *testing.T) {
	both := []string{"AC-01", "AC-02"}

	// Each variant is line 4, "const re = " followed by the variant and a
	// semicolon. Every one of them is a complete regex literal, so nothing on
	// line 4 opens a string and line 5 counts.
	for _, tc := range []struct{ name, variant string }{
		{"backtick in a regex", "/`/"},
		{"backtick in a character class", "/[`]/"},
		{"escaped backtick in a regex", "/\\`/"},
		{"triple double quote in a regex", "/\"\"\"/"},
		{"triple single quote in a regex", "/'''/"},
		{"slash and backtick in a character class", "/[/`]/"},
		{"escaped slash before a backtick", "/\\/`/"},
		{"quotes in a character class", "/['\"]/"},
	} {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(regexFixture("const re = "+tc.variant+";")...))
			requireDemo(t, dir, 0, 100, both, []string{})
		})
	}

	// Files whose line 4 or later holds no string opener. Each expects
	// exit 0, 100 percent and uncovered_acs [].
	for _, tc := range []struct {
		name, file string
		lines      []string
	}{
		// No line 4. A slash after the keyword return starts a regex.
		{"regex after return", "a.test.ts", []string{
			"// @spec demo",
			"// @ac AC-01",
			"test('demo/AC-01', () => { return /`/.test('a'); });",
			"// @ac AC-02",
			"test('demo/AC-02', () => { expect(1).toBe(1); });",
		}},
		// A slash after the closing parenthesis of an if condition starts a regex.
		{"regex after an if condition", "a.test.ts",
			regexFixture("const ok = true, s = 'a'; if (ok) /`/.test(s);")},
		// The first variant in a JavaScript file.
		{"backtick in a regex in a JavaScript file", "a.test.js",
			regexFixture("const re = /`/;")},
		// The slash and the backtick are inside a line comment.
		{"slash and backtick in a line comment", "a.test.ts",
			regexFixture("const n = 2; // a slash / and a backtick ` here")},
		// The block comment ends on line 4, and code follows it.
		{"backtick in a one-line block comment", "a.test.ts",
			regexFixture("const m = /* a ` */ 3;")},
		// The block comment opens on line 4 and ends on line 5.
		{"backtick in a two-line block comment", "a.test.ts",
			regexFixture("/* a backtick ` in", "   a comment */ const m = 3;")},
		// Line 5 continues the expression on line 4, which ends with &&, so
		// its leading slash starts a regex.
		{"regex at the start of a line after an operator", "a.test.ts",
			regexFixture("const s = 'a'; const ok = true &&", "  /`/.test(s);")},
	} {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, tc.file, fixtureLines(tc.lines...))
			requireDemo(t, dir, 0, 100, both, []string{})
		})
	}

	// The only AC-02 annotation is the star line inside the block comment,
	// line 5. It still counts, and its backtick opens nothing.
	t.Run("spec-coverage/AC-104/star annotation whose prose holds a backtick", func(t *testing.T) {
		dir := rawStringWorkspace(t)
		lines := append(slices.Clone(regexHead),
			"/*",
			" * @ac AC-02 see the ` mark",
			" */",
			"test('demo/AC-02', () => { expect(1).toBe(1); });",
		)
		writeRawFile(t, dir, "a.test.ts", fixtureLines(lines...))
		requireDemo(t, dir, 0, 100, both, []string{})
	})

	// The slash is division, so the backtick after it opens a template
	// literal and the AC-02 line inside it is payload.
	for _, tc := range divisionMiddles {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(divisionFixture("// @ac AC-02", tc.lines...)...))
			requireDemo(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}

	// Scanning resumes after the end of a block comment, so a backtick later
	// on the same line opens a real template literal. It closes on the line
	// after the AC-02 annotation, so that annotation is payload. A scanner
	// that skips the rest of the line after the end of the comment reads the
	// annotation as real.
	for _, tc := range []struct {
		name    string
		comment []string
	}{
		{"template literal opened after a one-line block comment", []string{
			"const m = /* a ` */ `payload",
		}},
		{"template literal opened after a two-line block comment", []string{
			"/* a backtick ` in",
			"   a comment */ const m = `payload",
		}},
	} {
		t.Run("spec-coverage/AC-104/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			lines := append(slices.Clone(regexHead), tc.comment...)
			lines = append(lines,
				"// @ac AC-02",
				"`;",
				"test('demo/AC-02', () => { expect(1).toBe(1); });",
			)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(lines...))
			requireDemo(t, dir, 1, 50, []string{"AC-01"}, []string{"AC-02"})
		})
	}
}
