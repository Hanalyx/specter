// check_ts_regex_test.go -- how check --test reads a TypeScript regex
// literal and block comment, spec-check C-09 and C-23.
//
// The reference scan follows the rule of spec-coverage C-11: a backtick
// inside a regex literal or block comment opens no string, and a division
// slash starts no regex. The reachability scan finds test bodies and scopes
// from code only, so a brace, quote or backtick inside a regex literal or
// block comment neither opens nor closes a scope. The cases run through the
// CLI and read the exit code, the check --test --json document and the text
// output, because the criteria state their results there. A reported
// location must name the fixture file in the workspace, not only a file
// with the same base name. The helpers come from
// coverage_go_raw_string_test.go, coverage_go_comment_test.go and
// coverage_ts_regex_test.go.
//
// Every fixture line is an interpreted Go string in a slice, so the
// repository's own scan of this file reads only the annotations above each
// test. Every fixture is a program Node accepts.
//
// @spec spec-check
package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

// nosuchFixture returns lines 1 to 3 of the AC-85 fixtures, then middle, then
// the reference to the spec that does not exist and the test below it.
func nosuchFixture(middle ...string) []string {
	lines := slices.Clone(regexHead)
	lines = append(lines, middle...)
	return append(lines, "// @spec nosuch", "test('nosuch', () => { expect(1).toBe(1); });")
}

// location is one file and line a diagnostic reports, with the file made
// relative to the workspace root.
type location struct {
	file string
	line int
}

var (
	// quotedLocation matches the whole content of a quoted string that is a
	// location: a path, which may hold spaces, then :LINE and an optional
	// :COL.
	quotedLocation = regexp.MustCompile("^(.+?):([0-9]+)(?::[0-9]+)?$")
	// bareLocation matches an unquoted location: a path with no space, quote,
	// bracket, parenthesis or colon, then :LINE and an optional :COL.
	bareLocation = regexp.MustCompile("([^\\s\"'()\\[\\]:]+):([0-9]+)(?::[0-9]+)?")
)

// isWordByte reports whether c is an ASCII letter, digit or underscore.
func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// locations returns the locations text reports, in the order they appear.
// A quoted string, in double quotes or in single quotes that do not follow a
// letter or digit, is read as a whole: it is one location if its content ends
// in :LINE or :LINE:COL, and it is ignored otherwise. Text inside a quoted
// string is never read again as an unquoted location, so "wrong a.test.ts:11"
// does not report a.test.ts. An unquoted location must not follow a colon or
// be followed by a digit or by a colon and a digit, so a.test.ts:110 does
// not report line 11.
func locations(dir, text string) []location {
	type found struct {
		pos int
		loc location
	}
	var all []found
	masked := []byte(text)
	for i := 0; i < len(text); i++ {
		q := text[i]
		if q != '"' && q != '\'' || q == '\'' && i > 0 && isWordByte(text[i-1]) {
			continue
		}
		end := strings.IndexByte(text[i+1:], q)
		if end < 0 {
			continue
		}
		end += i + 1
		if m := quotedLocation.FindStringSubmatch(text[i+1 : end]); m != nil {
			n, _ := strconv.Atoi(m[2])
			all = append(all, found{i, location{workspacePath(dir, m[1]), n}})
		}
		for j := i; j <= end; j++ {
			masked[j] = ' '
		}
		i = end
	}
	rest := string(masked)
	for _, ix := range bareLocation.FindAllStringSubmatchIndex(rest, -1) {
		start, stop := ix[0], ix[1]
		if start > 0 && rest[start-1] == ':' {
			continue
		}
		if stop < len(rest) && (rest[stop] >= '0' && rest[stop] <= '9' ||
			rest[stop] == ':' && stop+1 < len(rest) && rest[stop+1] >= '0' && rest[stop+1] <= '9') {
			continue
		}
		n, _ := strconv.Atoi(rest[ix[4]:ix[5]])
		all = append(all, found{start, location{workspacePath(dir, rest[ix[2]:ix[3]]), n}})
	}
	slices.SortStableFunc(all, func(a, b found) int { return a.pos - b.pos })
	out := make([]location, 0, len(all))
	for _, f := range all {
		out = append(out, f.loc)
	}
	return out
}

