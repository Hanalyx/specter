package checker

import (
	"github.com/Hanalyx/specter/internal/annotation"
	"github.com/Hanalyx/specter/internal/runnerannotation"
	"strconv"
	"strings"
	"unicode/utf8"
)

type runnerRecord struct {
	name, body  string
	goName      bool
	uncertain   bool
	unsupported bool
	start, end  int
	children    []*runnerRecord
}

func (r *runnerRecord) verdict(spec, ac string) reachVerdict {
	if r.unsupported {
		return ambiguous
	}
	var name annotation.Result
	var selected []annotation.Pair
	if r.goName {
		name = annotation.GoName(r.name)
		selected = runnerannotation.SelectGo(r.name, r.body)
	} else {
		name = annotation.Name(r.name)
		selected = runnerannotation.Select(r.name, "", r.body)
	}
	if len(name.Pairs) == 0 && r.uncertain {
		return ambiguous
	}
	for _, p := range selected {
		if p == (annotation.Pair{spec, ac}) {
			return reachable
		}
	}
	return unreachable
}
func materialLiteral(s string, goName bool) bool {
	if len(annotation.Body(s).Records) > 0 {
		return true
	}
	if goName {
		return len(annotation.GoName(s).Pairs) > 0
	}
	return len(annotation.Name(s).Pairs) > 0
}
func appendSource(outSpecs *[]specComment, outACs *[]acComment, line int, text string) {
	for _, r := range annotation.Source(text).Records {
		if r.Tag == "spec" {
			id := ""
			if len(r.Raw) > 0 && r.Valid[0] {
				id = r.Raw[0]
			}
			*outSpecs = append(*outSpecs, specComment{line, id})
		} else {
			for i, id := range r.Raw {
				if r.Valid[i] {
					*outACs = append(*outACs, acComment{line, id})
				}
			}
		}
	}
}

// decodeQuoted handles only the bounded ordinary literal escapes in C-23.
func decodeQuoted(s string, python bool) (string, bool) {
	raw := false
	if python && len(s) > 0 && (s[0] == 'r' || s[0] == 'R') {
		raw = true
		s = s[1:]
	}
	if len(s) < 2 || (s[0] != '\'' && s[0] != '"') || s[len(s)-1] != s[0] {
		return "", false
	}
	s = s[1 : len(s)-1]
	if raw {
		return s, true
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		if i >= len(s) {
			return "", false
		}
		c := s[i]
		switch c {
		case '\\', '\'', '"':
			b.WriteByte(c)
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'x', 'u', 'U':
			n := 2
			if c == 'u' {
				n = 4
			}
			if c == 'U' {
				if !python {
					return "", false
				}
				n = 8
			}
			if i+n >= len(s) {
				return "", false
			}
			v, e := strconv.ParseUint(s[i+1:i+n+1], 16, 32)
			if e != nil || v > utf8.MaxRune {
				return "", false
			}
			b.WriteRune(rune(v))
			i += n
		default:
			return "", false
		}
	}
	return b.String(), true
}

// literalCallArgument accepts exactly one ordinary literal followed by a close
// parenthesis. Other expressions remain uncertain rather than being evaluated.
func literalCallArgument(s string, python bool) (string, bool) {
	s = strings.TrimSpace(s)
	prefix := 0
	if python && len(s) > 0 && (s[0] == 'r' || s[0] == 'R') {
		prefix = 1
	}
	if len(s) <= prefix || (s[prefix] != '\'' && s[prefix] != '"') {
		return "", false
	}
	quote := s[prefix]
	for i := prefix + 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == quote {
			tail := strings.TrimSpace(s[i+1:])
			if !strings.HasPrefix(tail, ")") {
				return "", false
			}
			return decodeQuoted(s[:i+1], python)
		}
	}
	return "", false
}
