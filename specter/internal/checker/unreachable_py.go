// Bounded Python runner-record projection under spec-check C-10/C-23.
package checker

import (
	"regexp"
	"strings"

	"github.com/Hanalyx/specter/internal/textscan"
)

// rePyTestDef matches a Python test function definition. Captures the
// leading whitespace (group 1) and the function name (group 2).
var rePyTestDef = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+(test_\w*)\s*\(`)

// scanPyFile implements C-10 for Python test files.
func scanPyFile(path, content string, strictness string) []CheckDiagnostic {
	lines := strings.Split(content, "\n")
	defs := collectPyTestDefs(lines)
	comments := collectPyAnnotations(lines)

	var diags []CheckDiagnostic
	for _, ac := range comments.acs {
		specID := comments.activeSpecAt(ac.line)
		def := defs.attributeSourceAc(ac.line, lines)
		if def == nil {
			diags = append(diags, CheckDiagnostic{
				subject:  Target{SpecID: specID, ACID: ac.id},
				Kind:     "unreachable_annotation_unknown",
				Severity: "warning",
				Message:  formatUnknownMessage(path, ac.line, ac.id),
			})
			continue
		}
		verdict := projectPyDef(def, lines).verdict(specID, ac.id)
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

// pyTestDef captures one `def test_<name>(...)` declaration.
type pyTestDef struct {
	name       string
	headerLine int
	endLine    int
	indent     int // # of leading-whitespace columns of the def
}

type pyTestDefs []pyTestDef

// attributeSourceAc distinguishes a dedented declaration comment from a comment
// inside the preceding function; Python ignores comment indentation for execution.
func (ds pyTestDefs) attributeSourceAc(line int, lines []string) *pyTestDef {
	for i := range ds {
		if line > ds[i].headerLine && line <= ds[i].endLine && line <= len(lines) && pyIndent(lines[line-1]) > ds[i].indent {
			return &ds[i]
		}
	}
	for i := range ds {
		if ds[i].headerLine >= line {
			return &ds[i]
		}
	}
	return nil
}

// collectPyTestDefs scans Python lines, identifies test-function
// definitions, and computes each body's line span via indentation.
//
// Indentation rules (PEP 8 conventional):
//   - A test function's body consists of lines indented MORE than
//     the def's own indentation.
//   - Body ends at the first line whose indentation is <= def's
//     indentation AND which is non-blank, non-comment.
//   - Blank lines and comment-only lines inside the body do NOT
//     terminate the body.
//
// Tabs are counted as a single column unit (we don't expand them).
// Mixed tab/space indentation in real codebases is rare; if a project
// hits a false attribution from mixed indentation, the operator can
// apply the per-file off-switch (TBD in v0.13.1).
func collectPyTestDefs(lines []string) pyTestDefs {
	var out pyTestDefs
	var inTripleDouble, inTripleSingle, inBacktick bool

	for i, line := range lines {
		preD, preS, preB := inTripleDouble, inTripleSingle, inBacktick
		inBacktick, inTripleDouble, inTripleSingle = textscan.Advance(line, inBacktick, inTripleDouble, inTripleSingle)
		if preD || preS || preB {
			continue
		}
		// Skip line-comments at any indentation.
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		m := rePyTestDef.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		def := pyTestDef{
			name:       m[2],
			headerLine: i + 1,
			indent:     len(m[1]),
		}
		def.endLine = findPyDefEnd(lines, i, def.indent)
		out = append(out, def)
	}
	return out
}

// findPyDefEnd returns the 1-indexed line where the test function
// body ends, via indentation tracking. The body ends at the first
// line (after the def) whose effective indentation is <= def.indent
// AND which is not blank or a pure comment.
func findPyDefEnd(lines []string, headerIndex, defIndent int) int {
	var inTripleDouble, inTripleSingle, inBacktick bool
	for i := headerIndex + 1; i < len(lines); i++ {
		line := lines[i]
		preD, preS, preB := inTripleDouble, inTripleSingle, inBacktick
		inBacktick, inTripleDouble, inTripleSingle = textscan.Advance(line, inBacktick, inTripleDouble, inTripleSingle)
		if preD || preS || preB {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := pyIndent(line)
		if indent <= defIndent {
			return i // last body line is i-1 (0-indexed); we want 1-indexed end-of-body = i
		}
	}
	return len(lines)
}

// pyIndent returns the count of leading whitespace columns for a
// Python source line. Each tab counts as 1 column for simplicity.
func pyIndent(line string) int {
	n := 0
	for _, c := range line {
		if c == ' ' || c == '\t' {
			n++
			continue
		}
		break
	}
	return n
}

// pyAnnotations holds @spec / @ac comments scanned from Python source.
type pyAnnotations struct {
	specs []specComment
	acs   []acComment
}

func (a *pyAnnotations) activeSpecAt(line int) string {
	var current string
	for _, s := range a.specs {
		if s.line > line {
			break
		}
		current = s.id
	}
	return current
}

// collectPyAnnotations scans Python source for `# @spec <id>` and
// `# @ac AC-NN` markers. Skips lines fully inside multi-line strings
// (e.g., docstrings) to avoid matching annotations that are payload.
func collectPyAnnotations(lines []string) pyAnnotations {
	var out pyAnnotations
	var inTripleDouble, inTripleSingle, inBacktick bool
	for i, line := range lines {
		preD, preS, preB := inTripleDouble, inTripleSingle, inBacktick
		inBacktick, inTripleDouble, inTripleSingle = textscan.Advance(line, inBacktick, inTripleDouble, inTripleSingle)
		if preD || preS || preB {
			continue
		}
		appendSource(&out.specs, &out.acs, i+1, line)
	}
	return out
}