// workspacePath returns the path a diagnostic reports, cleaned and made
// relative to the workspace root dir, so a.test.ts and ./a.test.ts are the
// same file and wrong/a.test.ts is a different one.
func workspacePath(dir, path string) string {
	if filepath.IsAbs(path) {
		roots := []string{dir}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			roots = append(roots, real)
		}
		for _, root := range roots {
			rel, err := filepath.Rel(root, path)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
				return filepath.ToSlash(rel)
			}
		}
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(filepath.Clean(path))
}

// reportsLocation reports whether text names line of file, where file is
// relative to the workspace root dir. A path that names another file, such
// as wrong/a.test.ts, xa.test.ts or the quoted "wrong a.test.ts", does not
// match, and neither does a longer line number such as a.test.ts:110. A
// column after the line, as in a.test.ts:11:1, is allowed and ignored.
func reportsLocation(dir, text, file string, line int) bool {
	return slices.Contains(locations(dir, text), location{file, line})
}

// requireOneNosuchRef runs check --test --json and requires exit 1 and
// exactly one unknown_spec_ref: an error with spec_id nosuch whose message
// names file at line. Diagnostics of other kinds are not counted.
func requireOneNosuchRef(t *testing.T, dir, file string, line int) {
	t.Helper()
	code, report := runCheckJSON(t, dir)
	if code != 1 {
		t.Errorf("want exit 1, got %d", code)
	}
	var refs []checker.CheckDiagnostic
	for _, d := range report.Diagnostics {
		if d.Kind == "unknown_spec_ref" {
			refs = append(refs, d)
		}
	}
	if len(refs) != 1 {
		t.Errorf("want exactly one unknown_spec_ref, got %+v", report.Diagnostics)
		return
	}
	d := refs[0]
	if d.Severity != "error" || d.SpecID != "nosuch" || !reportsLocation(dir, d.Message, file, line) {
		t.Errorf("want an unknown_spec_ref error for nosuch naming %s:%d, got %+v", file, line, d)
	}
}

// @ac AC-85
func TestCheckTSRegexReference(t *testing.T) {
	// Nothing before the nosuch line opens a string, so the reference is read
	// and reported at its own line.
	for _, tc := range []struct {
		name  string
		lines []string
		line  int
	}{
		{"backtick in a regex", nosuchFixture("const re = /`/;"), 5},
		{"regex after an if condition", nosuchFixture("const ok = true, s = 'a'; if (ok) /`/.test(s);"), 5},
		{"backtick in a one-line block comment", nosuchFixture("const m = /* a ` */ 3;"), 5},
		{"regex at the start of a line after an operator",
			nosuchFixture("const s = 'a'; const ok = true &&", "  /`/.test(s);"), 6},
	} {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(tc.lines...))
			requireOneNosuchRef(t, dir, "a.test.ts", tc.line)
		})
	}

	// The slash is division, so the backtick after it opens a template
	// literal and the nosuch line inside it is payload.
	for _, tc := range divisionMiddles {
		t.Run("spec-check/AC-85/"+tc.name, func(t *testing.T) {
			dir := rawStringWorkspace(t)
			writeRawFile(t, dir, "a.test.ts", fixtureLines(divisionFixture("// @spec nosuch", tc.lines...)...))
			stdout, stderr, code := runCLISplit(t, dir, "check", "--test", "--json")
			report := readWalkDocument[checker.CheckResult](t, stdout)
			if code != 0 {
				t.Errorf("want exit 0, got %d:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
			for _, d := range report.Diagnostics {
				if d.SpecID == "nosuch" || strings.Contains(d.Message, "nosuch") {
					t.Errorf("want no diagnostic that names nosuch, got %+v", d)
				}
			}
		})
	}
}

// reachWorkspace writes the AC-86 and AC-87 workspace: a Tier 1 spec demo
// declaring AC-01 and AC-02, and a manifest with settings.strictness
// zero-tolerance and no tests_glob.
func reachWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeManifestWithStrictness(t, dir, "zero-tolerance")
	writeSpec(t, dir, "demo.spec.yaml", minimalValidSpec("demo", 1, "AC-01", "AC-02"))
	return dir
}

// The line 12 titles. The second carries no pair, so the AC-02 annotation
// on line 11 has no supported route.
const (
	reachTitle       = "demo/AC-02 after"
	reachNoPairTitle = "second case has no token"
)

