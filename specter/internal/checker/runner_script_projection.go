package checker

import (
	"regexp"
	"strings"

	"github.com/Hanalyx/specter/internal/textscan"
)

var tsOutputStart = regexp.MustCompile(`\bconsole\.(?:log|info|debug|warn|error)\s*\(`)
var pyOutputStart = regexp.MustCompile(`(?:\bprint|[\w.()]+\.(?:debug|info|warning|warn|error|critical|log|exception))\s*\(`)
var tsFunction = regexp.MustCompile(`\bfunction\b`)
var tsControl = regexp.MustCompile(`\b(?:if|for|while|switch)\s*\(`)
var pyControl = regexp.MustCompile(`^(?:if|elif|else|for|while|try|except|with)\b`)

func projectTsEntry(entries tsTestEntries, e *tsTestEntry, lines []string) *runnerRecord {
	r := &runnerRecord{uncertain: e.ambiguous, unsupported: e.ambiguous || tsRegistrationConditional(e, lines) || tsRegistrationNested(e, entries, lines)}
	var names []string
	for i := range entries {
		p := &entries[i]
		if p.kind == "describe" && p.headerLine < e.headerLine && p.endLine >= e.endLine {
			names = append(names, p.title)
			if p.ambiguous || tsRegistrationConditional(p, lines) || tsRegistrationNested(p, entries, lines) {
				r.uncertain = true
				r.unsupported = true
			}
		}
	}
	names = append(names, e.title)
	r.name = strings.Join(names, " ")
	// An unsupported registration has no reliably projected runner name.
	if e.ambiguous {
		r.name = ""
	}
	var inBlock bool
	var inBacktick, inDouble, inSingle bool
	for i := e.headerLine - 1; i < e.endLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = textscan.Advance(line, inBacktick, inDouble, inSingle)
		if pre {
			continue
		}
		clean, next := stripBlockCommentAndReturnState(line, inBlock)
		inBlock = next
		trimmed := strings.TrimSpace(clean)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		// Child registrations do not contribute body bytes to this record.
		child := false
		for j := range entries {
			p := &entries[j]
			if p.headerLine > e.headerLine && p.headerLine <= i+1 && p.endLine >= i+1 && p.endLine <= e.endLine {
				child = true
				break
			}
		}
		if child {
			continue
		}
		// Source text cannot establish the reporter channel or testcase
		// attachment of console output, regardless of its payload.
		if tsOutputStart.MatchString(maskScriptData(clean, false)) {
			r.uncertain = true
		}
		if uncertainScriptHelper(clean, false) {
			r.uncertain = true
		}
	}
	return r
}
func projectPyDef(d *pyTestDef, lines []string) *runnerRecord {
	r := &runnerRecord{unsupported: pyRegistrationConditional(d, lines)}
	var inBacktick, inDouble, inSingle bool
	for i := d.headerLine; i < d.endLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = textscan.Advance(line, inBacktick, inDouble, inSingle)
		if pre {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// A print or logging-shaped method call is possible output, even
		// when its receiver is not a verified logging channel.
		if pyOutputStart.MatchString(maskScriptData(line, true)) {
			r.uncertain = true
		}
		if uncertainScriptHelper(line, true) {
			r.uncertain = true
		}

	}
	return r
}

