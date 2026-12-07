// Package textscan holds the small line scanner that the coverage and check
// scans share. It tracks whether a multi-line string or block comment is
// open at the end of each line, so a comment-like line inside a string is
// read as payload, not as an annotation, and so a scope counter can tell
// code from data.
package textscan

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Lang selects the lexical rules Scan applies to a file.
type Lang int

const (
	// Neutral is the language-neutral rule set for files that are neither
	// Go nor TypeScript or JavaScript. `//` and `#` end the code on a line,
	// and a backslash in a backtick string escapes the next character.
	Neutral Lang = iota
	// Go reads raw strings with no escapes and tracks block comments.
	Go
	// Script reads TypeScript and JavaScript. It tracks block comments and
	// reads a regex literal as data (spec-coverage C-11).
	Script
)

// LangOf returns the rule set for the file at path, by its extension.
func LangOf(path string) Lang {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return Go
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return Script
	}
	return Neutral
}

// maxNesting is the deepest parenthesis or brace nesting whose kind Script
// records.
const maxNesting = 64

// tokenKind classifies the last token Script read, for a `{` that follows
// it.
type tokenKind uint8

const (
	// tokenStatement is the start of the file, or a token after which a
	// statement starts: `;`, `{`, a block's `}`, `=>`, the `)` of a
	// condition, or else, do, try or finally. A `{` here opens a block.
	tokenStatement tokenKind = iota
	// tokenOperand is a name, a literal, `)`, `]` or an object literal's
	// `}`. A `{` here opens a block, such as a class or function body.
	tokenOperand
	// tokenExpression is an operator, an opening bracket, `,`, `:` or a
	// keyword such as return. A `{` here opens an object literal.
	tokenExpression
)

// State is the scan state at a line boundary. Backtick is a TypeScript or
// JavaScript template literal, or a Go raw string. TripleDouble and
// TripleSingle are Python triple-quoted strings. Block is a block comment,
// tracked for Go and Script.
//
// Operand and the unexported fields are Script context. They carry across
// lines and comments, because a token's meaning can depend on the token
// before it on an earlier line.
type State struct {
	Backtick     bool
	TripleDouble bool
	TripleSingle bool
	Block        bool

	// Operand reports that the last token read ends an operand, such as a
	// name, a literal or a closing bracket, so a slash after it is
	// division. Otherwise a slash starts a regex literal.
	Operand bool

	// condition reports that the last token was if, while, for or with,
	// so the next `(` opens a condition. dot reports that the last token
	// was a member dot, so the next name is a property.
	condition bool
	dot       bool
	// loop reports that the last token was for, or await after for, so
	// the next `(` opens a for head. async reports that the last token
	// was async where an expression starts, so a function keyword after
	// it starts a function expression.
	loop  bool
	async bool
	// last classifies the last token, for a `{` that follows it.
	last tokenKind
	// body is set by a function or class keyword where an expression
	// starts. It is one more than the parenthesis depth at that keyword,
	// and the next `{` at that depth opens the expression's body, whose
	// `}` ends an operand.
	body int

	// conditions has bit d set when the open parenthesis at depth parens-1
	// = d holds a condition, and heads has it set when that parenthesis is
	// a for head. objects has bit d set when the open brace at depth d
	// ends an operand when it closes: an object literal, a destructuring
	// pattern, or the body of a function or class expression. opened
	// holds the brace depth when the parenthesis at each depth opened, so
	// a brace opened since, such as a function body in a for head, takes
	// the code inside it out of that head.
	conditions uint64
	heads      uint64
	parens     int
	objects    uint64
	braces     int
	opened     [maxNesting]int32
}

// Member reports that the last token was a member dot, so a name that
// follows, even on a later line or after a comment, is a property.
func (s State) Member() bool {
	return s.dot
}

// InString reports whether a multi-line string is open.
func (s State) InString() bool {
	return s.Backtick || s.TripleDouble || s.TripleSingle
}

// Advance is Scan with the Neutral rules, in the form the Python and
// unknown-language scanners use.
func Advance(line string, inBacktick, inTripleDouble, inTripleSingle bool) (bool, bool, bool) {
	s := Scan(line, Neutral, State{Backtick: inBacktick, TripleDouble: inTripleDouble, TripleSingle: inTripleSingle})
	return s.Backtick, s.TripleDouble, s.TripleSingle
}

