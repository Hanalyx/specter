// Bounded TS/JS runner-record projection under spec-check C-10/C-23.
package checker

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Hanalyx/specter/internal/textscan"
)

// Match an it()/test()/describe() call on a single line whose first
// arg is a string literal (single or double quote). The capture group
// is the literal's content with quotes stripped.
//
// Examples this matches:
//
//	it("foo-spec/AC-01 valid", ...)
//	test('foo-spec/AC-01 valid', ...)
//	describe("foo-spec/AC-01", ...)
//	it.skip("foo-spec/AC-01", ...)        — via .skip / .only / .each
//	it.only('foo-spec/AC-01', ...)
//
// Does NOT match (routes to _unknown via the test-entry detection):
//
//	it(name, ...)                          — identifier first arg
//	it(`[${spec}/${ac}] desc`, ...)        — template literal
//	it("title with " + suffix, ...)        — concatenation
//	it(                                    — multi-line call header
//	    "title",
//	    ...
//	)
var reTsTestCall = regexp.MustCompile(`\b(?:it|test|describe)(?:\.\w+)?\s*\(\s*(?:"([^"\\]*(?:\\.[^"\\]*)*)"|'([^'\\]*(?:\\.[^'\\]*)*)')\s*,`)

// Match the entire `it.skip(...)` / `it.only(...)` / etc. prefix to
// confirm we're looking at a test entry (not, say, `myit(`).
var reTsTestCallHeader = regexp.MustCompile(`\b(?:it|test|describe)(?:\.\w+)?\s*\(`)

// scanTsFile attributes source ACs using existing entry boundaries, then compares
// each exact active pair against shared selection over the projected record.
// Inherited describe titles precede the test title; unsupported registrations
// are unknown, while known name selection wins over uncertain body emissions.
func scanTsFile(path, content string, strictness string) []CheckDiagnostic {
	src := newTsSource(content)
	entries := collectTsTestEntries(src)
	comments := collectTsAnnotations(src)

	var diags []CheckDiagnostic
	for _, ac := range comments.acs {
		specID := comments.activeSpecAt(ac.line)
		entry := entries.attributeAc(ac.line)
		if entry == nil {
			// @ac after every test entry — no destination.
			diags = append(diags, CheckDiagnostic{
				subject:  Target{SpecID: specID, ACID: ac.id},
				Kind:     "unreachable_annotation_unknown",
				Severity: "warning",
				Message:  formatUnknownMessage(path, ac.line, ac.id),
			})
			continue
		}
		verdict := projectTsEntry(entries, entry, src).verdict(specID, ac.id)
		if specID == "" {
			verdict = ambiguous
		}
		if verdict == reachable {
			continue
		}
		if verdict == ambiguous {
			diags = append(diags, CheckDiagnostic{subject: Target{SpecID: specID, ACID: ac.id}, Kind: "unreachable_annotation_unknown", Severity: "warning", Message: formatUnknownMessage(path, ac.line, ac.id)})
			continue
		}

		sev, suppress := routeSeverity(strictness)
		if suppress {
			continue
		}
		diags = append(diags, CheckDiagnostic{
			subject:  Target{SpecID: specID, ACID: ac.id},
			Kind:     "unreachable_annotation",
			Severity: sev,
			Message:  formatUnreachableMessage(path, ac.line, ac.id, specID),
		})
	}

	return diags
}

// tsSource is a TS/JS file split into lines. code holds each line with its
// strings, template literals, regex literals and comments blanked by the
// shared scanner, so registrations, test bodies, callbacks and control
// scopes are found from code only (C-23). text holds each line with only
// its comments blanked, for reading a registration's literal title at the
// position code found. start holds the scanner state at the start of each
// line.
type tsSource struct {
	lines []string
	code  []string
	text  []string
	start []textscan.State
}

func newTsSource(content string) *tsSource {
	src := &tsSource{lines: strings.Split(content, "\n")}
	src.code = make([]string, len(src.lines))
	src.text = make([]string, len(src.lines))
	src.start = make([]textscan.State, len(src.lines))
	var state textscan.State
	for i, line := range src.lines {
		src.start[i] = state
		src.code[i], src.text[i], state = textscan.Mask(line, state)
	}
	return src
}

// endsOperand reports that line i ends an operand, so a line break after
// it can end the statement.
func (src *tsSource) endsOperand(i int) bool {
	if i+1 < len(src.start) {
		return src.start[i+1].Operand
	}
	_, _, end := textscan.Mask(src.lines[i], src.start[i])
	return end.Operand
}

