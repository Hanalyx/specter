// Package annotation defines the pure shared annotation grammar API.
package annotation

import "strings"

// Record is a recognized marker and its ordered verbatim candidate tokens.
// Raw and Valid are parallel arrays, including invalid and duplicate candidates.
type Record struct {
	Tag   string   `json:"tag"`
	Line  int      `json:"line"`
	Raw   []string `json:"raw,omitempty"`
	Valid []bool   `json:"valid,omitempty"`
}

// Pair holds a complete valid spec ID and AC ID, in that order.
type Pair [2]string

// Result preserves records and valid candidates without selecting evidence.
// Pairs is populated only by name extraction. Complete applies only to bodies.
type Result struct {
	Records    []Record `json:"records,omitempty"`
	ValidSpecs []string `json:"valid_specs,omitempty"`
	ValidACs   []string `json:"valid_acs,omitempty"`
	Pairs      []Pair   `json:"pairs,omitempty"`
	Complete   bool     `json:"complete,omitempty"`
}

// ValidSpecID validates the entire supplied schema spec ID.
func ValidSpecID(id string) bool {
	if len(id) == 0 || id[0] < 'a' || id[0] > 'z' {
		return false
	}
	for i := 1; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// ValidACID validates the entire supplied schema criterion ID.
func ValidACID(id string) bool {
	if len(id) < 5 || !strings.HasPrefix(id, "AC-") {
		return false
	}
	for i := 3; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	return true
}

// Source recognizes only line-start markers after ASCII horizontal indentation.
func Source(text string) Result { return markers(text, false) }

// Body recognizes all markers per line and reports marker completeness.
func Body(text string) Result { return markers(text, true) }

// Name extracts ordered valid pairs from runner-name text.
func Name(text string) Result {
	var result Result
	// At each pair separator, inspect the complete adjacent components. Never
	// search within a malformed component for a valid suffix or prefix.
	start := 0
	for i := 0; i < len(text); i++ {
		if !nameDelimiter(text[i]) {
			continue
		}
		if text[i] == '/' || text[i] == ':' {
			end := i + 1
			for end < len(text) && !nameDelimiter(text[end]) {
				end++
			}
			spec, ac := text[start:i], text[i+1:end]
			if ValidSpecID(spec) && ValidACID(ac) {
				result.Pairs = append(result.Pairs, Pair{spec, ac})
			}
		}
		start = i + 1
	}
	return result
}

// GoName extracts pairs after removing canonical duplicate suffix chains at
// slash segment ends. This projection never changes a runner's raw identity.
func GoName(text string) Result {
	return Name(GoBaseName(text))
}

// GoBaseName returns the full test name with canonical segment suffixes removed.
// Ingest can use it to look up a sibling without discarding the rest of the path.
func GoBaseName(text string) string {
	segments := strings.Split(text, "/")
	for i, segment := range segments {
		for {
			start := strings.LastIndexByte(segment, '#')
			if start < 0 || !goDuplicateSuffix(segment[start+1:]) {
				break
			}
			segment = segment[:start]
		}
		segments[i] = segment
	}
	return strings.Join(segments, "/")
}

func goDuplicateSuffix(digits string) bool {
	if len(digits) < 2 || digits[0] < '0' || digits[0] > '9' {
		return false
	}
	if digits[0] == '0' && (len(digits) != 2 || digits[1] == '0') {
		return false
	}
	for i := 1; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	return true
}

func horizontal(c byte) bool { return c == ' ' || c == '\t' }

func nameDelimiter(c byte) bool {
	switch c {
	case ' ', '\t', '\r', '\n', '\f', '\v', '/', ':', '[', ']', '(', ')', '{', '}', ',', ';', '.':
		return true
	}
	return false
}

// markerAt returns the tag and payload offset only for a complete marker
// prefix, including the mandatory horizontal whitespace after its exact tag.
func markerAt(line string, start int) (string, int) {
	i := start
	switch {
	case strings.HasPrefix(line[i:], "//"):
		i += 2
	case line[i] == '#' || line[i] == '*':
		i++
	default:
		return "", 0
	}
	for i < len(line) && horizontal(line[i]) {
		i++
	}
	for _, tag := range []string{"spec", "ac"} {
		prefix := "@" + tag
		if strings.HasPrefix(line[i:], prefix) {
			end := i + len(prefix)
			if end < len(line) && horizontal(line[end]) {
				return tag, end + 1
			}
		}
	}
	return "", 0
}

func markers(text string, body bool) Result {
	var result Result
	for number := 1; ; number++ {
		line, rest, newline := strings.Cut(text, "\n")
		if newline {
			line = strings.TrimSuffix(line, "\r")
		}
		if body {
			var tag string
			payload := 0
			for i := 0; i < len(line); i++ {
				nextTag, nextPayload := markerAt(line, i)
				if nextTag == "" {
					continue
				}
				if tag != "" {
					result.addRecord(tag, number, line[payload:i])
				}
				tag, payload = nextTag, nextPayload
				i = nextPayload - 1
			}
			if tag != "" {
				result.addRecord(tag, number, line[payload:])
			}
		} else {
			i := 0
			for i < len(line) && horizontal(line[i]) {
				i++
			}
			if i < len(line) {
				if tag, payload := markerAt(line, i); tag != "" {
					result.addRecord(tag, number, line[payload:])
				}
			}
		}
		if !newline {
			break
		}
		text = rest
	}
	result.Complete = body && len(result.ValidSpecs) > 0 && len(result.ValidACs) > 0
	return result
}

func (r *Result) addRecord(tag string, line int, payload string) {
	record := Record{Tag: tag, Line: line}
	for i := 0; i < len(payload); {
		if candidateDelimiter(payload[i], tag) {
			i++
			continue
		}
		start := i
		for i < len(payload) && !candidateDelimiter(payload[i], tag) {
			i++
		}
		token := payload[start:i]
		valid := ValidACID(token)
		if tag == "spec" {
			valid = ValidSpecID(token)
		}
		record.Raw = append(record.Raw, token)
		record.Valid = append(record.Valid, valid)
		if valid {
			if tag == "spec" {
				r.ValidSpecs = append(r.ValidSpecs, token)
			} else {
				r.ValidACs = append(r.ValidACs, token)
			}
		}
		if tag == "spec" {
			break
		}
	}
	r.Records = append(r.Records, record)
}

func candidateDelimiter(c byte, tag string) bool {
	return horizontal(c) || tag == "ac" && (c == ',' || c == ';')
}
