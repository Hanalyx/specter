// @spec spec-check
package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// @ac AC-92
func TestScopedStructuralReport(t *testing.T) {
	t.Run("spec-check/AC-92/check describes the selected requirement and actual work", func(t *testing.T) {
		body := strings.Replace(bareCriterionSpec("alpha", 1), "  acceptance_criteria:", "    - id: C-02\n      description: Second constraint.\n  acceptance_criteria:", 1)
		body = strings.Replace(body, "handles it correctly", `The value is present.\nNext line.\u001b[0m`, 1)
		body = strings.Replace(body, `["C-01"]`, `[C-02, C-01]`, 1) + "      expected_output: {value: 3}\n    - id: AC-02\n      description: Vague sibling.\n      references_constraints: [C-01]\n"
		body += "    - id: AC-03\n      description: No citations.\n"
		dir := concreteWorkspace(t, body)
		writeRawFile(t, dir, "cmd/child/other_test.go", "package child\n")
		sub := filepath.Join(dir, "cmd", "child")
		type source struct {
			File string
			Line int
		}
		type target struct {
			Description string
			Source      source
			References  []string `json:"references_constraints"`
		}
		type structural struct {
			Status      string
			Lookup      string `json:"target_lookup"`
			Resolve     string `json:"dependency_resolution"`
			Findings    *int
			Annotations bool `json:"annotation_scan"`
			Concrete    bool `json:"concrete_check"`
		}
		report := func(args []string, exit int, want *target, status, lookup, resolve string, findings int, annotations, concrete bool, lines ...string) {
			t.Helper()
			cmd := append([]string{"check"}, args...)
			out, stderr, code := runCLISplit(t, sub, cmd...)
			if code != exit || strings.ContainsAny(out, "\x1b\r") {
				t.Errorf("%v exit %d; stdout %q stderr %q", cmd, code, out, stderr)
			}
			for _, line := range lines {
				if !strings.Contains(out, line) {
					t.Errorf("%v missing %q in %q", cmd, line, out)
				}
			}
			if !strings.Contains(out, "Test execution 0 tests run by this command") {
				t.Errorf("missing evidence boundary in %q", out)
			}
			if status == "not_run" && (strings.Contains(out, "Structural check PASS") || strings.Contains(out, "Optional checks")) {
				t.Errorf("unfinished checks in %q", out)
			}
			out, stderr, code = runCLISplit(t, sub, append(cmd, "--json")...)
			var doc struct {
				Scope      string
				Target     *target
				Structural *structural `json:"structural_check"`
				Execution  *struct {
					TestsRun *int `json:"tests_run"`
				} `json:"test_execution"`
			}
			if err := json.Unmarshal([]byte(out), &doc); err != nil {
				t.Fatal(err)
			}
			if code != exit || doc.Scope != args[0] || doc.Execution == nil || doc.Execution.TestsRun == nil || *doc.Execution.TestsRun != 0 {
				t.Errorf("incomplete result: %q (%q)", out, stderr)
			}
			if !reflect.DeepEqual(doc.Target, want) {
				t.Errorf("wrong target in %s", out)
			}
			s := doc.Structural
			expected := structural{Status: status, Lookup: lookup, Resolve: resolve, Annotations: annotations, Concrete: concrete}
			if findings >= 0 {
				expected.Findings = &findings
			}
			if !reflect.DeepEqual(s, &expected) {
				t.Errorf("wrong structural report: %s", out)
			}
		}
		ac := &target{"The value is present.\nNext line.\x1b[0m", source{"s.spec.yaml", 14}, []string{"C-02", "C-01"}}
		report([]string{"alpha:AC-01"}, 0, ac, "pass", "found", "resolved", 0, false, false,
			"alpha:AC-01\n", `The value is present.\nNext line.\x1b[0m`, "Defined in s.spec.yaml:14 · cites C-02, C-01\n\nStructural check PASS · target found, dependencies resolved, 0 findings")
		report([]string{"alpha", "--test"}, 0, &target{"concreteness fixture.", source{"s.spec.yaml", 2}, nil}, "pass", "found", "resolved", 0, true, false, "concreteness fixture.", "Defined in s.spec.yaml:2", "Optional checks", "annotation scan")
		report([]string{"alpha:AC-02", "--test", "--concrete"}, 1, &target{"Vague sibling.", source{"s.spec.yaml", 18}, []string{"C-01"}}, "fail", "found", "resolved", 1, true, true, "Structural check FAIL", "1 finding", "annotation scan", "concrete", "vague_criterion")
		report([]string{"alpha:AC-03"}, 0, &target{"No citations.", source{"s.spec.yaml", 21}, []string{}}, "pass", "found", "resolved", 0, false, false, "Defined in s.spec.yaml:21 · cites none")
		writeRawFile(t, dir, "s.spec.yaml", strings.Replace(body, "tier: 1", "tier: 2", 1))
		report([]string{"alpha:AC-02", "--concrete"}, 0, &target{"Vague sibling.", source{"s.spec.yaml", 18}, []string{"C-01"}}, "pass", "found", "resolved", 1, false, true, "Structural check PASS · target found, dependencies resolved, 1 finding")
		report([]string{"absent", "--test", "--concrete"}, 1, nil, "not_run", "not_found", "not_run", -1, false, false, "Structural check NOT RUN")
		writeRawFile(t, dir, "s.spec.yaml", body+"  depends_on:\n    - spec_id: absent\n      relationship: requires\n")
		report([]string{"alpha:AC-01", "--test"}, 1, ac, "not_run", "found", "failed", -1, false, false, "target found", "Structural check NOT RUN")
		out, _, _ := runCLISplit(t, sub, "check", "--json")
		for _, field := range []string{"target", "structural_check", "test_execution"} {
			if strings.Contains(out, `"`+field+`"`) {
				t.Errorf("unscoped output contains new field %s", field)
			}
		}
	})
}