// continues reports that the next line after line i with code on it
// starts with a token that continues an expression, such as a call's
// open parenthesis or a binary operator, so no semicolon is inserted
// at the line break. A ++ or -- there starts a new statement.
func (src *tsSource) continues(i int) bool {
	for k := i + 1; k < len(src.text); k++ {
		t := strings.TrimLeftFunc(src.text[k], textscan.IsSpace)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "++") || strings.HasPrefix(t, "--") {
			return false
		}
		if strings.ContainsRune("([`.,?:=+-*/%&|^<>", rune(t[0])) || strings.HasPrefix(t, "!=") {
			return true
		}
		return reTsContinuingWord.MatchString(t)
	}
	return false
}

// reTsContinuingWord matches a binary operator word at the start of a line.
var reTsContinuingWord = regexp.MustCompile(`^(?:in|instanceof)\b`)

// reTsTestCallAt is reTsTestCall anchored at a registration's start.
var reTsTestCallAt = regexp.MustCompile(`^(?:it|test|describe)(?:\.\w+)?\s*\(\s*(?:"([^"\\]*(?:\\.[^"\\]*)*)"|'([^'\\]*(?:\\.[^'\\]*)*)')\s*,`)

// tsHeaderAt returns the start and end of the first registration header in
// code, a masked line: it, test or describe, an optional .name, and the
// opening parenthesis. A call on a member, such as /a/.test('a') or
// obj.it(), is not a registration. member reports that the line starts
// after a member dot, so a header with only blanks before it on the line
// is a member call too. A name joined to the bytes before it, such as
// πtest, is a different name.
func tsHeaderAt(code string, member bool) []int {
	for _, m := range reTsTestCallHeader.FindAllStringIndex(code, -1) {
		if tsJoinsBefore(code[:m[0]]) {
			continue
		}
		before := strings.TrimRightFunc(code[:m[0]], textscan.IsSpace)
		if before == "" && member || strings.HasSuffix(before, ".") || strings.HasSuffix(before, "$") || strings.HasSuffix(before, "#") {
			continue
		}
		return m
	}
	return nil
}

// tsNameJoin reports that r, next to a word that \b bounds, continues
// the same JavaScript name: $, # for a private name, \ for a Unicode
// escape, a zero-width joiner or non-joiner, or a letter, digit, mark or
// connector that an identifier may hold. Go's \b knows only ASCII word
// bytes. White space, such as a no-break space, is not part of a name.
func tsNameJoin(r rune) bool {
	return r == '$' || r == '#' || r == '\\' || r == 0x200c || r == 0x200d ||
		unicode.In(r, unicode.L, unicode.Nl, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Start, unicode.Other_ID_Continue)
}

// tsJoinsBefore reports that the last character of s continues a name.
func tsJoinsBefore(s string) bool {
	r, w := utf8.DecodeLastRuneInString(s)
	return w > 0 && tsNameJoin(r)
}

// tsJoinsAfter reports that the first character of s continues a name.
func tsJoinsAfter(s string) bool {
	r, w := utf8.DecodeRuneInString(s)
	return w > 0 && tsNameJoin(r)
}

// tsTestEntry captures one it()/test()/describe() block.
type tsTestEntry struct {
	headerLine int    // 1-indexed line of the it(...) header
	endLine    int    // last line of the entry's body (closing brace)
	title      string // literal title (empty when ambiguous)
	ambiguous  bool   // true when the header's first arg is not a literal
	kind       string // "it", "test", or "describe"
}

// tsTestEntries is a typed slice with helpers.
type tsTestEntries []tsTestEntry