// Registration inside a control block or its single-statement body is outside
// the straight-line subset. A control header can leave its opening brace for
// the next line, so a pending control survives until its statement starts.
func tsRegistrationConditional(e *tsTestEntry, lines []string) bool {
	depth := 0
	type control struct {
		depth  int
		opened bool
	}
	var controls []control
	var block bool
	for i := 0; i < e.headerLine && i < len(lines); i++ {
		clean, next := stripBlockCommentAndReturnState(lines[i], block)
		block = next
		code := stripTsStringsAndComments(clean)
		hasControl := tsControl.MatchString(code)
		if hasControl {
			controls = append(controls, control{depth: depth})
		}
		if i == e.headerLine-1 {
			return len(controls) > 0
		}
		opens := strings.Count(code, "{")
		closes := strings.Count(code, "}")
		if len(controls) > 0 && opens > 0 {
			controls[len(controls)-1].opened = true
		}
		depth += opens - closes
		for len(controls) > 0 {
			last := controls[len(controls)-1]
			if last.opened && depth <= last.depth {
				controls = controls[:len(controls)-1]
				continue
			}
			if !last.opened && !hasControl && strings.TrimSpace(code) != "" && !strings.HasPrefix(strings.TrimSpace(code), "{") {
				controls = controls[:len(controls)-1]
				continue
			}
			break
		}
	}
	return false
}

// tsRegistrationNested tracks brace scopes before a candidate registration.
// Only the literal callbacks of recognized test/describe entries are supported
// scopes. Ordinary functions and callbacks cannot register a known record.
func tsRegistrationNested(e *tsTestEntry, entries tsTestEntries, lines []string) bool {
	var scopes []bool
	var expressions []bool
	shortCircuit := false
	var block bool
	var inBacktick, inDouble, inSingle bool
	previous := ""
	pendingCallback := false
	for i := 0; i < e.headerLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = textscan.Advance(line, inBacktick, inDouble, inSingle)
		if pre {
			continue
		}
		clean, next := stripBlockCommentAndReturnState(line, block)
		block = next
		code := maskScriptData(clean, false)
		header := reTsTestCallHeader.FindStringIndex(code)
		callback := -1
		if pendingCallback {
			callback = strings.Index(code, "{")
		}
		if header != nil && (strings.Contains(code[header[1]:], "=>") || tsFunction.MatchString(code[header[1]:])) {
			for j := range entries {
				if entries[j].headerLine == i+1 {
					if off := strings.Index(code[header[1]:], "{"); off >= 0 {
						callback = header[1] + off
					} else {
						pendingCallback = true
					}
					break
				}
			}
		}
		for pos, c := range code {
			if i == e.headerLine-1 && header != nil && pos == header[0] {
				for _, unsupported := range scopes {
					if unsupported {
						return true
					}
				}
				prefix := code[:pos]
				return shortCircuit || strings.Contains(prefix[strings.LastIndex(prefix, ";")+1:], "=>") || strings.HasSuffix(previous, "=>") || tsControl.MatchString(prefix)
			}
			switch c {
			case '&', '|':
				if pos+1 < len(code) && code[pos+1] == byte(c) {
					shortCircuit = true
				}
			case '(':
				expressions = append(expressions, shortCircuit)
			case ')':
				if len(expressions) > 0 {
					expressions = expressions[:len(expressions)-1]
				}
				shortCircuit = false
				for _, conditional := range expressions {
					shortCircuit = shortCircuit || conditional
				}
			case ';':
				shortCircuit = false
				pendingCallback = false
			case '{':
				scopes = append(scopes, pos != callback)
				if pos == callback {
					pendingCallback = false
				}
			case '}':
				if len(scopes) > 0 {
					scopes = scopes[:len(scopes)-1]
				}
			}
		}
		if trimmed := strings.TrimSpace(code); trimmed != "" {
			previous = trimmed
			if len(expressions) == 0 {
				pendingCallback = false
			}
			if len(expressions) == 0 && !strings.HasSuffix(trimmed, "&&") && !strings.HasSuffix(trimmed, "||") {
				shortCircuit = false
			}
		}
	}
	return false
}

