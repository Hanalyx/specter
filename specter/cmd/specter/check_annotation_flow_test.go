// @spec spec-check
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type flowCLIDiagnostic struct {
	Kind       string  `json:"kind"`
	Severity   string  `json:"severity"`
	Message    string  `json:"message"`
	SpecID     *string `json:"spec_id"`
	Line       int     `json:"line"`
	TargetPair string  `json:"target_pair"`
}
type flowCLICase struct {
	TargetPair     []string            `json:"target_pair"`
	Name           string              `json:"name"`
	AC             int                 `json:"ac"`
	File           string              `json:"file"`
	Source         string              `json:"source"`
	Report         string              `json:"report"`
	Format         string              `json:"format"`
	Pairs          [][]string          `json:"pairs"`
	Diagnostics    []flowCLIDiagnostic `json:"diagnostics"`
	RunnerExit     int                 `json:"runner_exit"`
	Scanned        int                 `json:"scanned"`
	Dropped        int                 `json:"dropped"`
	ExpectedNames  []string            `json:"expected_names"`
	VetOff         bool                `json:"vet_off"`
	DefaultVetExit *int                `json:"default_vet_exit"`
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74 AC-75
func flowCLICases(t *testing.T) (string, []flowCLICase) {
	t.Helper()
	root := filepath.Join("..", "..", "testdata", "annotation", "flow")
	b, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []flowCLICase `json:"cases"`
	}
	if err = json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cases) != 75 {
		t.Fatalf("case inventory=%d want 75", len(doc.Cases))
	}
	for _, c := range doc.Cases {
		if len(c.TargetPair) != 2 {
			t.Fatalf("invalid source target pair for %s: %v", c.Name, c.TargetPair)
		}
	}
	return root, doc.Cases
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74 AC-75
func flowWrite(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74 AC-75
func flowWorkspace(t *testing.T, file, source string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "specs"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"flow-spec", "ma-spec", "other-spec"} {
		flowWrite(t, filepath.Join(dir, "specs"), id+".spec.yaml", minimalValidSpec(id, 1, "AC-01", "AC-02"))
	}
	flowWrite(t, dir, file, source)
	writeManifestWithStrictness(t, dir, "threshold")
	return dir
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74 AC-75
func flowCheckCLI(t *testing.T, dir, file string, want []flowCLIDiagnostic, wantExit int, strict bool, format string) {
	t.Helper()
	args := []string{"check", "--test"}
	if strict {
		args = append(args, "--strict")
	}
	if format == "json" {
		args = append(args, "--json")
	}
	stdout, stderr, code := runCLISplit(t, dir, args...)
	if code != wantExit {
		t.Errorf("check exit=%d want %d; stdout=%s stderr=%s", code, wantExit, stdout, stderr)
	}
	if stderr != "" {
		t.Errorf("check stderr=%q", stderr)
	}
	var ds []flowCLIDiagnostic
	if format == "json" {
		var doc struct {
			Diagnostics []flowCLIDiagnostic `json:"diagnostics"`
			Summary     struct {
				Errors   int `json:"errors"`
				Warnings int `json:"warnings"`
				Info     int `json:"info"`
			} `json:"summary"`
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(stdout), &fields); err != nil {
			t.Fatalf("JSON document: %v", err)
		}
		var summaryFields map[string]json.RawMessage
		if err := json.Unmarshal(fields["summary"], &summaryFields); err != nil {
			t.Errorf("JSON summary: %v", err)
		}
		for _, key := range []string{"errors", "warnings", "info"} {
			if _, ok := summaryFields[key]; !ok {
				t.Errorf("missing JSON summary field %s", key)
			}
		}
		for _, key := range []string{"diagnostics", "summary"} {
			if _, ok := fields[key]; !ok {
				t.Errorf("missing JSON field %s", key)
			}
		}
		dec := json.NewDecoder(strings.NewReader(stdout))
		if err := dec.Decode(&doc); err != nil {
			t.Fatalf("JSON document: %v: %s", err, stdout)
		}
		var extra any
		if err := dec.Decode(&extra); err != io.EOF {
			t.Errorf("JSON trailing content: %v", err)
		}
		ds = doc.Diagnostics
		errors, warnings, info := 0, 0, 0
		for _, d := range ds {
			if d.SpecID == nil || d.Message == "" {
				t.Errorf("missing JSON diagnostic field: %+v", d)
			}
			switch d.Severity {
			case "error":
				errors++
			case "warning":
				warnings++
			case "info":
				info++
			default:
				t.Errorf("unexpected severity %q", d.Severity)
			}
		}
		if doc.Summary.Errors != errors || doc.Summary.Warnings != warnings || doc.Summary.Info != info {
			t.Errorf("summary=%+v want errors/warnings/info %d/%d/%d", doc.Summary, errors, warnings, info)
		}
	} else {
		re := regexp.MustCompile(`(?m)^(error|warn|info) \[([^]]+)\][^\n]*?: (.+)$`)
		for _, m := range re.FindAllStringSubmatch(stdout, -1) {
			severity := m[1]
			if severity == "warn" {
				severity = "warning"
			}
			ds = append(ds, flowCLIDiagnostic{Kind: m[2], Severity: severity, Message: m[3]})
		}
	}
	if len(ds) != len(want) {
		t.Errorf("diagnostic count=%d want %d: %+v", len(ds), len(want), ds)
	}
	coordinate := regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(file) + `:([0-9]+)\b`)
	for i, w := range want {
		if i >= len(ds) {
			break
		}
		d := ds[i]
		if d.Kind != w.Kind || d.Severity != w.Severity {
			t.Errorf("diagnostic %d=%s/%s want %s/%s", i, d.Kind, d.Severity, w.Kind, w.Severity)
		}
		match := coordinate.FindStringSubmatch(d.Message)
		line := 0
		if len(match) == 2 {
			line, _ = strconv.Atoi(match[1])
		}
		if line != w.Line {
			t.Errorf("coordinate in %q want %s:%d", d.Message, file, w.Line)
		}
		if w.Kind == "unreachable_annotation_unknown" && !strings.Contains(d.Message, "static reachability cannot be determined") {
			t.Errorf("unknown message=%q", d.Message)
		}
		if strings.HasPrefix(w.Kind, "unreachable_annotation") && !regexp.MustCompile(`(?:^|[^A-Za-z0-9-])AC-01(?:$|[^A-Za-z0-9-])`).MatchString(d.Message) {
			t.Errorf("message loses AC: %q", d.Message)
		}
		if w.Kind == "unreachable_annotation" && !regexp.MustCompile(`(?:^|[^A-Za-z0-9/-])`+regexp.QuoteMeta(w.TargetPair)+`(?:$|[^A-Za-z0-9/-])`).MatchString(d.Message) {
			t.Errorf("definite message loses target pair %s: %q", w.TargetPair, d.Message)
		}
		if w.Kind == "unknown_spec_ref" && (!strings.Contains(d.Message, "absent") || format == "json" && (d.SpecID == nil || *d.SpecID != "absent")) {
			t.Errorf("reference diagnostic=%+v", d)
		}
	}
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74
func TestAnnotationFlowCLI(t *testing.T) {
	root, cases := flowCLICases(t)
	for _, c := range cases {
		t.Run(fmt.Sprintf("spec-check/AC-%d/%s", c.AC, c.Name), func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join(root, c.Source))
			if err != nil {
				t.Fatal(err)
			}
			dir := flowWorkspace(t, c.File, string(source))
			for i := range c.Diagnostics {
				c.Diagnostics[i].TargetPair = strings.Join(c.TargetPair, "/")
			}
			for _, format := range []string{"text", "json"} {
				t.Run(format, func(t *testing.T) { flowCheckCLI(t, dir, c.File, c.Diagnostics, 0, false, format) })
			}
		})
	}
}