// attributeAc returns the test entry that owns the @ac comment.
//
// Selection rules (in order; closes B2):
//  1. If an it() or test() entry's body strictly contains the @ac
//     line, pick the innermost one. (Inside the actual test body,
//     the @ac is unambiguously for that test.)
//  2. If only describe() entries contain the line, check whether an
//     it/test entry follows the @ac WITHIN the innermost containing
//     describe's body. If so, prefer that following it/test —
//     it's the test the @ac is documenting. (A `// @ac` comment
//     placed above an it() inside a describe block.)
//  3. Otherwise, fall back to the innermost containing describe —
//     the @ac is in describe scope but no specific it() follows
//     before the describe ends.
//  4. If nothing contains the line, pick the next entry whose header
//     starts at or after the @ac line.
//  5. Returns nil if no entry follows.
func (es tsTestEntries) attributeAc(line int) *tsTestEntry {
	// Rule 1: innermost containing it/test.
	var innermostIt *tsTestEntry
	for i := range es {
		if line >= es[i].headerLine && line <= es[i].endLine {
			if es[i].kind == "it" || es[i].kind == "test" {
				if innermostIt == nil || es[i].headerLine > innermostIt.headerLine {
					innermostIt = &es[i]
				}
			}
		}
	}
	if innermostIt != nil {
		return innermostIt
	}

	// Find the innermost containing describe (if any).
	var innermostDescribe *tsTestEntry
	for i := range es {
		if line >= es[i].headerLine && line <= es[i].endLine {
			if es[i].kind == "describe" {
				if innermostDescribe == nil || es[i].headerLine > innermostDescribe.headerLine {
					innermostDescribe = &es[i]
				}
			}
		}
	}

	if innermostDescribe != nil {
		// Rule 2: it/test inside the describe, AFTER the @ac line.
		for i := range es {
			if (es[i].kind == "it" || es[i].kind == "test") &&
				es[i].headerLine > line &&
				es[i].headerLine <= innermostDescribe.endLine {
				return &es[i]
			}
		}
		// Rule 3: fall back to the describe itself.
		return innermostDescribe
	}

	// Rule 4: next entry starting at/after line.
	for i := range es {
		if es[i].headerLine >= line {
			return &es[i]
		}
	}
	return nil
}

// collectTsTestEntries scans the lines and returns one entry per
// recognized it/test/describe call. The registration is found in code, so
// a header-shaped string, regex or comment is not one, and a registration
// after the end of a multi-line comment or string on its line is found.
// Its kind and literal title are read at that position. Body spans are
// computed by brace counting over code from the header line.
func collectTsTestEntries(src *tsSource) tsTestEntries {
	var out tsTestEntries
	for i := range src.lines {
		m := tsHeaderAt(src.code[i], src.start[i].Member())
		if m == nil {
			continue
		}
		header := src.code[i][m[0]:m[1]]
		entry := tsTestEntry{headerLine: i + 1, kind: tsEntryKind(header)}
		// A title that is not one string literal, such as a variable, a
		// template literal or a title on a later line, makes the entry
		// ambiguous, and so does a modifier such as .skip or .each.
		entry.ambiguous = true
		rest := src.text[i][m[0]:]
		if t := reTsTestCallAt.FindStringSubmatchIndex(rest); t != nil {
			start, end := t[2], t[3]
			if start < 0 {
				start, end = t[4], t[5]
			}
			if value, ok := decodeQuoted(rest[start-1:end+1], false); ok {
				entry.title = value
				entry.ambiguous = false
			}
		}
		if strings.Contains(header, ".") {
			entry.ambiguous = true
		}
		entry.endLine = findTsEntryEnd(src, i)
		out = append(out, entry)
	}
	return out
}

// tsEntryKind returns "it", "test" or "describe" for a registration
// header that tsHeaderAt found.
func tsEntryKind(header string) string {
	for _, kind := range []string{"describe", "test"} {
		if strings.HasPrefix(header, kind) {
			return kind
		}
	}
	return "it"
}

// findTsEntryEnd returns the 1-indexed line where the test entry
// starting at headerIndex (0-indexed) ends, via brace counting over code.
// A brace inside a string, template literal, regex literal or comment is
// data and does not count. If braces never balance, returns the file's
// last line.
func findTsEntryEnd(src *tsSource, headerIndex int) int {
	depth := 0
	started := false
	for i := headerIndex; i < len(src.code); i++ {
		opens := strings.Count(src.code[i], "{")
		closes := strings.Count(src.code[i], "}")
		if opens > 0 || closes > 0 {
			started = true
		}
		depth += opens - closes
		if started && depth <= 0 {
			return i + 1
		}
	}
	return len(src.lines)
}

// tsAnnotations is the same shape as astAnnotations from
// unreachable_go.go but populated from TS/JS source comments.
type tsAnnotations struct {
	specs []specComment
	acs   []acComment
}

func (a *tsAnnotations) activeSpecAt(line int) string {
	var current string
	for _, s := range a.specs {
		if s.line > line {
			break
		}
		current = s.id
	}
	return current
}

// collectTsAnnotations scans lines for `// @spec <id>` and
// `// @ac AC-NN` markers (and the /* ... */ block-comment equivalents),
// returning their line positions. Skips lines that start inside a
// multi-line string literal.
func collectTsAnnotations(src *tsSource) tsAnnotations {
	var out tsAnnotations
	for i, line := range src.lines {
		if src.start[i].InString() {
			continue
		}
		appendSource(&out.specs, &out.acs, i+1, line)
	}
	return out
}