var scriptCallStart = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*(?:\s*\.\s*[A-Za-z_$][A-Za-z0-9_$]*)*\s*\(`)

// maskScriptData preserves byte positions while hiding quoted text and inline
// comments. Calls are identified in code; literal arguments are read separately.
func maskScriptData(line string, python bool) string {
	data := []byte(line)
	for i := 0; i < len(line); {
		if python && line[i] == '#' || !python && i+1 < len(line) && line[i:i+2] == "//" {
			for j := i; j < len(data); j++ {
				data[j] = ' '
			}
			break
		}
		if !python && i+1 < len(line) && line[i:i+2] == "/*" {
			end := strings.Index(line[i+2:], "*/")
			stop := len(line)
			if end >= 0 {
				stop = i + 2 + end + 2
			}
			for j := i; j < stop; j++ {
				data[j] = ' '
			}
			i = stop
			continue
		}
		if line[i] == '\'' || line[i] == '"' || !python && line[i] == '`' {
			quote := line[i]
			data[i] = ' '
			i++
			for i < len(line) {
				c := line[i]
				data[i] = ' '
				i++
				if c == '\\' && i < len(line) {
					data[i] = ' '
					i++
					continue
				}
				if c == quote {
					break
				}
			}
			continue
		}
		i++
	}
	return string(data)
}

// uncertainScriptHelper inspects literal arguments of actual calls, independent
// of recognized output calls elsewhere on the same line. Assignment values and
// comment text do not describe a possible output route.
func uncertainScriptHelper(line string, python bool) bool {
	code := maskScriptData(line, python)
	for _, m := range scriptCallStart.FindAllStringIndex(code, -1) {
		outputPattern := tsOutputStart
		if python {
			outputPattern = pyOutputStart
		}
		knownOutput := false
		for _, output := range outputPattern.FindAllStringIndex(code, -1) {
			if output[1] == m[1] {
				knownOutput = true
				break
			}
		}
		if knownOutput {
			continue
		}
		name := strings.TrimSpace(code[m[0] : m[1]-1])
		// Registration titles are Name input, never possible body output.
		// Unsupported registration shapes are classified by the entry projector.
		if !python && (name == "it" || name == "test" || name == "describe") {
			continue
		}
		if !python && (name == "console.log" || name == "console.info" || name == "console.debug" || name == "console.warn" || name == "console.error") {
			continue
		}
		if python {
			if name == "print" {
				continue
			}
			dot := strings.LastIndex(name, ".")
			if dot >= 0 {
				switch name[dot+1:] {
				case "debug", "info", "warning", "warn", "error", "critical", "log", "exception":
					continue
				}
			}
		}
		start := m[1]
		depth := 0
		for j := start; j < len(code); j++ {
			switch code[j] {
			case '(', '[', '{':
				depth++
			case ')':
				if depth == 0 {
					if helperLiteral(line[start:j], python) {
						return true
					}
					j = len(code)
					continue
				}
				depth--
			case ']', '}':
				depth--
			case ',':
				if depth == 0 {
					if helperLiteral(line[start:j], python) {
						return true
					}
					start = j + 1
				}
			}
		}
	}
	return false
}
func helperLiteral(arg string, python bool) bool {
	value, ok := decodeQuoted(strings.TrimSpace(arg), python)
	return ok && materialLiteral(value, false)
}

var rePyOrdinaryDef = regexp.MustCompile(`^(?:async\s+)?def\s+`)

// Test definitions inside control or function suites have unsupported registration.
// Class suites retain their existing treatment.
func pyRegistrationConditional(d *pyTestDef, lines []string) bool {
	var controls []int
	var inBacktick, inDouble, inSingle bool
	for i := 0; i < d.headerLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = textscan.Advance(line, inBacktick, inDouble, inSingle)
		if pre {
			continue
		}
		code := strings.TrimSpace(maskScriptData(line, true))
		if code == "" {
			continue
		}
		indent := pyIndent(line)
		for len(controls) > 0 && indent <= controls[len(controls)-1] {
			controls = controls[:len(controls)-1]
		}
		if i == d.headerLine-1 {
			return len(controls) > 0
		}
		if pyControl.MatchString(code) || rePyOrdinaryDef.MatchString(code) {
			controls = append(controls, indent)
		}
	}
	return false
}
