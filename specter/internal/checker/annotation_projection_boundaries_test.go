// @spec spec-check
package checker_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

type s5BoundaryCase struct {
	name, file, source, kind, target string
	line                             int
}

// @ac AC-52
func TestAnnotationProjectionNonEmissionBoundaries(t *testing.T) {
	rows := []s5BoundaryCase{}
	for _, lang := range []string{"ts", "python"} {
		bodies := []struct{ name, ts, python, kind string }{
			{"assignment-pair", `const value = 'ma-spec/AC-01';`, `value = 'ma-spec/AC-01'`, "unreachable_annotation"},
			{"assignment-markers", `const value = '// @spec ma-spec\n// @ac AC-01';`, `value = '// @spec ma-spec\n// @ac AC-01'`, "unreachable_annotation"},
			{"inline-comment-pair", `ordinary(); // payload: ma-spec/AC-01`, `ordinary() # payload: ma-spec/AC-01`, "unreachable_annotation"},
			{"inline-comment-markers", `ordinary(); // payload: "// @spec ma-spec\n// @ac AC-01"`, `ordinary() # payload: "// @spec ma-spec\n// @ac AC-01"`, "unreachable_annotation"},
			{"ordinary-call", `ordinary('plain');`, `ordinary('plain')`, "unreachable_annotation"},
			{"pair-helper", `helper('ma-spec/AC-01');`, `helper('ma-spec/AC-01')`, "unreachable_annotation_unknown"},
			{"marker-helper", `helper('// @spec ma-spec\n// @ac AC-01');`, `helper('// @spec ma-spec\n// @ac AC-01')`, "unreachable_annotation_unknown"},
			{"plain-output-then-helper", `console.log('plain'); helper('ma-spec/AC-01');`, `print('plain'); helper('ma-spec/AC-01')`, "unreachable_annotation_unknown"},
			{"complete-output-then-helper", `console.log('// @spec ma-spec\n// @ac AC-01'); helper('ma-spec/AC-01');`, `print('// @spec ma-spec\n// @ac AC-01'); helper('ma-spec/AC-01')`, "unreachable_annotation_unknown"},
			{"complete-output-control", `console.log('// @spec ma-spec\n// @ac AC-01');`, `print('// @spec ma-spec\n// @ac AC-01')`, "unreachable_annotation_unknown"},
		}
		for _, body := range bodies {
			r := s5BoundaryCase{name: lang + "/" + body.name, file: "boundary.test.ts", source: "// @spec ma-spec\n// @ac AC-01\nit('neutral', () => {\n" + body.ts + "\n});\n", kind: body.kind, line: 2}
			if lang == "python" {
				r.file = "test_boundary.py"
				r.source = "# @spec ma-spec\n# @ac AC-01\ndef test_boundary():\n    " + body.python + "\n"
			}
			rows = append(rows, r)
		}
	}
	rows = append(rows,
		s5BoundaryCase{name: "ts/it-title-markers-not-output", file: "boundary.test.ts", source: "// @spec ma-spec\n// @ac AC-01\nit('// @spec ma-spec\\n// @ac AC-01', () => {});\n", kind: "unreachable_annotation", line: 2},
		s5BoundaryCase{name: "ts/describe-title-markers-not-output", file: "boundary.test.ts", source: "// @spec ma-spec\ndescribe('// @spec ma-spec\\n// @ac AC-01', () => {\n// @ac AC-01\nit('neutral', () => {});\n});\n", kind: "unreachable_annotation", line: 3},
	)
	rows = append(rows, s5BoundaryCase{name: "ts/known-name-over-same-line-helper", file: "boundary.test.ts", source: "// @spec ma-spec\n// @ac AC-01\nit('ma-spec/AC-01', () => {\nconsole.log('plain'); helper('ma-spec/AC-01');\n});\n", line: 2})
	for _, r := range rows {
		t.Run("spec-check/AC-52/"+r.name, func(t *testing.T) { s5BoundaryAssert(t, r) })
	}
}

// @ac AC-53
func TestAnnotationProjectionGoUnsupportedCallbackAttribution(t *testing.T) {
	rows := []s5BoundaryCase{
		{name: "conditional-literal-callback", source: `package fixture
// @spec ma-spec
func TestBoundary(t *testing.T) {
 if true {
  t.Run("neutral", func(t *testing.T) {
   // @ac AC-01
   fmt.Println("// @spec ma-spec\n// @ac AC-01")
  })
 }
 t.Run("ma-spec/AC-01", func(t *testing.T) {})
}
`, kind: "unreachable_annotation_unknown", line: 6},
		{name: "conditional-dynamic-callback", source: `package fixture
// @spec ma-spec
func TestBoundary(t *testing.T) {
 if enabled {
  t.Run("neutral", func(t *testing.T) {
   // @ac AC-01
   fmt.Println("// @spec ma-spec\n// @ac AC-01")
  })
 }
 t.Run("ma-spec/AC-01", func(t *testing.T) {})
}
`, kind: "unreachable_annotation_unknown", line: 6},
		{name: "dynamic-name-callback", source: `package fixture
// @spec ma-spec
func TestBoundary(t *testing.T) {
 t.Run(name, func(t *testing.T) {
  // @ac AC-01
  fmt.Println("// @spec ma-spec\n// @ac AC-01")
 })
 t.Run("ma-spec/AC-01", func(t *testing.T) {})
}
`, kind: "unreachable_annotation_unknown", line: 5},
		{name: "ordinary-sibling-isolation", source: `package fixture
// @spec ma-spec
func TestBoundary(t *testing.T) {
 t.Run("neutral", func(t *testing.T) {
  // @ac AC-01
  ordinary()
 })
 t.Run("ma-spec/AC-01", func(t *testing.T) {})
}
`, kind: "unreachable_annotation", line: 5},
		{name: "local-named-callback-positive", source: `package fixture
// @spec ma-spec
func TestBoundary(t *testing.T) {
 t.Run("ma-spec/AC-01", func(t *testing.T) {
  // @ac AC-01
  ordinary()
 })
 t.Run("neutral", func(t *testing.T) {})
}
`, line: 5},
	}
	for _, r := range rows {
		r.file = "boundary_test.go"
		t.Run("spec-check/AC-53/"+r.name, func(t *testing.T) { s5BoundaryAssert(t, r) })
	}
}