// reachFixture returns the 14-line a.test.ts of AC-86 and AC-87: body is
// line 6, middle is line 9 and title is the line 12 test title. Lines 3, 8
// and 10 are blank.
func reachFixture(body, middle, title string) string {
	return fixtureLines(
		"// @spec demo",
		"import { test, expect } from 'vitest';",
		"",
		"// @ac AC-01",
		"test('demo/AC-01 before', () => {",
		"  "+body,
		"});",
		"",
		middle,
		"",
		"// @ac AC-02",
		"test('"+title+"', () => {",
		"  expect(1).toBe(1);",
		"});",
	)
}

// reachBody is line 6 of the AC-86 fixtures.
const reachBody = "expect(1).toBe(1);"

// namesPair reports whether text names pair as a whole token, so demo/AC-02
// does not match demo/AC-020 or xdemo/AC-02.
func namesPair(text, pair string) bool {
	re := regexp.MustCompile("(^|[^A-Za-z0-9_./-])" + regexp.QuoteMeta(pair) + "($|[^A-Za-z0-9_-])")
	return re.MatchString(text)
}

// unreachableProblems checks that d is an unreachable_annotation error whose
// message names a.test.ts:11 in the workspace dir and demo/AC-02.
func unreachableProblems(dir string, d checker.CheckDiagnostic) []string {
	if d.Kind != "unreachable_annotation" || d.Severity != "error" ||
		!reportsLocation(dir, d.Message, "a.test.ts", 11) || !namesPair(d.Message, "demo/AC-02") {
		return []string{fmt.Sprintf("want an unreachable_annotation error naming a.test.ts:11 and demo/AC-02, got %+v", d)}
	}
	return nil
}

// runCheckJSON runs check --test --json and returns the exit code and the
// decoded document. A stdout that is not one JSON document stops the test.
func runCheckJSON(t *testing.T, dir string) (int, checker.CheckResult) {
	t.Helper()
	stdout, stderr, code := runCLISplit(t, dir, "check", "--test", "--json")
	if stderr != "" {
		t.Logf("stderr:\n%s", stderr)
	}
	return code, readWalkDocument[checker.CheckResult](t, stdout)
}

// requireNoDiagnostic runs check --test --json and requires exit 0 and an
// empty diagnostics list.
func requireNoDiagnostic(t *testing.T, dir string) {
	t.Helper()
	code, report := runCheckJSON(t, dir)
	if code != 0 {
		t.Errorf("want exit 0, got %d", code)
	}
	if len(report.Diagnostics) != 0 {
		t.Errorf("want no diagnostic, got %+v", report.Diagnostics)
	}
}

// requireOnlyUnreachable runs check --test --json and requires exit 1 and
// exactly one diagnostic, the unreachable_annotation error for line 11. It
// also requires no unreachable_annotation_unknown, which the count already
// implies; the separate check names that failure when it happens.
func requireOnlyUnreachable(t *testing.T, dir string) {
	t.Helper()
	code, report := runCheckJSON(t, dir)
	if code != 1 {
		t.Errorf("want exit 1, got %d", code)
	}
	for _, d := range report.Diagnostics {
		if d.Kind == "unreachable_annotation_unknown" {
			t.Errorf("want no unreachable_annotation_unknown, got %+v", d)
		}
	}
	if len(report.Diagnostics) != 1 {
		t.Errorf("want exactly one diagnostic, got %+v", report.Diagnostics)
		return
	}
	for _, p := range unreachableProblems(dir, report.Diagnostics[0]) {
		t.Error(p)
	}
}

