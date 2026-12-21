package checker

import (
	"regexp"
	"sort"
	"strings"

	"github.com/Hanalyx/specter/internal/textscan"
)

var tsOutputStart = regexp.MustCompile(`\bconsole\.(?:log|info|debug|warn|error)\s*\(`)
var pyOutputStart = regexp.MustCompile(`(?:\bprint|[\w.()]+\.(?:debug|info|warning|warn|error|critical|log|exception))\s*\(`)
var tsFunction = regexp.MustCompile(`\bfunction\b`)
var tsControl = regexp.MustCompile(`\b(?:if|for|while|switch)\s*\(`)
var pyControl = regexp.MustCompile(`^(?:if|elif|else|for|while|try|except|finally|with|match|case)\b`)

func projectTsEntry(entries tsTestEntries, e *tsTestEntry, src *tsSource) *runnerRecord {
	r := &runnerRecord{uncertain: e.ambiguous, unsupported: e.ambiguous || tsRegistrationConditional(e, src) || tsRegistrationNested(e, entries, src)}
	var names []string
	for i := range entries {
		p := &entries[i]
		if p.kind == "describe" && p.headerLine < e.headerLine && p.endLine >= e.endLine {
			names = append(names, p.title)
			if p.ambiguous || tsRegistrationConditional(p, src) || tsRegistrationNested(p, entries, src) {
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
	for i := e.headerLine - 1; i < e.endLine && i < len(src.lines); i++ {
		code := src.code[i]
		if strings.TrimSpace(code) == "" {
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
		if tsOutputStart.MatchString(code) {
			r.uncertain = true
		}
		if uncertainScriptHelper(src.lines[i], code, false) {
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
		code := maskPythonData(line)
		if pyOutputStart.MatchString(code) {
			r.uncertain = true
		}
		if uncertainScriptHelper(line, code, true) {
			r.uncertain = true
		}

	}
	return r
}

// Registration inside a control block or its single-statement body is outside
// the straight-line subset. A control header can leave its opening brace for
// the next line, so a pending control survives until its statement starts.
// A single statement ends at a semicolon outside its brackets, at a bracket
// that closes one opened before it, or at a line break outside its brackets
// after an operand when the next line does not continue it. It can span
// lines, and a registration on the line where it ends, after its end, is
// outside the control. On the registration's line only the code before it
// counts. The while that ends a do statement, after the do's body, is not
// a control.
func tsRegistrationConditional(e *tsTestEntry, src *tsSource) bool {
	type control struct {
		depth  int  // brace depth at the header
		opened bool // the body is a block
		body   bool // a single-statement body has started
		nested bool // the body is a control on a later line
		open   int  // brackets the body opened and has not closed
	}
	var controls []control
	var dos []int // brace depths of do statements whose while is pending
	depth := 0
	prev := byte(0) // the last code byte before the line
	// brace moves d across one brace byte and drops a do whose braces
	// closed, such as the property name in { do: 1 }.
	brace := func(c byte, d int) int {
		switch c {
		case '{':
			d++
		case '}':
			d--
			for len(dos) > 0 && dos[len(dos)-1] > d {
				dos = dos[:len(dos)-1]
			}
		}
		return d
	}
	// finish ends the innermost control, and every enclosing control
	// whose single-statement body was that control.
	finish := func() {
		controls = controls[:len(controls)-1]
		for len(controls) > 0 && controls[len(controls)-1].nested {
			controls = controls[:len(controls)-1]
		}
	}
	header := e.headerLine - 1
	for i := 0; i <= header && i < len(src.code); i++ {
		line := src.code[i]
		if i == header {
			if m := tsHeaderAt(line, src.start[i].Member()); m != nil {
				line = line[:m[0]]
			}
		}
		code := line
		at, rest, ok := -1, "", false
		// A do's while follows the end of its body: a semicolon or a
		// closing brace, or a line break after an operand.
		lineEnded := prev == ';' || prev == '}' || src.start[i].Operand
		d, from := depth, 0
		for _, k := range tsControls(line, src.start[i].Member()) {
			for ; from < k.at; from++ {
				d = brace(line[from], d)
			}
			before := strings.TrimRightFunc(line[:k.at], textscan.IsSpace)
			ended := strings.HasSuffix(before, ";") || strings.HasSuffix(before, "}") || before == "" && lineEnded
			switch {
			case k.do:
				dos = append(dos, d)
			case k.while && ended && len(dos) > 0 && dos[len(dos)-1] == d:
				dos = dos[:len(dos)-1]
			default:
				at, rest, ok = k.at, k.rest, k.ok
			}
		}
		for ; from < len(line); from++ {
			d = brace(line[from], d)
		}
		if at >= 0 {
			if n := len(controls); n > 0 && !controls[n-1].opened && !controls[n-1].body {
				controls[n-1].body, controls[n-1].nested = true, true
			}
			// The control sits inside the braces that open or close
			// before it on its line, such as } else {.
			d := depth + strings.Count(line[:at], "{") - strings.Count(line[:at], "}")
			controls = append(controls, control{depth: d})
			code = rest
			if !ok {
				// A condition that does not close on its line is not
				// followed, so the next line starts the body.
				code = ""
			}
		}
		ended := false
		if n := len(controls); n > 0 && !controls[n-1].opened {
			c := &controls[n-1]
			t := strings.TrimSpace(code)
			switch {
			case !c.body && strings.HasPrefix(t, "{"):
				c.opened = true
			case c.body || t != "":
				c.body = true
				c.open, ended = tsStatementScan(code, c.open)
				if !ended && i < header && t != "" && c.open == 0 {
					ended = src.endsOperand(i) && !src.continues(i)
				}
			}
		}
		if ended {
			finish()
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		for len(controls) > 0 {
			last := controls[len(controls)-1]
			if !last.opened || depth > last.depth {
				break
			}
			finish()
		}
		if t := strings.TrimRightFunc(line, textscan.IsSpace); t != "" {
			prev = t[len(t)-1]
		}
	}
	return len(controls) > 0
}

// tsKeyword is a control keyword that tsControls found in a masked line.
type tsKeyword struct {
	at    int    // offset of the keyword
	rest  string // code after the condition, or after else
	ok    bool   // the condition closes on the line
	do    bool   // do, which starts a do statement
	while bool   // while, which may end a do statement
}

// reTsStatementWord matches else and do. tsControl matches the keywords
// with a condition.
var reTsStatementWord = regexp.MustCompile(`\b(?:else|do)\b`)

// tsControls returns the control keywords in code, a masked line, in
// order: if, for, while or switch with its condition, else, and do. A
// keyword after a dot, or with only blanks before it when member reports
// that the line starts after a member dot, is a property, and one joined
// to a name character (tsNameJoin) is part of a name such as $do or doπ. Any
// other else or do that is not a keyword is a property name inside
// braces, such as { else: 0 }: an else there ends at the closing brace,
// before any registration outside it, and the caller drops a do when its
// braces close.
func tsControls(code string, member bool) []tsKeyword {
	var out []tsKeyword
	property := func(at int) bool {
		if tsJoinsBefore(code[:at]) {
			return true // part of a name such as $do or πdo
		}
		before := strings.TrimRightFunc(code[:at], textscan.IsSpace)
		return strings.HasSuffix(before, ".") || before == "" && member
	}
	for _, m := range tsControl.FindAllStringIndex(code, -1) {
		if property(m[0]) {
			continue
		}
		k := tsKeyword{at: m[0], while: strings.HasPrefix(code[m[0]:], "while")}
		depth := 0
		for j := m[1] - 1; j < len(code); j++ {
			if code[j] == '(' {
				depth++
			} else if code[j] == ')' {
				if depth--; depth == 0 {
					k.rest, k.ok = code[j+1:], true
					break
				}
			}
		}
		out = append(out, k)
	}
	for _, m := range reTsStatementWord.FindAllStringIndex(code, -1) {
		switch {
		case property(m[0]), tsJoinsAfter(code[m[1]:]):
		case code[m[0]] == 'd':
			out = append(out, tsKeyword{at: m[0], do: true})
		default:
			out = append(out, tsKeyword{at: m[0], rest: code[m[1]:], ok: true})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].at < out[b].at })
	return out
}

// tsStatementScan advances a single statement over code, a piece of masked
// code, from open brackets that the statement opened and has not closed.
// It reports whether the statement ends in code: at a semicolon outside its
// brackets, or at a bracket that closes one opened before it.
func tsStatementScan(code string, open int) (int, bool) {
	for k := 0; k < len(code); k++ {
		switch code[k] {
		case '(', '[', '{':
			open++
		case ')', ']', '}':
			open--
			if open < 0 {
				return open, true
			}
		case ';':
			if open == 0 {
				return open, true
			}
		}
	}
	return open, false
}

// tsRegistrationNested tracks brace scopes before a candidate registration.
// Only the literal callbacks of recognized test/describe entries are supported
// scopes. Ordinary functions and callbacks cannot register a known record.
func tsRegistrationNested(e *tsTestEntry, entries tsTestEntries, src *tsSource) bool {
	var scopes []bool
	var expressions []bool
	shortCircuit := false
	previous := ""
	pendingCallback := false
	for i := 0; i < e.headerLine && i < len(src.code); i++ {
		code := src.code[i]
		header := tsHeaderAt(code, src.start[i].Member())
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

// maskPythonData preserves byte positions while hiding quoted text and
// line comments in a line of Python. Calls are identified in code; literal
// arguments are read separately. TS/JS lines are masked by the shared
// scanner (tsSource).
func maskPythonData(line string) string {
	data := []byte(line)
	for i := 0; i < len(line); {
		if line[i] == '#' {
			for j := i; j < len(data); j++ {
				data[j] = ' '
			}
			break
		}
		if line[i] == '\'' || line[i] == '"' {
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
// comment text do not describe a possible output route. code is line with its
// data masked at the same byte positions.
func uncertainScriptHelper(line, code string, python bool) bool {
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

var pyParametrize = regexp.MustCompile(`^@(?:\w+\.)*parametrize\s*\(`)

// Pytest can add IDs via an indirect decorator or a fixture supplied by
// conftest.py. Do not infer a literal runner name from the def alone.
func pyDynamicArguments(code string, continuation []string, method bool) bool {
	_, tail, _ := strings.Cut(code, "(")
	// Only an empty list or a lone receiver is statically safe.
	// Ignore blank lines and comments between signature tokens.
	receiver := false
	for {
		args, _, closed := strings.Cut(tail, ")")
		args = strings.TrimSpace(args)
		if args != "" {
			name := strings.TrimSpace(strings.TrimSuffix(args, ","))
			if !method || receiver || (name != "self" && name != "cls") {
				return true
			}
			receiver = true
		}
		if closed {
			return false
		}
		if len(continuation) == 0 {
			return true
		}
		tail = maskPythonData(continuation[0])
		continuation = continuation[1:]
	}
}

// Test definitions inside control or function suites have unsupported registration.
func pyRegistrationConditional(d *pyTestDef, lines []string) bool {
	var controls []int
	parameterized := -1
	var classes []int
	var inBacktick, inDouble, inSingle bool
	for i := 0; i < d.headerLine && i < len(lines); i++ {
		line := lines[i]
		pre := inBacktick || inDouble || inSingle
		inBacktick, inDouble, inSingle = textscan.Advance(line, inBacktick, inDouble, inSingle)
		if pre {
			continue
		}
		code := strings.TrimSpace(maskPythonData(line))
		if code == "" {
			continue
		}
		indent := pyIndent(line)
		for len(controls) > 0 && indent <= controls[len(controls)-1] {
			controls = controls[:len(controls)-1]
		}
		for len(classes) > 0 && indent <= classes[len(classes)-1] {
			classes = classes[:len(classes)-1]
		}
		if i == d.headerLine-1 {
			return len(controls) > 0 || parameterized == indent || pyDynamicArguments(code, lines[i+1:], len(classes) > 0)
		}
		if pyParametrize.MatchString(code) {
			parameterized = indent
		}
		if strings.HasPrefix(code, "class ") {
			classes = append(classes, indent)
			if parameterized == indent {
				controls = append(controls, indent)
			}
		}
		if rePyOrdinaryDef.MatchString(code) || strings.HasPrefix(code, "class ") {
			parameterized = -1
		}
		if pyControl.MatchString(code) || rePyOrdinaryDef.MatchString(code) {
			controls = append(controls, indent)
		}
	}
	return false
}
