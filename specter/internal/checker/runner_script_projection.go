package checker

import (
	"regexp"
	"strings"
)

var tsOutputStart = regexp.MustCompile(`\bconsole\.(?:log|info|debug|warn|error)\s*\(`)
var pyOutputStart = regexp.MustCompile(`(?:\bprint|[\w.()]+\.(?:debug|info|warning|warn|error|critical|log|exception))\s*\(`)
var tsControl = regexp.MustCompile(`\b(?:if|for|while|switch)\s*\(`)
var pyControl = regexp.MustCompile(`^(?:if|elif|else|for|while|try|except|with)\b`)

func projectTsEntry(entries tsTestEntries, e *tsTestEntry, lines []string) *runnerRecord {
	r := &runnerRecord{uncertain: e.ambiguous, unsupported: e.ambiguous || tsRegistrationConditional(e, lines)}
	var names []string
	for i := range entries {
		p := &entries[i]
		if p.kind == "describe" && p.headerLine < e.headerLine && p.endLine >= e.endLine {
			names = append(names, p.title)
			if p.ambiguous {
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
	depth := 0
	controlDepth := -1
	var inBlock bool
	var inBacktick, inDouble, inSingle bool
	for i := e.headerLine - 1; i < e.endLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = updateMultilineStringState(line, inBacktick, inDouble, inSingle)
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
		code := stripTsStringsAndComments(clean)
		if tsControl.MatchString(code) {
			controlDepth = depth
		}
		matches := tsOutputStart.FindAllStringIndex(maskScriptData(clean, false), -1)
		for _, m := range matches {
			text, ok := literalCallArgument(clean[m[1]:], false)
			if !ok || controlDepth >= 0 {
				r.uncertain = true
			} else {
				r.body += text + "\n"
			}
		}
		if uncertainScriptHelper(clean, false) {
			r.uncertain = true
		}

		depth += strings.Count(code, "{") - strings.Count(code, "}")
		if controlDepth >= 0 && depth <= controlDepth {
			controlDepth = -1
		}
	}
	return r
}
func projectPyDef(d *pyTestDef, lines []string) *runnerRecord {
	r := &runnerRecord{unsupported: pyRegistrationConditional(d, lines)}
	controlIndent := -1
	var inBacktick, inDouble, inSingle bool
	for i := d.headerLine; i < d.endLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = updateMultilineStringState(line, inBacktick, inDouble, inSingle)
		if pre {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := pyIndent(line)
		if controlIndent >= 0 && indent <= controlIndent {
			controlIndent = -1
		}
		if pyControl.MatchString(trimmed) {
			controlIndent = indent
		}
		matches := pyOutputStart.FindAllStringIndex(maskScriptData(line, true), -1)
		for _, m := range matches {
			text, ok := literalCallArgument(line[m[1]:], true)
			if !ok || controlIndent >= 0 {
				r.uncertain = true
			} else {
				r.body += text + "\n"
			}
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
// of supported output calls elsewhere on the same line. Assignment values and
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

// Indented test definitions under an active control suite are registrations whose
// existence is outside the straight-line forecast. Class suites remain supported.
func pyRegistrationConditional(d *pyTestDef, lines []string) bool {
	var controls []int
	var inBacktick, inDouble, inSingle bool
	for i := 0; i < d.headerLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = updateMultilineStringState(line, inBacktick, inDouble, inSingle)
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
		if pyControl.MatchString(code) {
			controls = append(controls, indent)
		}
	}
	return false
}