// requireOneUnreachable runs check --test --json and requires exit 1 and
// exactly one unreachable_annotation diagnostic, an error for line 11.
func requireOneUnreachable(t *testing.T, dir string) {
	t.Helper()
	code, report := runCheckJSON(t, dir)
	if code != 1 {
		t.Errorf("want exit 1, got %d", code)
	}
	var found []checker.CheckDiagnostic
	for _, d := range report.Diagnostics {
		if d.Kind == "unreachable_annotation" {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Errorf("want exactly one unreachable_annotation, got %+v", report.Diagnostics)
		return
	}
	for _, p := range unreachableProblems(dir, found[0]) {
		t.Error(p)
	}
}

// requireReachCoverage runs coverage --json --strictness annotation and
// requires exit 0, demo at 100 percent with uncovered_acs [], and the
// criterion rows for AC-01 and AC-02 each listing files [a.test.ts].
func requireReachCoverage(t *testing.T, dir string) {
	t.Helper()
	stdout, stderr, code := runCLISplit(t, dir, "coverage", "--json", "--strictness", "annotation")
	v, err := parseDemo(stdout)
	if err != nil {
		t.Fatalf("%v (exit %d):\n%s\nstderr:\n%s", err, code, stdout, stderr)
	}
	if code != 0 {
		t.Errorf("want exit 0, got %d\nstderr:\n%s", code, stderr)
	}
	p := verdictProblems(v, 100, []string{"AC-01", "AC-02"}, []string{})
	p = append(p, rowFileProblems(v, map[string][]string{
		"AC-01": {"a.test.ts"},
		"AC-02": {"a.test.ts"},
	})...)
	for _, msg := range p {
		t.Error(msg)
	}
}

// diagKey is what the text and JSON forms must agree on for one diagnostic.
type diagKey struct {
	kind, severity, file string
	line                 int
	pair                 string
}

var (
	// keyPair finds the first spec/AC pair token in a message.
	keyPair = regexp.MustCompile("(?:^|[^A-Za-z0-9_./-])([A-Za-z0-9_.-]+/AC-[0-9]+)(?:$|[^A-Za-z0-9_-])")
	// textDiagnostic matches one text diagnostic line: the severity word, the
	// kind in brackets, then the rest of the line. The rest holds the spec id
	// and the message, and no separator between them is assumed.
	textDiagnostic = regexp.MustCompile("^(error|warn|info) \\[([a-z_]+)\\] (.*)$")
)

// keyOf builds the comparison key from a kind, a JSON severity and the text
// that carries the message. The file and line are the first location that
// locations reads, so text and JSON are read the same way.
func keyOf(dir, kind, severity, message string) diagKey {
	k := diagKey{kind: kind, severity: severity}
	if locs := locations(dir, message); len(locs) > 0 {
		k.file, k.line = locs[0].file, locs[0].line
	}
	if m := keyPair.FindStringSubmatch(message); m != nil {
		k.pair = m[1]
	}
	return k
}

// textDiagnosticLines returns the diagnostic lines of text check output.
func textDiagnosticLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if textDiagnostic.MatchString(l) {
			lines = append(lines, l)
		}
	}
	return lines
}

// textKeys builds the comparison keys of text diagnostic lines from the
// fields on each line, not from a reconstruction of its layout. The text
// severity word warn is the JSON severity warning.
func textKeys(dir string, lines []string) []diagKey {
	var keys []diagKey
	for _, l := range lines {
		m := textDiagnostic.FindStringSubmatch(l)
		severity := m[1]
		if severity == "warn" {
			severity = "warning"
		}
		keys = append(keys, keyOf(dir, m[2], severity, m[3]))
	}
	return keys
}

// sortedDiagKeys returns keys in a fixed order so two lists compare as sets with
// counts.
func sortedDiagKeys(keys []diagKey) []diagKey {
	out := slices.Clone(keys)
	slices.SortFunc(out, func(a, b diagKey) int {
		return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
	})
	return out
}

// requireTextAgrees runs check --test and check --test --json and requires
// the same exit code and the same diagnostics by kind, severity, file, line
// and pair. When unreachable is true, the text output must have exactly one
// line starting "error [unreachable_annotation]", and it must name
// a.test.ts:11 and demo/AC-02. Otherwise the text output must have no
// diagnostic line.
func requireTextAgrees(t *testing.T, dir string, unreachable bool) {
	t.Helper()
	stdout, stderr, textCode := runCLISplit(t, dir, "check", "--test")
	jsonCode, report := runCheckJSON(t, dir)
	if textCode != jsonCode {
		t.Errorf("want the same exit code in text and JSON, got %d and %d", textCode, jsonCode)
	}
	lines := textDiagnosticLines(stdout + "\n" + stderr)
	var jsonKeys []diagKey
	for _, d := range report.Diagnostics {
		jsonKeys = append(jsonKeys, keyOf(dir, d.Kind, d.Severity, d.Message))
	}
	if got, want := sortedDiagKeys(textKeys(dir, lines)), sortedDiagKeys(jsonKeys); !slices.Equal(got, want) {
		t.Errorf("want text diagnostics %+v to match JSON diagnostics %+v", got, want)
	}

	if !unreachable {
		if textCode != 0 {
			t.Errorf("want text exit 0, got %d", textCode)
		}
		if len(lines) != 0 {
			t.Errorf("want no diagnostic line, got %q\nstdout:\n%s", lines, stdout)
		}
		return
	}
	if textCode != 1 {
		t.Errorf("want text exit 1, got %d", textCode)
	}
	var errLines []string
	for _, l := range strings.Split(stdout+"\n"+stderr, "\n") {
		if strings.HasPrefix(l, "error [unreachable_annotation]") {
			errLines = append(errLines, l)
		}
	}
	if len(errLines) != 1 {
		t.Errorf("want exactly one line starting error [unreachable_annotation], got %q\nstdout:\n%s\nstderr:\n%s", errLines, stdout, stderr)
		return
	}
	if !reportsLocation(dir, errLines[0], "a.test.ts", 11) || !namesPair(errLines[0], "demo/AC-02") {
		t.Errorf("want the line to name a.test.ts:11 and demo/AC-02, got %q", errLines[0])
	}
}

