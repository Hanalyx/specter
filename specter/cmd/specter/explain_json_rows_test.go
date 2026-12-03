// @spec spec-explain
package main

import (
	"fmt"
	"strings"
	"testing"
)

func explainRowDoc(t *testing.T, dir, target string) map[string]any {
	t.Helper()
	out, err, code := runCLISplit(t, dir, "explain", "--json", target)
	if code != 0 {
		t.Fatalf("explain --json %s exited %d: %s", target, code, err)
	}
	if strings.Contains(err, "run 'specter ingest' first") {
		t.Errorf("remediation hint printed on stderr: %s", err)
	}
	doc := evidenceDoc(t, out)
	sameEvidence(t, doc["spec_id"], "parcel")
	return doc
}

// @ac AC-17
func TestExplainJSONMeasuredRows(t *testing.T) {
	t.Run("spec-explain/AC-17", func(t *testing.T) {
		dir := rowWorkspace(t, "AC-02", "AC-01")
		writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-01", "AC-02"})
		for _, tc := range []struct {
			result, status string
			code           int
		}{{"failed", "uncovered", 1}, {"passed", "covered", 0}} {
			t.Run(tc.result, func(t *testing.T) {
				writeResultsJSON(t, dir, fmt.Sprintf(`{"results":[{"spec_id":"parcel","ac_id":"AC-02","stream":"unit","status":"passed"},{"spec_id":"parcel","ac_id":"AC-02","stream":"integration","status":%q},{"spec_id":"parcel","ac_id":"AC-01","stream":"unit","status":"passed"}]}`, tc.result))
				out, _ := evidenceOutput(t, dir, tc.code, "--json")
				entry := jsonObjects(t, evidenceDoc(t, out), "entries", 1)[0]
				for _, target := range []string{"parcel", "parcel:AC-02"} {
					t.Run(target, func(t *testing.T) {
						surfaceRun(t, dir, 0, "explain", target)
						doc := explainRowDoc(t, dir, target)
						if _, ok := doc["hint"]; ok {
							t.Error("measured lookup includes hint")
						}
						wanted := []map[string]any{wantRow("AC-02", tc.status, tc.result, "parcel_test.go"), wantRow("AC-01", "covered", "passed", "parcel_test.go")}
						coveredRows := checkRows(t, entry, wanted...)
						if target != "parcel" {
							wanted = wanted[:1]
							coveredRows = coveredRows[:1]
						}
						sameEvidence(t, checkRows(t, doc, wanted...), coveredRows)
					})
				}
			})
		}
	})
}

// @ac AC-18
func TestExplainJSONMissingResults(t *testing.T) {
	t.Run("spec-explain/AC-18", func(t *testing.T) {
		for _, block := range []bool{false, true} {
			t.Run(fmt.Sprintf("block=%t", block), func(t *testing.T) {
				dir := rowWorkspace(t, "AC-01")
				writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-01"})
				hint := needResults + ", or set settings.strictness: annotation in specter.yaml for structural coverage"
				if block {
					writeManifestWithAnnotation(t, dir, true)
					hint = needResults
				}
				out, _ := evidenceOutput(t, dir, 1, "--json")
				stop := evidenceDoc(t, out)
				sameEvidence(t, stop["entries"], []any{})
				reason, ok := stop["stop_reason"].(map[string]any)
				if !ok {
					t.Fatalf("missing coverage stop_reason: %#v", stop)
				}
				sameEvidence(t, reason["kind"], "unmet_precondition")
				for _, target := range []string{"parcel", "parcel:AC-01"} {
					t.Run(target, func(t *testing.T) {
						doc := explainRowDoc(t, dir, target)
						sameEvidence(t, doc["hint"], hint)
						checkRows(t, doc, wantRow("AC-01", "no_results", nil, "parcel_test.go"))
					})
				}
			})
		}
	})
}

