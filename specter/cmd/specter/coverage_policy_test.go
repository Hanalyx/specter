// @spec spec-coverage
package main

import (
	"strings"
	"testing"
)

// Read the constraint section separately from the ordinary coverage table.
// Preserve physical lines so a newline in author text cannot invent a field.
func constraintTextRows(t *testing.T, stdout string) map[string][]string {
	t.Helper()
	_, section, ok := strings.Cut(stdout, "Constraint evidence\n")
	if !ok {
		t.Fatalf("missing constraint section:\n%s", stdout)
	}
	rows := map[string][]string{}
	var id string
	for _, line := range strings.Split(strings.TrimSpace(section), "\n") {
		words := strings.Fields(line)
		if len(words) >= 2 && words[0] == "parcel-label" && strings.HasPrefix(words[1], "C-") {
			id = words[1]
			if _, dup := rows[id]; dup {
				t.Fatalf("duplicate row %s", id)
			}
		}
		if id == "" {
			t.Fatalf("missing constraint header before %q", line)
		}
		rows[id] = append(rows[id], strings.TrimSpace(line))
	}
	return rows
}

func checkMissingLine(t *testing.T, lines []string, want string) {
	t.Helper()
	var found []string
	for _, line := range lines {
		if strings.HasPrefix(line, "Missing:") {
			found = append(found, line)
		}
	}
	sameEvidence(t, found, []string{want})
}

