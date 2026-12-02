// @spec spec-coverage
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func constraintFixtureFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "constraint-view", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func parcelWorkspace(t *testing.T, approval string) string {
	t.Helper()
	dir := t.TempDir()
	writeSpec(t, dir, "parcel-label.spec.yaml", constraintFixtureFile(t, "parcel-label.yaml")+approval)
	writeAnnotatedTestFile(t, dir, "label_test.go", "parcel-label", []string{"AC-01"})
	return dir
}

func parcelResult(t *testing.T, dir, status string) {
	t.Helper()
	writeResultsJSON(t, dir, fmt.Sprintf(`{"results":[{"spec_id":"parcel-label","ac_id":"AC-01","status":%q}]}`, status))
}

func evidenceSpec(t *testing.T, dir, id string, constraints []string, criteria []acFixture) {
	t.Helper()
	var cs []constraintFixture
	for _, c := range constraints {
		cs = append(cs, constraintFixture{id: c, desc: id + " obligation " + c, ctype: "technical"})
	}
	s := checkParitySpecYAML(id, "approved", 2, cs, criteria)
	writeSpec(t, dir, id+".spec.yaml", strings.Replace(s, "  tier: 2", "  tier: 2\n  coverage_threshold: 0", 1))
}

func citingAC(id string, cs ...string) acFixture {
	return acFixture{id: id, desc: "Example for " + id, priority: "high", refs: cs}
}

func evidenceOutput(t *testing.T, dir string, exit int, args ...string) (string, string) {
	t.Helper()
	out, err, code := runCLISplit(t, dir, append([]string{"coverage"}, args...)...)
	if code != exit {
		t.Fatalf("coverage %v: exit %d, want %d\n%s\n%s", args, code, exit, out, err)
	}
	return out, err
}

func evidenceDoc(t *testing.T, out string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("expected one coverage document: %v\n%s", err, out)
	}
	return doc
}

func evidenceRows(t *testing.T, doc map[string]any, count int) []map[string]any {
	t.Helper()
	rows, ok := doc["constraints"].([]any)
	if !ok || len(rows) != count {
		t.Fatalf("constraints = %#v, want array of %d rows", doc["constraints"], count)
	}
	result := make([]map[string]any, len(rows))
	for i, row := range rows {
		var ok bool
		result[i], ok = row.(map[string]any)
		if !ok {
			t.Fatalf("row %d: %#v", i, row)
		}
	}
	return result
}

func sameEvidence(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func record(fields ...string) map[string]any {
	m := map[string]any{}
	for i := 0; i < len(fields); i += 2 {
		m[fields[i]] = fields[i+1]
	}
	return m
}

func sourceLine(path string, line int) map[string]any {
	return map[string]any{"path": path, "line": float64(line)}
}

func citation(ac string, locations, runs []any, approval map[string]any) map[string]any {
	return map[string]any{"ac_id": ac, "annotations": locations, "run_results": runs, "approval": approval}
}

func reportTextInOrder(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		_, rest, ok := strings.Cut(text, part)
		if !ok {
			t.Fatalf("missing or out of order: %q in\n%s", part, text)
		}
		text = rest
	}
}

