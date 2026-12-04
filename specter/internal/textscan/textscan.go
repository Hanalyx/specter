// Package textscan holds the small line scanner that the coverage and check
// annotation scans share. It tracks whether a multi-line string is open at
// the end of each line, so a comment-like line inside a string is read as
// payload, not as an annotation.
package textscan

import (
	"path/filepath"
	"strings"
)

// State is the scan state at a line boundary. Backtick is a TypeScript or
// JavaScript template literal, or a Go raw string. TripleDouble and
// TripleSingle are Python triple-quoted strings. Block is a Go block
// comment, tracked only for Go source.
type State struct {
	Backtick     bool
	TripleDouble bool
	TripleSingle bool
	Block        bool
}

// InString reports whether a multi-line string is open.
func (s State) InString() bool {
	return s.Backtick || s.TripleDouble || s.TripleSingle
}

// Advance is Scan for a file that is not Go source, in the form the
// reachability scanners use.
func Advance(line string, inBacktick, inTripleDouble, inTripleSingle bool) (bool, bool, bool) {
	s := Scan(line, false, State{Backtick: inBacktick, TripleDouble: inTripleDouble, TripleSingle: inTripleSingle})
	return s.Backtick, s.TripleDouble, s.TripleSingle
}

// Scan walks one line and returns the state at the end of the line.
// Single-line strings ('...', "...") and line comments (//, #) are handled
// locally: they cannot cross a line boundary, so their state is not
// returned.
//
// goSource selects the Go rules. A Go raw string has no escapes, so it
// ends at the next backtick and a backslash inside it is ordinary text. A
// Go block comment is tracked, so a backtick inside it opens nothing.
// Otherwise a backslash inside a backtick string escapes the next
// character, as in a template literal, and block comments are not
// tracked.
//
// This is a deliberately small scanner. Its aim is to keep a `//` inside a
// string from reading as a comment, not full lexical analysis. It does not
// handle these cases, and annotation extraction does not need them:
//   - Block comments outside Go: the callers treat lines that start with
//     `*` as comment-like, and block comments do not bleed annotations into
//     strings.
//   - Template literal interpolations ${...}: strings inside an
//     interpolation are read as independent single-line strings.
//   - Escapes inside a template literal: \` is respected, and other escapes
//     are skipped without interpretation.
func Scan(line string, goSource bool, s State) State {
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

// AfterComment returns the Go state after a line whose text is comment
// content, such as a recognized annotation line. Its text opens nothing,
// because the annotation grammar ignores prose after the ids. If a block
// comment is open, the comment ends at the first */ and the rest of the
// line is scanned as Go.
func AfterComment(line string, s State) State {
	if !s.Block {
		return s
	}
	i := strings.Index(line, "*/")
	if i < 0 {
		return s
	}
	s.Block = false
	return Scan(line[i+2:], true, s)
}

// IsGoSource reports whether path names a Go source file, which the
// annotation scans read with Scan's Go rules.
func IsGoSource(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".go")
}