// Scan walks one line and returns the state at the end of the line.
// Single-line strings ('...', "...") and line comments are handled
// locally: they cannot cross a line boundary, so their state is not
// returned.
//
// With the Go rules, a raw string has no escapes, so it ends at the next
// backtick and a backslash inside it is ordinary text, and a block comment
// is tracked, so a backtick inside it opens nothing. With the Neutral and
// Script rules, a backslash inside a backtick string escapes the next
// character, as in a template literal. The Script rules are described at
// Mask.
//
// This is a deliberately small scanner. Its aim is to keep a `//` inside a
// string from reading as a comment, not full lexical analysis. It does not
// handle these cases, and annotation extraction does not need them:
//   - Block comments under the Neutral rules: the callers treat lines that
//     start with `*` as comment-like, and block comments do not bleed
//     annotations into strings.
//   - Template literal interpolations ${...}: strings inside an
//     interpolation are read as part of the template.
//   - Escapes inside a template literal: \` is respected, and other escapes
//     are skipped without interpretation.
func Scan(line string, lang Lang, s State) State {
	if lang == Script {
		return scanScript(line, s, nil, nil)
	}
	goSource := lang == Go
	inSingle := false
	inDouble := false
	n := len(line)
	for i := 0; i < n; {
		// Multi-line string closers take priority; nothing else inside matters.
		if s.Backtick {
			if !goSource && line[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			if line[i] == '`' {
				s.Backtick = false
			}
			i++
			continue
		}
		if s.TripleDouble {
			if i+2 < n && line[i] == '"' && line[i+1] == '"' && line[i+2] == '"' {
				s.TripleDouble = false
				i += 3
				continue
			}
			i++
			continue
		}
		if s.TripleSingle {
			if i+2 < n && line[i] == '\'' && line[i+1] == '\'' && line[i+2] == '\'' {
				s.TripleSingle = false
				i += 3
				continue
			}
			i++
			continue
		}
		if s.Block {
			if line[i] == '*' && i+1 < n && line[i+1] == '/' {
				s.Block = false
				i += 2
				continue
			}
			i++
			continue
		}
		// Single-line string closers.
		if inSingle {
			if line[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			if line[i] == '\'' {
				inSingle = false
			}
			i++
			continue
		}
		if inDouble {
			if line[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			if line[i] == '"' {
				inDouble = false
			}
			i++
			continue
		}
		// Not in any string: check for comment and string openers.
		// A `//` line comment consumes the rest of the line, and a `#` line
		// comment does the same in Python and shell. JSDoc `*` prefixes only
		// appear on comment lines, which the caller handles.
		if i+1 < n && line[i] == '/' && line[i+1] == '/' {
			return s
		}
		if goSource && i+1 < n && line[i] == '/' && line[i+1] == '*' {
			s.Block = true
			i += 2
			continue
		}
		if line[i] == '#' {
			return s
		}
		// Triple-quote openers before single-quote openers.
		if i+2 < n && line[i] == '"' && line[i+1] == '"' && line[i+2] == '"' {
			s.TripleDouble = true
			i += 3
			continue
		}
		if i+2 < n && line[i] == '\'' && line[i+1] == '\'' && line[i+2] == '\'' {
			s.TripleSingle = true
			i += 3
			continue
		}
		switch line[i] {
		case '`':
			s.Backtick = true
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		}
		i++
	}
	return s
}

// Mask reads one line of TypeScript or JavaScript from state s. It returns
// code, the line with every byte of data replaced by a space; text, the
// line with only its comments replaced by spaces; and the state at the end
// of the line. Data is a string, template literal, regex literal or
// comment, with its delimiters, so the bytes left in code are code and
// keep their positions. text keeps literals, so a test title can be read
// at a position found in code.
//
// A slash starts a regex literal where the ECMAScript grammar reads one
// and is division where it reads division (spec-coverage C-11). The
// scanner decides from the token before the slash, which may sit on an
// earlier line or before a comment. After an operand, such as a name, a
// number, a string, `)`, `]` or the `}` of an object literal, it is
// division. After an operator, an opening bracket, a keyword such as
// return, the `}` of a block, or the `)` of an if, while, for or with
// condition, it starts a regex literal. A name after a dot is a property,
// so obj.return is an operand, and of is the for...of keyword only after
// an operand. A `{` opens an object literal after an operator, an opening
// bracket, `,`, `:` or a keyword such as return, and a block anywhere
// else. The body of a function or class expression closes as an operand. `//` and `/*` start comments, which take priority
// over a regex. A regex literal ends at its closing slash; a slash escaped
// by a backslash or inside a character class does not end it. A slash
// with no closing slash on its line is read as an operator.
//
// A Python triple quote opens a string here as under the Neutral rules,
// so the two rule sets agree outside regex literals and block comments.
func Mask(line string, s State) (code, text string, next State) {
	codeBytes, textBytes := []byte(line), []byte(line)
	next = scanScript(line, s, codeBytes, textBytes)
	return string(codeBytes), string(textBytes), next
}

// expressionKeywords are the keywords after which an expression starts, so
// a slash after one starts a regex literal and a `{` opens an object.
var expressionKeywords = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true,
	"new": true, "delete": true, "void": true, "throw": true, "case": true,
	"yield": true, "await": true,
}

// statementKeywords are the keywords after which a statement starts, so a
// slash after one starts a regex literal and a `{` opens a block.
var statementKeywords = map[string]bool{"else": true, "do": true, "try": true, "finally": true}

// declarationKeywords start a binding, so a `{` after one opens a
// destructuring pattern and a name after one is a binding name.
var declarationKeywords = map[string]bool{"var": true, "let": true, "const": true}

// conditionKeywords are the statements whose parenthesized condition can be
// followed by a statement that starts with a regex literal.
var conditionKeywords = map[string]bool{"if": true, "while": true, "for": true, "with": true}

// IsSpace reports that r is JavaScript white space or a line terminator:
// tab, vertical tab, form feed, space, no-break space, U+FEFF, any other
// space separator, line feed, carriage return, U+2028 or U+2029. Such a
// character ends a name.
func IsSpace(r rune) bool {
	return r >= '\t' && r <= '\r' || r == 0xfeff || r == 0x2028 || r == 0x2029 || unicode.Is(unicode.Zs, r)
}

// spaceWidth returns the byte width of the white space character at
// line[i], or 0 when there is none.
func spaceWidth(line string, i int) int {
	if c := line[i]; c < utf8.RuneSelf {
		if IsSpace(rune(c)) {
			return 1
		}
		return 0
	}
	r, w := utf8.DecodeRuneInString(line[i:])
	if IsSpace(r) {
		return w
	}
	return 0
}

func isNameByte(c byte) bool {
	return c == '_' || c == '$' || c == '#' || c >= '0' && c <= '9' ||
		c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= 0x80
}

// regexEnd returns the index just past the closing slash of the regex
// literal whose opening slash is at start, or -1 if the line has none.
func regexEnd(line string, start int) int {
	inClass := false
	for j := start + 1; j < len(line); j++ {
		switch line[j] {
		case '\\':
			j++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				return j + 1
			}
		}
	}
	return -1
}

// push records bit at depth *depth of *bits and counts the level.
func push(bits *uint64, depth *int, bit bool) {
	mark(bits, *depth, bit)
	*depth++
}

// mark records bit at depth of bits without counting a level. A second
// bit stack can share push's depth this way.
func mark(bits *uint64, depth int, bit bool) {
	if depth < maxNesting {
		if bit {
			*bits |= 1 << depth
		} else {
			*bits &^= 1 << depth
		}
	}
}

// pop removes the innermost level and returns its bit. A close with no
// open level returns false.
func pop(bits uint64, depth *int) bool {
	if *depth == 0 {
		return false
	}
	*depth--
	return *depth < maxNesting && bits&(1<<*depth) != 0
}

// inHead reports that the innermost open parenthesis is a for head and
// that no brace opened inside it is still open.
func (s *State) inHead() bool {
	d := s.parens - 1
	if d < 0 || d >= maxNesting || s.heads&(1<<d) == 0 {
		return false
	}
	return int(s.opened[d]) == s.braces
}

// operand records that the token just read ends an operand.
func (s *State) operand() {
	s.Operand = true
	s.last = tokenOperand
}

// expression records that the token just read starts or continues an
// expression.
func (s *State) expression() {
	s.Operand = false
	s.last = tokenExpression
}

// statement records that the token just read ends where a statement
// starts.
func (s *State) statement() {
	s.Operand = false
	s.last = tokenStatement
}

// scanScript applies the Script rules to line from state s. When code is
// not nil, it blanks the data bytes in code; when text is not nil, it
// blanks the comment bytes in text.
func scanScript(line string, s State, code, text []byte) State {
	n := len(line)
	blankIn := func(b []byte, from, to int) {
		for j := from; j < to && j < len(b); j++ {
			b[j] = ' '
		}
	}
	// blank hides a literal; blankComment hides a comment.
	blank := func(from, to int) { blankIn(code, from, to) }
	blankComment := func(from, to int) {
		blankIn(code, from, to)
		blankIn(text, from, to)
	}
	for i := 0; i < n; {
		switch {
		case s.Backtick:
			j := i
			for j < n {
				if line[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				j++
				if line[j-1] == '`' {
					s.Backtick = false
					s.operand()
					break
				}
			}
			blank(i, j)
			i = j
			continue
		case s.TripleDouble, s.TripleSingle:
			closer := `"""`
			if s.TripleSingle {
				closer = `'''`
			}
			k := strings.Index(line[i:], closer)
			if k < 0 {
				blank(i, n)
				return s
			}
			blank(i, i+k+3)
			i += k + 3
			s.TripleDouble, s.TripleSingle = false, false
			s.operand()
			continue
		case s.Block:
			k := strings.Index(line[i:], "*/")
			if k < 0 {
				blankComment(i, n)
				return s
			}
			blankComment(i, i+k+2)
			i += k + 2
			s.Block = false
			continue
		}

		c := line[i]
		if w := spaceWidth(line, i); w > 0 {
			i += w
			continue
		}
		// A comment is not a token, so the context before it stands.
		if c == '/' && i+1 < n && line[i+1] == '/' {
			blankComment(i, n)
			return s
		}
		if c == '/' && i+1 < n && line[i+1] == '*' {
			blankComment(i, i+2)
			i += 2
			s.Block = true
			continue
		}
		wasCondition, wasDot, wasLoop, wasAsync := s.condition, s.dot, s.loop, s.async
		s.condition, s.dot, s.loop, s.async = false, false, false, false
		switch {
		case c == '/':
			end := -1
			if !s.Operand {
				end = regexEnd(line, i)
			}
			if end < 0 {
				// Division, or a slash with no closing slash on its line.
				s.expression()
				i++
				continue
			}
			for end < n && isNameByte(line[end]) && spaceWidth(line, end) == 0 {
				end++ // flags
			}
			blank(i, end)
			i = end
			s.operand()
		case strings.HasPrefix(line[i:], `"""`) || strings.HasPrefix(line[i:], `'''`):
			if c == '"' {
				s.TripleDouble = true
			} else {
				s.TripleSingle = true
			}
			blank(i, i+3)
			i += 3
		case c == '`':
			blank(i, i+1)
			i++
			s.Backtick = true
		case c == '"' || c == '\'':
			j := i + 1
			for j < n {
				if line[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				j++
				if line[j-1] == c {
					break
				}
			}
			blank(i, j)
			i = j
			s.operand()
		case isNameByte(c):
			j := i
			for j < n && isNameByte(line[j]) && spaceWidth(line, j) == 0 {
				j++
			}
			word := line[i:j]
			i = j
			wasOperand, wasExpression := s.Operand, s.last == tokenExpression
			switch {
			case wasDot:
				s.operand()
			case statementKeywords[word]:
				s.statement()
			case word == "await" && wasLoop:
				// for await (...): the head follows.
				s.expression()
				s.condition, s.loop = true, true
			case expressionKeywords[word], declarationKeywords[word]:
				s.expression()
			case word == "of" && wasOperand && s.inHead():
				// for (const x of ...): of after a binding in a for head is
				// the keyword. Elsewhere of is an ordinary name.
				s.expression()
			default:
				s.operand()
				s.condition = conditionKeywords[word]
				s.loop = word == "for"
				switch {
				case (word == "function" || word == "class") && (wasExpression || wasAsync):
					s.body = s.parens + 1
				case word == "async" && wasExpression:
					s.async = true
				}
			}
		case c == '(':
			mark(&s.heads, s.parens, wasLoop)
			if s.parens < maxNesting {
				s.opened[s.parens] = int32(s.braces)
			}
			push(&s.conditions, &s.parens, wasCondition)
			s.expression()
			i++
		case c == ')':
			if pop(s.conditions, &s.parens) {
				s.statement()
			} else {
				s.operand()
			}
			i++
		case c == '{':
			body := s.body == s.parens+1
			if body {
				s.body = 0
			}
			push(&s.objects, &s.braces, body || s.last == tokenExpression)
			s.statement()
			i++
		case c == '}':
			if pop(s.objects, &s.braces) {
				s.operand()
			} else {
				s.statement()
			}
			i++
		case c == ']':
			s.operand()
			i++
		case c == ';':
			s.statement()
			i++
		case strings.HasPrefix(line[i:], "=>"):
			s.statement()
			i += 2
		case strings.HasPrefix(line[i:], "++") || strings.HasPrefix(line[i:], "--"):
			// A postfix ++ or -- ends an operand and a prefix one starts
			// one, so the context before it stands.
			i += 2
		case c == '.' && strings.HasPrefix(line[i:], "..."):
			s.expression()
			i += 3
		case c == '.':
			s.dot = true
			s.expression()
			i++
		default:
			s.expression()
			i++
		}
	}
	return s
}

// AfterComment returns the state after a line whose text is comment
// content, such as a recognized annotation line. Its text opens nothing,
// because the annotation grammar ignores prose after the ids. If a block
// comment is open, the comment ends at the first */ and the rest of the
// line is scanned with lang's rules.
func AfterComment(line string, lang Lang, s State) State {
	if !s.Block {
		return s
	}
	i := strings.Index(line, "*/")
	if i < 0 {
		return s
	}
	s.Block = false
	return Scan(line[i+2:], lang, s)
}