// @ac AC-86
func TestCheckTSRegexBetweenTests(t *testing.T) {
	for _, tc := range []struct {
		name, line string
		text       bool // also compare check --test with check --test --json
	}{
		// The baseline: line 9 blank.
		{"line 9 blank", "", false},

		// The failing variants.
		{"escaped open brace in a regex", "const re = /\\{/;", false},
		{"open brace after a character in a regex", "const re = /a{/;", false},
		{"open brace in a character class", "const re = /[{]/;", true},
		{"escaped slash before an open brace in a regex", "const re = /a\\/b{/;", false},
		{"braces and quotes in a regex", "const re = /status=\\{isDown\\s*\\?\\s*['\"]down['\"]\\}/;", false},
		{"escaped parenthesis and brace in a regex", "const re = /invalidateQueries\\(\\{\\s*queryKey:\\s*NOTIFICATIONS_KEY/;", false},
		{"backtick in a regex", "const re = /`/;", false},
		{"backtick in a one-line block comment", "const m = /* a ` */ 3;", false},

		// The control variants.
		{"hex escapes for parenthesis and brace in a regex", "const re = /invalidateQueries\\x28\\x7b\\s*queryKey:\\s*NOTIFICATIONS_KEY/;", false},
		{"escaped parenthesis in a regex", "const re = /invalidateQueries\\(/;", false},
		{"open parenthesis in a character class", "const re = /onClick=[(]/;", false},
		{"close brace in a character class", "const re = /[}]/;", false},
		{"hex escape for a brace in a regex", "const re = /\\x7b/;", false},
		{"braces and parentheses in a quoted string", "const s = '{(dirty || scanDirty) && (';", false},
		{"two division slashes", "const x = 6 / 2 / 3;", false},
	} {
		for _, control := range []bool{false, true} {
			name := "spec-check/AC-86/" + tc.name
			title := reachTitle
			if control {
				name += "/negative control"
				title = reachNoPairTitle
			}
			build := func(t *testing.T) string {
				dir := reachWorkspace(t)
				writeRawFile(t, dir, "a.test.ts", reachFixture(reachBody, tc.line, title))
				return dir
			}

			t.Run(name+"/check --test --json", func(t *testing.T) {
				dir := build(t)
				if control {
					requireOnlyUnreachable(t, dir)
				} else {
					requireNoDiagnostic(t, dir)
				}
			})
			if tc.text {
				t.Run(name+"/check --test", func(t *testing.T) {
					requireTextAgrees(t, build(t), control)
				})
			}
			t.Run(name+"/coverage --json --strictness annotation", func(t *testing.T) {
				requireReachCoverage(t, build(t))
			})
		}
	}
}

// @ac AC-87
func TestCheckTSRegexInTestBody(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"open brace in a character class in an assertion", "expect('a{').toMatch(/[{]/);"},
		{"open brace in a character class after return", "return /[{]/.test('a{');"},
	} {
		for _, control := range []bool{false, true} {
			name := "spec-check/AC-87/" + tc.name
			title := reachTitle
			if control {
				name += "/negative control"
				title = reachNoPairTitle
			}
			build := func(t *testing.T) string {
				dir := reachWorkspace(t)
				writeRawFile(t, dir, "a.test.ts", reachFixture(tc.body, "", title))
				return dir
			}

			t.Run(name+"/check --test --json", func(t *testing.T) {
				dir := build(t)
				if control {
					requireOneUnreachable(t, dir)
				} else {
					requireNoDiagnostic(t, dir)
				}
			})
			t.Run(name+"/coverage --json --strictness annotation", func(t *testing.T) {
				requireReachCoverage(t, build(t))
			})
		}
	}
}