func TestCoverageConstraintsContract(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	// @ac AC-83
	t.Run("spec-coverage/AC-83/annotation and uncited constraint", func(t *testing.T) {
		dir := t.TempDir()
		evidenceSpec(t, dir, "parcel-label", []string{"C-01", "C-02"}, []acFixture{citingAC("AC-01", "C-01")})
		writeAnnotatedTestFile(t, dir, "label_test.go", "parcel-label", []string{"AC-01"})
		out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints", "--json")
		rows := evidenceRows(t, evidenceDoc(t, out), 2)
		for i, row := range rows {
			c := fmt.Sprintf("C-%02d", i+1)
			sameEvidence(t, row["spec_id"], "parcel-label")
			sameEvidence(t, row["constraint_id"], c)
			sameEvidence(t, row["description"], "parcel-label obligation "+c)
			sameEvidence(t, row["missing"], []any{})
		}
		sameEvidence(t, rows[0]["cited_by"], []any{citation("AC-01", []any{sourceLine("label_test.go", 2)}, []any{}, record("state", "not_gated"))})
		sameEvidence(t, rows[1]["cited_by"], []any{})
		text, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints")
		reportTextInOrder(t, text, "parcel-label obligation C-01", "AC-01", "label_test.go:2", "none recorded", "not gated", "parcel-label obligation C-02", "Cited by: none")
	})
	// @ac AC-84
	t.Run("spec-coverage/AC-84/exact attribution", func(t *testing.T) {
		dir := t.TempDir()
		evidenceSpec(t, dir, "parcel-label", []string{"C-01", "C-02"}, []acFixture{citingAC("AC-01", "C-01"), citingAC("AC-02", "C-02")})
		evidenceSpec(t, dir, "parcel-route", []string{"C-01"}, []acFixture{citingAC("AC-01", "C-01")})
		writeRawFile(t, dir, "one_test.go", "// @spec parcel-label\n\n\n// @ac AC-01\n\n\n\n\n// @ac AC-01\n")
		writeRawFile(t, dir, "two_test.go", "// @spec parcel-label\n\n\n\n// @ac AC-02\n")
		writeRawFile(t, dir, "other_test.go", "// @spec parcel-route\n\n\n\n\n\n// @ac AC-01\n")
		writeResultsJSON(t, dir, `{"results":[{"spec_id":"parcel-label","ac_id":"AC-01","status":"passed","stream":"unit"},{"spec_id":"parcel-label","ac_id":"AC-01","status":"skipped"},{"spec_id":"parcel-route","ac_id":"AC-01","status":"failed","stream":"unit"}]}`)
		out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints", "--json")
		rows := evidenceRows(t, evidenceDoc(t, out), 3)
		ungated := record("state", "not_gated")
		want := []map[string]any{
			citation("AC-01", []any{sourceLine("one_test.go", 4)}, []any{record("stream", "default", "status", "skipped"), record("stream", "unit", "status", "passed")}, ungated),
			citation("AC-02", []any{sourceLine("two_test.go", 5)}, []any{}, ungated),
			citation("AC-01", []any{sourceLine("other_test.go", 7)}, []any{record("stream", "unit", "status", "failed")}, ungated),
		}
		for i, row := range rows {
			sameEvidence(t, row["cited_by"], []any{want[i]})
		}
	})
	// @ac AC-85
	t.Run("spec-coverage/AC-85/approval gaps", func(t *testing.T) {
		for _, tc := range []struct {
			yaml         string
			approval     map[string]any
			missing      []any
			approvalText string
		}{
			{"", record("state", "not_gated"), []any{}, "not gated"},
			{"      approval_gate: true\n", record("state", "missing"), []any{record("ac_id", "AC-01", "kind", "dated_approval")}, "missing dated approval"},
			{"      approval_gate: true\n      approval_date: \"2026-11-29\"\n", record("state", "dated", "date", "2026-11-29"), []any{}, "2026-11-29"},
		} {
			dir := parcelWorkspace(t, tc.yaml)
			out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints", "--json")
			row := evidenceRows(t, evidenceDoc(t, out), 1)[0]
			sameEvidence(t, row["cited_by"], []any{citation("AC-01", []any{sourceLine("label_test.go", 2)}, []any{}, tc.approval)})
			sameEvidence(t, row["missing"], tc.missing)
			text, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints")
			reportTextInOrder(t, text, "C-01", "AC-01", tc.approvalText)
		}
	})
	// @ac AC-86
	t.Run("spec-coverage/AC-86/preserve failing verdict", func(t *testing.T) {
		dir := parcelWorkspace(t, "")
		parcelResult(t, dir, "failed")
		ordinary, stderr := evidenceOutput(t, dir, 2, "--strictness", "zero-tolerance")
		plain, jsonErr := evidenceOutput(t, dir, 2, "--strictness", "zero-tolerance", "--json")
		text, withErr := evidenceOutput(t, dir, 2, "--strictness", "zero-tolerance", "--constraints")
		sameEvidence(t, withErr, stderr)
		reportTextInOrder(t, text, strings.TrimRight(ordinary, "\n"), "C-01", "AC-01", "failed")
		out, extendedErr := evidenceOutput(t, dir, 2, "--strictness", "zero-tolerance", "--constraints", "--json")
		sameEvidence(t, extendedErr, jsonErr)
		doc := evidenceDoc(t, out)
		row := evidenceRows(t, doc, 1)[0]
		sameEvidence(t, row["cited_by"], []any{citation("AC-01", []any{sourceLine("label_test.go", 2)}, []any{record("status", "failed", "stream", "default")}, record("state", "not_gated"))})
		delete(doc, "constraints")
		sameEvidence(t, doc, evidenceDoc(t, plain))
	})
	// @ac AC-87
	t.Run("spec-coverage/AC-87/no flag preserves output bytes", func(t *testing.T) {
		dir := parcelWorkspace(t, "")
		for _, tc := range []struct {
			status string
			code   int
		}{{"passed", 0}, {"failed", 2}} {
			parcelResult(t, dir, tc.status)
			for _, mode := range []string{"text", "json"} {
				args := []string{"--strictness", "zero-tolerance"}
				if mode == "json" {
					args = append(args, "--json")
				}
				out, stderr := evidenceOutput(t, dir, tc.code, args...)
				off, offErr := evidenceOutput(t, dir, tc.code, append(args, "--constraints=false")...)
				sameEvidence(t, off, out)
				sameEvidence(t, offErr, stderr)
				on, _ := evidenceOutput(t, dir, tc.code, append(args, "--constraints")...)
				if mode == "json" {
					_, absentFlagHasKey := evidenceDoc(t, out)["constraints"]
					sameEvidence(t, absentFlagHasKey, false)
					evidenceRows(t, evidenceDoc(t, on), 1)
				} else {
					sameEvidence(t, strings.Contains(out, "Constraint evidence"), false)
					reportTextInOrder(t, on, "Constraint evidence", "parcel-label", "C-01")
				}
			}
		}
	})
	// @ac AC-88
	t.Run("spec-coverage/AC-88/preserve refusal", func(t *testing.T) {
		dir := parcelWorkspace(t, "")
		plain, plainErr := evidenceOutput(t, dir, 1, "--strictness", "threshold", "--json")
		expected := evidenceDoc(t, plain)
		reason, ok := expected["stop_reason"].(map[string]any)
		if !ok {
			t.Fatal("missing stop_reason")
		}
		sameEvidence(t, reason["kind"], "unmet_precondition")
		out, err := evidenceOutput(t, dir, 1, "--strictness", "threshold", "--json", "--constraints")
		doc := evidenceDoc(t, out)
		evidenceRows(t, doc, 0)
		delete(doc, "constraints")
		sameEvidence(t, doc, expected)
		sameEvidence(t, err, plainErr)
	})
	// @ac AC-89
	t.Run("spec-coverage/AC-89/stable rows and evidence order", func(t *testing.T) {
		dir := t.TempDir()
		var runs []map[string]any
		for _, id := range []string{"parcel-route", "parcel-label"} {
			acs := []acFixture{citingAC("AC-02", "C-02", "C-01"), citingAC("AC-01", "C-02", "C-01")}
			evidenceSpec(t, dir, id, []string{"C-02", "C-01"}, acs)
			for _, name := range []string{"z_test.go", "a_test.go"} {
				writeAnnotatedTestFile(t, dir, id+"/"+name, id, []string{"AC-02", "AC-01"})
			}
			for _, ac := range acs {
				for _, stream := range []string{"unit", "acceptance"} {
					runs = append(runs, record("spec_id", id, "ac_id", ac.id, "stream", stream, "status", "passed"))
				}
			}
		}
		data, err := json.Marshal(map[string]any{"results": runs})
		if err != nil {
			t.Fatal(err)
		}
		writeResultsJSON(t, dir, string(data))
		text, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints")
		repeat, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints")
		sameEvidence(t, repeat, text)
		out, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints", "--json")
		again, _ := evidenceOutput(t, dir, 0, "--strictness", "annotation", "--constraints", "--json")
		sameEvidence(t, again, out)
		rows := evidenceRows(t, evidenceDoc(t, out), 4)
		var orderedText []string
		for i, row := range rows {
			id := []string{"parcel-label", "parcel-route"}[i/2]
			c := []string{"C-01", "C-02"}[i%2]
			sameEvidence(t, row["spec_id"], id)
			sameEvidence(t, row["constraint_id"], c)
			orderedText = append(orderedText, id+" obligation "+c)
			var cites []any
			for j, ac := range []string{"AC-01", "AC-02"} {
				line := 3 - j
				a, z := id+"/a_test.go", id+"/z_test.go"
				cites = append(cites, citation(ac, []any{sourceLine(a, line), sourceLine(z, line)}, []any{record("stream", "acceptance", "status", "passed"), record("stream", "unit", "status", "passed")}, record("state", "not_gated")))
				orderedText = append(orderedText, ac, a, z, "acceptance", "unit")
			}
			sameEvidence(t, row["cited_by"], cites)
		}
		reportTextInOrder(t, text, orderedText...)
	})
}

// A parse error suppresses the ordinary text table. Successfully parsed specs
// still contribute their constraint rows when the operator requests them.
func TestCoverageConstraintsTextWithParseError(t *testing.T) {
	dir := parcelWorkspace(t, "")
	writeSpec(t, dir, "broken.spec.yaml", "spec: [\n")
	plain, diagnostics := evidenceOutput(t, dir, 1, "--strictness", "annotation")
	sameEvidence(t, plain, "")
	if !strings.Contains(diagnostics, "broken.spec.yaml") {
		t.Fatalf("expected a parse diagnostic for broken.spec.yaml, got %q", diagnostics)
	}

	text, withDiagnostics := evidenceOutput(t, dir, 1, "--strictness", "annotation", "--constraints")
	sameEvidence(t, withDiagnostics, diagnostics)
	if strings.Contains(text, "Spec Coverage Report") {
		t.Fatalf("unexpected coverage table after a parse error:\n%s", text)
	}
	reportTextInOrder(t, text, "Constraint evidence", "parcel-label", "C-01",
		"A printed label MUST include the parcel number.", "Cited by: AC-01", "label_test.go:2")
}