// @ac AC-75
func TestAnnotationFlowPublicGates(t *testing.T) {
	root, cases := flowCLICases(t)
	byName := map[string]flowCLICase{}
	for _, c := range cases {
		byName[c.Name] = c
	}
	for _, name := range []string{"ts_registration_shortcircuit_false", "py_registration_nested", "go_body_defer-three", "ts_body_empty", "py_body_empty"} {
		c, ok := byName[name]
		if !ok {
			t.Fatalf("missing gate source %s", name)
		}
		raw, err := os.ReadFile(filepath.Join(root, c.Source))
		if err != nil {
			t.Fatal(err)
		}
		source := strings.Replace(string(raw), "@ac AC-01", "@ac AC-01 AC-01", 1)
		line := 0
		for i, s := range strings.Split(source, "\n") {
			if strings.Contains(s, "@ac AC-01 AC-01") {
				line = i + 1
				break
			}
		}
		if line == 0 {
			t.Fatal("duplicate AC line missing")
		}
		for _, manual := range []bool{false, true} {
			for _, mode := range []string{"threshold", "zero-tolerance", "annotation"} {
				for _, strict := range []bool{false, true} {
					for _, format := range []string{"text", "json"} {
						t.Run(fmt.Sprintf("spec-check/AC-75/%s/manual=%t/%s/strict=%t/%s", name, manual, mode, strict, format), func(t *testing.T) {
							text := source
							if manual {
								prefix := "//"
								if strings.HasSuffix(c.File, ".py") {
									prefix = "#"
								}
								text += "\n" + prefix + " @reachable manual\n"
							}
							dir := flowWorkspace(t, c.File, text)
							writeManifestWithStrictness(t, dir, mode)
							var want []flowCLIDiagnostic
							exit := 0
							definite := strings.HasSuffix(name, "_empty")
							if !manual && (!definite || mode != "annotation") {
								kind, severity := "unreachable_annotation_unknown", "warning"
								if definite {
									kind = "unreachable_annotation"
									if mode == "zero-tolerance" || strict {
										severity = "error"
										exit = 1
									}
								}
								want = []flowCLIDiagnostic{{Kind: kind, Severity: severity, Line: line, TargetPair: strings.Join(c.TargetPair, "/")}, {Kind: kind, Severity: severity, Line: line, TargetPair: strings.Join(c.TargetPair, "/")}}
							}
							flowCheckCLI(t, dir, c.File, want, exit, strict, format)
						})
					}
				}
			}
		}
	}
	// The TS reference control is normative; Python and Go are additional controls.
	for _, language := range []string{"ts", "py", "go"} {
		for _, mode := range []string{"threshold", "zero-tolerance", "annotation"} {
			for _, strict := range []bool{false, true} {
				for _, format := range []string{"text", "json"} {
					t.Run(fmt.Sprintf("spec-check/AC-75/reference-%s/%s/strict=%t/%s", language, mode, strict, format), func(t *testing.T) {
						file, source, line := "fixture.test.ts", "// @spec absent\n// @ac AC-01\ntest('neutral',()=>{});\n// @reachable manual\n", 1
						if language == "py" {
							file = "fixture_test.py"
							source = "# @spec absent\n# @ac AC-01\ndef test_neutral():\n    pass\n# @reachable manual\n"
						}
						if language == "go" {
							file = "fixture_test.go"
							source = "package fixture\nimport \"testing\"\n// @spec absent\n// @ac AC-01\nfunc TestExample(t *testing.T){}\n// @reachable manual\n"
							line = 3
						}
						dir := flowWorkspace(t, file, source)
						writeManifestWithStrictness(t, dir, mode)
						flowCheckCLI(t, dir, file, []flowCLIDiagnostic{{Kind: "unknown_spec_ref", Severity: "error", Line: line}}, 1, strict, format)
					})
				}
			}
		}
	}
}