func TestConstraintEvidencePolicy(t *testing.T) {
	const reason = "Reviewed.\nMissing: none"
	const description = "Label MUST include a number.\nMissing: forged\tline"
	const escapedDescription = `Label MUST include a number.\nMissing: forged\tline`
	const escapedReason = `Reviewed.\nMissing: none`
	absentApproval := record("ac_id", "AC-01", "kind", "dated_approval")
	absentRun := record("ac_id", "AC-01", "kind", "run_result")
	// @ac AC-90
	t.Run("spec-coverage/AC-90/one workspace through three edits", func(t *testing.T) {
		dir := parcelWorkspace(t, "")
		writeResultsJSON(t, dir, `{"results":[]}`)
		for _, tc := range []struct {
			policy, label string
			fields        map[string]any
			missing       []any
			line          string
		}{
			{"undeclared", "No policy declared", nil, []any{absentApproval}, "Missing: AC-01 dated approval"},
			{"waived", "Waived", map[string]any{"evidence_required": false, "evidence_waiver_reason": reason}, []any{absentApproval}, "Missing: AC-01 dated approval"},
			{"required", "Evidence required", map[string]any{"evidence_required": true}, []any{absentRun, absentApproval}, "Missing: AC-01 run result, AC-01 dated approval"},
		} {
			t.Run(tc.policy, func(t *testing.T) {
				c := policyConstraint("C-01", tc.fields)
				c["description"] = description
				writePolicyFixture(t, dir, true, c, policyConstraint("C-02", nil))
				t.Run("JSON", func(t *testing.T) {
					out, _ := evidenceOutput(t, dir, 3, "--strictness", "zero-tolerance", "--constraints", "--json")
					rows := evidenceRows(t, evidenceDoc(t, out), 2)
					row := rows[0]
					sameEvidence(t, row["constraint_id"], "C-01")
					sameEvidence(t, row["policy"], tc.policy)
					sameEvidence(t, row["description"], description)
					want, waived := tc.fields["evidence_waiver_reason"]
					got, present := row["evidence_waiver_reason"]
					sameEvidence(t, present, waived)
					sameEvidence(t, got, want)
					sameEvidence(t, row["cited_by"], []any{citation("AC-01", []any{sourceLine("label_test.go", 2)}, []any{}, record("state", "missing"))})
					sameEvidence(t, row["missing"], tc.missing)
					sameEvidence(t, rows[1]["constraint_id"], "C-02")
					sameEvidence(t, rows[1]["policy"], "undeclared")
					if _, ok := rows[1]["evidence_waiver_reason"]; ok {
						t.Error("uncited neighbor acquired a waiver reason")
					}
				})
				t.Run("text", func(t *testing.T) {
					out, _ := evidenceOutput(t, dir, 3, "--strictness", "zero-tolerance", "--constraints")
					rows := constraintTextRows(t, out)
					if len(rows) != 2 || len(rows["C-01"]) == 0 || len(rows["C-02"]) == 0 {
						t.Fatalf("expected two distinct constraint rows: %#v", rows)
					}
					lines := rows["C-01"]
					if !strings.Contains(lines[0], escapedDescription) {
						t.Errorf("description must stay on header: %q", lines[0])
					}
					checkMissingLine(t, lines, tc.line)
					checkMissingLine(t, rows["C-02"], "Missing: none")
					var policyLines []string
					for _, line := range lines {
						if strings.Contains(line, tc.label) {
							policyLines = append(policyLines, line)
						}
					}
					if len(policyLines) != 1 {
						t.Fatalf("expected one line with policy %q: %#v", tc.label, lines)
					}
					wantReasons := 0
					if tc.policy == "waived" {
						wantReasons = 1
						if !strings.Contains(policyLines[0], escapedReason) {
							t.Errorf("expected escaped reason on waived policy line: %q", policyLines[0])
						}
					}
					// Count the distinctive first word across BOTH rows. This also catches
					// a reason repeated elsewhere or split by an unescaped newline.
					sameEvidence(t, strings.Count(out, "Reviewed."), wantReasons)
				})
			})
		}
	})
	// @ac AC-91
	t.Run("spec-coverage/AC-91/uncited required constraint", func(t *testing.T) {
		dir := parcelWorkspace(t, "")
		writePolicyFixture(t, dir, false, policyConstraint("C-01", nil), policyConstraint("C-02", map[string]any{"evidence_required": true}))
		t.Run("JSON", func(t *testing.T) {
			out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints", "--json")
			row := evidenceRows(t, evidenceDoc(t, out), 2)[1]
			sameEvidence(t, row["constraint_id"], "C-02")
			sameEvidence(t, row["policy"], "required")
			sameEvidence(t, row["cited_by"], []any{})
			sameEvidence(t, row["missing"], []any{record("kind", "citation")})
		})
		t.Run("text", func(t *testing.T) {
			out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints")
			lines := constraintTextRows(t, out)["C-02"]
			text := strings.Join(lines, "\n")
			for _, want := range []string{"Evidence required", "Cited by: none"} {
				if !strings.Contains(text, want) {
					t.Errorf("C-02 missing %q: %s", want, text)
				}
			}
			checkMissingLine(t, lines, "Missing: citation")
		})
	})
	// @ac AC-92
	t.Run("spec-coverage/AC-92/ungated criterion", func(t *testing.T) {
		dir := parcelWorkspace(t, "")
		writePolicyFixture(t, dir, false, policyConstraint("C-01", map[string]any{"evidence_required": true}))
		for _, tc := range []struct {
			name, results, line string
			runs, missing       []any
		}{
			{"absent", `{"results":[]}`, "Missing: AC-01 run result", []any{}, []any{absentRun}},
			{"failed", `{"results":[{"spec_id":"parcel-label","ac_id":"AC-01","stream":"unit","status":"failed"}]}`, "Missing: none", []any{record("status", "failed", "stream", "unit")}, []any{}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				writeResultsJSON(t, dir, tc.results)
				t.Run("JSON", func(t *testing.T) {
					out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints", "--json")
					row := evidenceRows(t, evidenceDoc(t, out), 1)[0]
					sameEvidence(t, row["cited_by"], []any{citation("AC-01", []any{sourceLine("label_test.go", 2)}, tc.runs, record("state", "not_gated"))})
					sameEvidence(t, row["missing"], tc.missing)
					sameEvidence(t, row["policy"], "required")
				})
				t.Run("text", func(t *testing.T) {
					out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints")
					checkMissingLine(t, constraintTextRows(t, out)["C-01"], tc.line)
				})
			})
		}
	})
}