// @ac AC-52
func TestAnnotationProjectionPythonEnclosingRegistration(t *testing.T) {
	rows := []s5BoundaryCase{
		// No-output bodies isolate registration uncertainty from script transport.
		{name: "literal-if-no-output", source: "# @spec ma-spec\nif True:\n    # @ac AC-01\n    def test_boundary():\n        pass\n", kind: "unreachable_annotation_unknown", line: 3},
		{name: "dynamic-if-no-output", source: "# @spec ma-spec\nif enabled:\n    # @ac AC-01\n    def test_boundary():\n        pass\n", kind: "unreachable_annotation_unknown", line: 3},
		{name: "for-loop-no-output", source: "# @spec ma-spec\nfor value in values:\n    # @ac AC-01\n    def test_boundary():\n        pass\n", kind: "unreachable_annotation_unknown", line: 3},
		{name: "top-level-no-output-control", source: "# @spec ma-spec\n# @ac AC-01\ndef test_boundary():\n    pass\n", kind: "unreachable_annotation", line: 2},
		{name: "literal-if", source: "# @spec ma-spec\nif True:\n    # @ac AC-01\n    def test_boundary():\n        print('// @spec ma-spec\\n// @ac AC-01')\n", kind: "unreachable_annotation_unknown", line: 3},
		{name: "dynamic-if", source: "# @spec ma-spec\nif enabled:\n    # @ac AC-01\n    def test_boundary():\n        print('// @spec ma-spec\\n// @ac AC-01')\n", kind: "unreachable_annotation_unknown", line: 3},
		{name: "for-loop", source: "# @spec ma-spec\nfor value in values:\n    # @ac AC-01\n    def test_boundary():\n        print('// @spec ma-spec\\n// @ac AC-01')\n", kind: "unreachable_annotation_unknown", line: 3},
		{name: "top-level-positive", kind: "unreachable_annotation_unknown", source: "# @spec ma-spec\n# @ac AC-01\ndef test_boundary():\n    print('// @spec ma-spec\\n// @ac AC-01')\n", line: 2},
	}
	for _, r := range rows {
		r.file = "test_boundary.py"
		t.Run("spec-check/AC-52/python-enclosing/"+r.name, func(t *testing.T) { s5BoundaryAssert(t, r) })
	}
}

// @ac AC-57
func TestAnnotationProjectionUnsupportedDescribeInheritance(t *testing.T) {
	headers := []struct{ name, header, kind string }{
		{"skip", `describe.skip('neutral', () => {`, "unreachable_annotation_unknown"},
		{"only", `describe.only('neutral', () => {`, "unreachable_annotation_unknown"},
		{"each", `describe.each(['neutral'])('%s', () => {`, "unreachable_annotation_unknown"},
		{"dynamic", `describe(title, () => {`, "unreachable_annotation_unknown"},
		{"literal-positive", `describe('neutral', () => {`, ""},
	}
	for _, header := range headers {
		t.Run("spec-check/AC-57/inherited-"+header.name, func(t *testing.T) {
			s5BoundaryAssert(t, s5BoundaryCase{name: header.name, file: "boundary.test.ts", source: "// @spec ma-spec\n" + header.header + "\nit('ma-spec/AC-01', () => {\n// @ac AC-01\nordinary();\n});\n});\n", kind: header.kind, line: 4})
		})
	}
}

func s5BoundaryAssert(t *testing.T, r s5BoundaryCase) {
	t.Helper()
	lines := strings.Split(r.source, "\n")
	if r.line < 1 || r.line > len(lines) || !strings.Contains(lines[r.line-1], "@ac AC-01") {
		t.Fatalf("invalid fixture annotation coordinate %s:%d", r.file, r.line)
	}
	ds := checker.CheckUnreachableAnnotations(map[string]string{r.file: r.source}, "zero-tolerance")
	if r.kind == "" {
		if len(ds) != 0 {
			t.Errorf("expected reachable record, got %+v", ds)
		}
		return
	}
	if len(ds) != 1 {
		t.Fatalf("expected one %s at %s:%d, got %+v", r.kind, r.file, r.line, ds)
	}
	d := ds[0]
	if d.Kind != r.kind {
		t.Errorf("kind=%s, want %s", d.Kind, r.kind)
	}
	severity := "error"
	if r.kind == "unreachable_annotation_unknown" {
		severity = "warning"
	}
	if d.Severity != severity {
		t.Errorf("severity=%s, want %s", d.Severity, severity)
	}
	coordinate := fmt.Sprintf("%s:%d", r.file, r.line)
	if !strings.Contains(d.Message, coordinate) {
		t.Errorf("missing original coordinate %s: %+v", coordinate, d)
	}
	target := r.target
	if target == "" {
		target = "ma-spec/AC-01"
	}
	if r.kind == "unreachable_annotation" && !strings.Contains(d.Message, target) {
		t.Errorf("missing exact target pair: %+v", d)
	}
}
