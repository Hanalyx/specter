package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func boundsSpec(rule, example string) string {
	b := minimalValidSpec("demo", 2)
	b = strings.Replace(b, "enforcement: error", "enforcement: error\n      comparison: {type: integer, target: {source: expected_output, key: y}, "+rule+"}", 1)
	return strings.Replace(b, "priority: high", "priority: high\n      "+example, 1)
}

// @spec spec-parse
// @ac AC-30
func TestParseComparison(t *testing.T) {
	t.Run("spec-parse/AC-30/integer declaration", func(t *testing.T) {
		for _, tc := range []struct {
			rule string
			ok   bool
		}{
			{"maximum: 20.0000000000000001", false}, {"minimum: 1e-10000000", false}, {"maximum: 9223372036854775808.0", false}, {"maximum: -9223372036854775809.0", false}, {"minimum: -9223372036854775808.0", true}, {"maximum: 9223372036854775807.0", true},
			{"maximum: 20", true}, {"minimum: -1, maximum: 20.0", true}, {"minimum: 0", true},
			{"minimum: 2, maximum: 1", false}, {"applies_to: success", false}, {"maximum: '20'", false}, {"maximum: 20.5", false}, {"maximum: 20, applies_to: maybe", false}, {"maximum: 20, extra: 1", false},
		} {
			s := boundsSpec(tc.rule, "outcome: success")
			dir := writeCheckParityWorkspace(t, "demo", s)
			out, err, code := runCLISplit(t, dir, "parse", "--json")
			if (code == 0) != tc.ok || !json.Valid([]byte(out)) || tc.ok && !strings.Contains(out, `"comparison":`) {
				t.Errorf("%s: exit %d: %s %s", tc.rule, code, err, out)
			}
		}
		duplicate := strings.Replace(boundsSpec("maximum: 20", "expected_output: {y: 22}"), "  acceptance_criteria:", "    - {id: C-01, description: duplicate}\n  acceptance_criteria:", 1)
		if out, code := runCLI(t, writeCheckParityWorkspace(t, "demo", duplicate), "parse"); code != 1 || !strings.Contains(out, "ambiguous") {
			t.Errorf("duplicate: %s", out)
		}
		for _, to := range []string{"key: ' '", "key: y, extra: a", "key: y, nested: true"} {
			dir := writeCheckParityWorkspace(t, "demo", strings.Replace(boundsSpec("maximum: 20", "outcome: success"), "key: y", to, 1))
			if _, code := runCLI(t, dir, "parse"); code != 1 {
				t.Errorf("accepted %s", to)
			}
		}
	})
}