// @ac AC-19
func TestExplainJSONFailedLookup(t *testing.T) {
	t.Run("spec-explain/AC-19", func(t *testing.T) {
		dir := rowWorkspace(t, "AC-01")
		writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-01"})
		surfaceResults(t, dir, "passed")
		for _, tc := range []struct {
			target string
			names  []string
		}{{"absent", []string{"absent"}}, {"parcel:AC-99", []string{"AC-99", "parcel"}}} {
			t.Run(tc.target, func(t *testing.T) {
				_, textErr, textCode := runCLISplit(t, dir, "explain", tc.target)
				sameEvidence(t, textCode, 1)
				for _, name := range tc.names {
					if !strings.Contains(textErr, name) {
						t.Fatalf("text lookup did not reach %s: %s", name, textErr)
					}
				}
				out, _, code := runCLISplit(t, dir, "explain", "--json", tc.target)
				sameEvidence(t, code, textCode)
				doc := evidenceDoc(t, out)
				if _, ok := doc["criteria"]; ok {
					t.Error("refused lookup has criteria")
				}
				sameEvidence(t, doc["entries"], []any{})
				sameEvidence(t, doc["summary"], map[string]any{"total_specs": 0.0, "fully_covered": 0.0, "partially_covered": 0.0, "uncovered": 0.0, "passing": 0.0, "failing": 0.0})
				reason, ok := doc["stop_reason"].(map[string]any)
				if !ok || len(reason) != 2 {
					t.Fatalf("want stop_reason with kind and message, got %#v", reason)
				}
				sameEvidence(t, reason["kind"], "unknown_scope")
				msg, _ := reason["message"].(string)
				for _, name := range tc.names {
					if !strings.Contains(msg, name) {
						t.Errorf("stop message %q omits %s", msg, name)
					}
				}
			})
		}
		t.Run("missing evidence is a different stop", func(t *testing.T) {
			surfaceRemove(t, dir, resultsPath)
			out, _ := evidenceOutput(t, dir, 1, "--json")
			reason, ok := evidenceDoc(t, out)["stop_reason"].(map[string]any)
			if !ok {
				t.Fatalf("missing coverage stop_reason: %s", out)
			}
			sameEvidence(t, reason["kind"], "unmet_precondition")
		})
	})
}

// @ac AC-20
func TestExplainJSONManifestWarning(t *testing.T) {
	t.Run("spec-explain/AC-20", func(t *testing.T) {
		dir := rowWorkspace(t, "AC-01")
		writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-01"})
		surfaceResults(t, dir, "passed")
		writeManifest(t, dir, "settings: [\n")
		var baseline string
		for _, target := range []string{"parcel", "parcel:AC-01"} {
			t.Run(target, func(t *testing.T) {
				_, warning, code := runCLISplit(t, dir, "explain", target)
				sameEvidence(t, code, 0)
				sameEvidence(t, strings.Count(warning, "warn:"), 1)
				sameEvidence(t, strings.Count(warning, "the manifest was ignored; default settings are in effect"), 1)
				if baseline == "" {
					baseline = warning
				}
				sameEvidence(t, warning, baseline)
				out, err, code := runCLISplit(t, dir, "explain", "--json", target)
				if code != 0 {
					t.Fatalf("explain --json %s exited %d: %s", target, code, err)
				}
				sameEvidence(t, err, baseline)
				doc := evidenceDoc(t, out)
				sameEvidence(t, doc["spec_id"], "parcel")
				checkRows(t, doc, wantRow("AC-01", "covered", "passed", "parcel_test.go"))
			})
		}
	})
}

// @ac AC-21
func TestExplainManifestTestSelection(t *testing.T) {
	for _, tc := range []struct {
		name, annotated, selected, fraction string
	}{
		{"glob includes annotations", parcelPythonTest, parcelPythonTest, "100% (3/3 ACs)"},
		{"glob excludes annotations", parcelGoTest, "", "0% (0/3 ACs)"},
	} {
		t.Run("spec-explain/AC-21/"+tc.name, func(t *testing.T) {
			dir := selectionWorkspace(t, tc.annotated)
			rows := selectionRows(t, dir, tc.selected)
			card := surfaceRun(t, dir, 0, "explain", "parcel")
			oneLine(t, card, "  Tier: 2    Coverage: "+tc.fraction)
			sameEvidence(t, jsonObjects(t, explainRowDoc(t, dir, "parcel"), "criteria", 3), rows)
			sameEvidence(t, jsonObjects(t, explainRowDoc(t, dir, "parcel:AC-01"), "criteria", 1), rows[:1])
		})
	}
}
