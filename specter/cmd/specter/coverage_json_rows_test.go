// @spec spec-coverage
package main

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Keep the real CLI workspace and vary declaration order independently of IDs.
func rowWorkspace(t *testing.T, ids ...string) string {
	t.Helper()
	dir := t.TempDir()
	writeManifest(t, dir, "system: {name: parcel}\nsettings:\n  specs_dir: specs\n  strictness: threshold\n  coverage: {tier2: 100}\n")
	var criteria []acFixture
	for _, id := range ids {
		criteria = append(criteria, citingAC(id, "C-01"))
	}
	s := checkParitySpecYAML("parcel", "approved", 2, []constraintFixture{{id: "C-01", desc: "MUST return a parcel label", ctype: "technical"}}, criteria)
	writeSpec(t, dir, "parcel.spec.yaml", s)
	return dir
}

func rowFields(t *testing.T, got map[string]any, want map[string]any) {
	t.Helper()
	for key, value := range want {
		actual, ok := got[key]
		if !ok || !reflect.DeepEqual(actual, value) {
			t.Errorf("field %s present=%t got %#v, want %#v", key, ok, actual, value)
		}
	}
}

func jsonObjects(t *testing.T, doc map[string]any, key string, count int) []map[string]any {
	t.Helper()
	a, ok := doc[key].([]any)
	if !ok || len(a) != count {
		t.Fatalf("%s = %#v, want array of %d objects", key, doc[key], count)
	}
	rows := make([]map[string]any, count)
	for i, v := range a {
		rows[i], ok = v.(map[string]any)
		if !ok {
			t.Fatalf("%s[%d] = %#v, want object", key, i, v)
		}
	}
	return rows
}

func wantRow(id, status string, result any, files ...string) map[string]any {
	paths := make([]any, len(files))
	for i, p := range files {
		paths[i] = p
	}
	return map[string]any{"ac_id": id, "status": status, "result_status": result, "files": paths}
}

func checkRows(t *testing.T, doc map[string]any, want ...map[string]any) []map[string]any {
	t.Helper()
	rows := jsonObjects(t, doc, "criteria", len(want))
	for i, expected := range want {
		rowFields(t, rows[i], expected)
	}
	return rows
}

// @ac AC-99
func TestCoverageJSONMergedRows(t *testing.T) {
	t.Run("spec-coverage/AC-99", func(t *testing.T) {
		dir := rowWorkspace(t, "AC-03", "AC-01", "AC-02")
		writeManifestWithStrictness(t, dir, "zero-tolerance")
		path := filepath.Join(dir, parcelSpecPath)
		old := surfaceRead(t, path)
		writeRawFile(t, dir, parcelSpecPath, strings.Replace(old, "    - id: AC-01\n", "    - id: AC-01\n      approval_gate: true\n", 1))
		writeAnnotatedTestFile(t, dir, "z_test.go", "parcel", []string{"AC-03"})
		writeAnnotatedTestFile(t, dir, "a_test.go", "parcel", []string{"AC-03", "AC-03", "AC-01", "AC-02"})
		records := []string{
			`{"spec_id":"parcel","ac_id":"AC-03","stream":"unit","status":"passed"}`,
			`{"spec_id":"parcel","ac_id":"AC-03","stream":"integration","status":"failed"}`,
			`{"spec_id":"parcel","ac_id":"AC-01","stream":"unit","status":"passed"}`,
		}
		var first string
		for i := 0; i < 3; i++ {
			if i == 2 {
				slices.Reverse(records)
			}
			writeResultsJSON(t, dir, fmt.Sprintf(`{"results":[%s]}`, strings.Join(records, ",")))
			out, _ := evidenceOutput(t, dir, 2, "--json")
			if i == 0 {
				first = out
			} else {
				sameEvidence(t, out, first)
			}
		}
		entry := jsonObjects(t, evidenceDoc(t, first), "entries", 1)[0]
		rowFields(t, entry, map[string]any{"covered_acs": []any{}, "uncovered_acs": []any{"AC-03", "AC-01", "AC-02"}, "no_test_acs": []any{}})
		checkRows(t, entry, wantRow("AC-03", "uncovered", "failed", "a_test.go", "z_test.go"), wantRow("AC-01", "uncovered", "passed", "a_test.go"), wantRow("AC-02", "uncovered", nil, "a_test.go"))
	})
}

// @ac AC-100
func TestCoverageJSONPolicyRows(t *testing.T) {
	t.Run("spec-coverage/AC-100", func(t *testing.T) {
		for _, tc := range []struct{ policy, status, label string }{{"no-block", "uncovered", "UNCOVERED"}, {"block", "no_test", "NO TEST"}} {
			t.Run(tc.policy, func(t *testing.T) {
				dir := rowWorkspace(t, "AC-01", "AC-02")
				if tc.policy == "block" {
					writeManifestWithAnnotation(t, dir, true)
				}
				writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-01"})
				surfaceResults(t, dir, "passed")
				checkCard(t, surfaceRun(t, dir, 0, "explain", "parcel"), []string{"COVERED", tc.label}, nil)
				out, _ := evidenceOutput(t, dir, 1, "--json")
				entry := jsonObjects(t, evidenceDoc(t, out), "entries", 1)[0]
				rowFields(t, entry, map[string]any{"covered_acs": []any{"AC-01"}, "uncovered_acs": []any{"AC-02"}, "no_test_acs": []any{"AC-02"}})
				want := []map[string]any{wantRow("AC-01", "covered", "passed", "parcel_test.go"), wantRow("AC-02", tc.status, nil)}
				t.Run("coverage", func(t *testing.T) { checkRows(t, entry, want...) })
				t.Run("explain", func(t *testing.T) {
					doc := evidenceDoc(t, surfaceRun(t, dir, 0, "explain", "--json", "parcel"))
					checkRows(t, doc, want...)
					sameEvidence(t, doc["criteria"], entry["criteria"])
				})
			})
		}
	})
}