// @spec spec-check
// @ac AC-98
func TestCheckComparison(t *testing.T) {
	t.Run("spec-check/AC-98/outcomes and bounds", func(t *testing.T) {
		for _, tc := range []struct {
			example, status string
			exit            int
		}{
			{"y: 20.0000000000000001", "unevaluable", 1}, {"y: 1e-10000000", "unevaluable", 1}, {"y: 200e-1", "satisfied", 0},
			{"y: 20", "satisfied", 0}, {"y: 20.0", "satisfied", 0}, {"y: 22", "violated", 1}, {"y: 0", "violated", 1}, {"y: 1", "satisfied", 0}, {"y: '20'", "unevaluable", 1}, {"y: 20.5", "unevaluable", 1}, {"yy: 20", "unevaluable", 1}, {"y: null", "unevaluable", 1}, {"y: false", "unevaluable", 1}, {"y: [20]", "unevaluable", 1},
		} {
			dir := writeCheckParityWorkspace(t, "demo", boundsSpec("minimum: 1, maximum: 20", "outcome: rejection\n      expected_output: {"+tc.example+"}"))
			out, err, exit := runCLISplit(t, dir, "check", "--strict", "--json")
			if exit != tc.exit || !strings.Contains(out, `"status": "`+tc.status+`"`) || !json.Valid([]byte(out)) {
				t.Errorf("%s exit %d: %s %s", tc.example, exit, out, err)
			}
		}
		for _, tc := range []struct{ bound, value, status string }{
			{"9007199254740992", "9007199254740993.0", "violated"},
			{"9007199254740993.0", "9007199254740993", "satisfied"},
			{"9.007199254740993e15", "9.007199254740993e15", "satisfied"},
			{"20", "20.0000000000000001", "unevaluable"},
		} {
			spec := boundsSpec("minimum: &edge "+tc.bound+", maximum: *edge", "inputs: {sample: &val "+tc.value+"}\n      expected_output: {y: *val}")
			out, _, _ := runCLISplit(t, writeCheckParityWorkspace(t, "demo", spec), "check", "--json")
			if !strings.Contains(out, `"status": "`+tc.status+`"`) || !strings.Contains(out, `"value": `+tc.value) {
				t.Errorf("mismatched %v: %s", tc, out)
			}
		}
		for _, outcome := range []string{"success", "rejection", ""} {
			spec := boundsSpec("minimum: 400, maximum: 400, applies_to: rejection", "inputs: {y: 400}")
			spec = strings.Replace(spec, "source: expected_output", "source: inputs", 1)
			if outcome != "" {
				spec += "      outcome: " + outcome + "\n"
			}
			dir := writeCheckParityWorkspace(t, "demo", spec)
			for _, scope := range []string{"", "demo", "demo:AC-01"} {
				args := []string{"check", "--json"}
				if scope != "" {
					args = append(args, scope)
				}
				out, _, code := runCLISplit(t, dir, args...)
				gap := outcome == "success" && scope != "demo:AC-01"
				status := map[string]string{"success": "inapplicable", "rejection": "satisfied", "": "unevaluable"}[outcome]
				if !strings.Contains(out, `"status": "`+status+`"`) || strings.Contains(out, "no_applicable_examples") != gap || (code == 1) != (gap || outcome == "") {
					t.Errorf("outcome=%q scope=%s exit %d: %s", outcome, scope, code, out)
				}
			}
		}
		unlinked := strings.Replace(boundsSpec("maximum: 20", "outcome: success"), `references_constraints: ["C-01"]`, "references_constraints: []", 1)
		dir := writeCheckParityWorkspace(t, "demo", unlinked)
		if out, code := runCLI(t, dir, "check"); code != 1 || strings.Count(out, "no_applicable_examples") != 1 {
			t.Errorf("uncited: %s", out)
		}
	})
}

// @spec spec-sync
// @ac AC-37
func TestSyncComparison(t *testing.T) {
	t.Run("spec-sync/AC-37/scopes", func(t *testing.T) {
		for _, y := range []int{20, 22} {
			spec := boundsSpec("maximum: 20, applies_to: success", fmt.Sprintf("outcome: success\n      expected_output: {y: %d}", y))
			dir := writeCheckParityWorkspace(t, "demo", spec)
			for _, scope := range []string{"", "demo", "demo:AC-01"} {
				var reference map[string]any
				for _, verb := range []string{"check", "sync"} {
					args := []string{verb}
					if scope != "" {
						args = append(args, scope)
					}
					plain, stderr, code := runCLISplit(t, dir, args...)
					body, _, jsonCode := runCLISplit(t, dir, append(args, "--json")...)
					var doc struct {
						Diagnostics []map[string]any `json:"diagnostics"`
					}
					if json.Unmarshal([]byte(body), &doc) != nil || len(doc.Diagnostics) != 1 || code != jsonCode {
						t.Errorf("%v %d/%d: %s %s %s", args, code, jsonCode, body, plain, stderr)
						continue
					}
					d := doc.Diagnostics[0]
					status := "satisfied"
					if y == 22 {
						status = "violated"
					}
					if d["status"] != status || d["ac_id"] != "AC-01" || d["constraint_id"] != "C-01" || d["spec_id"] != "demo" || d["line"] == nil || d["constraint_line"] == nil || !strings.Contains(plain, fmt.Sprint(d["message"])) || !strings.Contains(plain, "expected_output.y") || !strings.Contains(plain, fmt.Sprint(y)) {
						t.Errorf("missing comparison evidence %s %s", plain, body)
					}
					if y == 22 && code != 1 || y == 20 && verb == "check" && code != 0 || y == 20 && verb == "sync" && code == 0 {
						t.Errorf("unexpected exit %d: %s", code, body)
					}
					if reference != nil && fmt.Sprint(reference) != fmt.Sprint(d) {
						t.Errorf("scope %s check/sync differ", scope)
					}
					reference = d
				}
			}
		}
	})
}
