// @spec spec-coverage
package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

type observedEvidence struct {
	Scope    string
	Target   *checkDefinition
	Criteria []struct {
		AC string `json:"ac_id"`
		checkDefinition
		Links []struct {
			Path string
			Line int
		} `json:"linked_tests"`
		Runs []struct {
			Status, Stream, Source string
			Revision               *string `json:"tested_revision"`
		} `json:"recorded_results"`
		Status string `json:"policy_status"`
	}
	Policy    struct{ Status, Strictness string }
	Stop      *struct{ Kind string } `json:"stop_reason"`
	Execution *struct {
		Count *int `json:"tests_run"`
	} `json:"test_execution"`
}

func evidenceFixture(t *testing.T) string {
	t.Helper()
	dir := concreteWorkspace(t, bareCriterionSpec("parcel", 2)+"    - id: AC-02\n      description: Another behavior.\n      references_constraints: [C-01]\n")
	writeRawFile(t, dir, "test/parcel_test.go", "package test\n// @spec parcel\n// @ac AC-01\n")
	writeRawFile(t, dir, "nested/.keep", "")
	return dir
}

func observeEvidence(t *testing.T, dir, selector, mode string, exit int, text ...string) observedEvidence {
	t.Helper()
	args := []string{"coverage", selector, "--strictness", mode}
	out, stderr, code := runCLISplit(t, dir, args...)
	if code != exit {
		t.Errorf("%v: exit %d want %d, stdout %q, stderr %q", args, code, exit, out, stderr)
	}
	for _, s := range append(text, selector, "0 tests run by this command") {
		if !strings.Contains(out, s) {
			t.Errorf("%v: missing %q in %s", args, s, out)
		}
	}
	out, stderr, code = runCLISplit(t, dir, append(args, "--json")...)
	var doc observedEvidence
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v: %s, stdout %q stderr %q", args, err, out, stderr)
	}
	if code != exit || doc.Scope != selector || doc.Execution == nil || doc.Execution.Count == nil || *doc.Execution.Count != 0 {
		t.Errorf("%v: wrong JSON scope, exit or execution: %d %s", args, code, out)
	}
	return doc
}

// @ac AC-105
func TestScopedCoverageRecords(t *testing.T) {
	t.Run("spec-coverage/AC-105/selected evidence from a nested directory", func(t *testing.T) {
		dir := evidenceFixture(t)
		writeRawFile(t, dir, "test/parcel_test.go", "package test\n// @spec parcel\n// @ac AC-01\nfunc TestFirst() {}\n\n// @ac AC-01\nfunc TestSecond() {}\n")
		writeRawFile(t, dir, ".specter-results.json", `{"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"failed","stream":"unit","tested_revision":"deadbeef"},{"spec_id":"parcel","ac_id":"AC-01","status":"errored","stream":"integration"},{"spec_id":"parcel","ac_id":"AC-02","status":"passed"}]}`)
		doc := observeEvidence(t, filepath.Join(dir, "nested"), "parcel:AC-01", "threshold", 1, "handles it correctly", "Defined in s.spec.yaml:12 · cites C-01", "test/parcel_test.go:3", "failed", "errored", "deadbeef", "revision unknown", ".specter-results.json", "FAIL")
		if doc.Policy.Status != "fail" || doc.Policy.Strictness != "threshold" || doc.Target == nil || doc.Target.Source.Line != 12 || len(doc.Criteria) != 1 {
			t.Fatalf("wrong selected report: %+v", doc)
		}
		row := doc.Criteria[0]
		if row.AC != "AC-01" || row.Source.File != "s.spec.yaml" || row.Source.Line != 12 || len(row.Links) != 2 || row.Links[1].Line != 6 || row.Links[0].Path != "test/parcel_test.go" || row.Links[0].Line != 3 || len(row.Runs) != 2 {
			t.Fatalf("wrong row %+v", row)
		}
		seen := map[string]bool{}
		for _, r := range row.Runs {
			if r.Source != ".specter-results.json" {
				t.Errorf("bad source %+v", r)
			}
			switch r.Status {
			case "errored":
				seen["errored"] = r.Revision == nil && r.Stream == "integration"
			case "failed":
				seen["failed"] = r.Revision != nil && *r.Revision == "deadbeef" && r.Stream == "unit"
			}
		}
		if !seen["failed"] || !seen["errored"] {
			t.Errorf("lost outcomes: %+v", row.Runs)
		}
	})
}

// @ac AC-106
func TestScopedCoverageMissingEvidence(t *testing.T) {
	t.Run("spec-coverage/AC-106/annotation, missing artifact and measured failure", func(t *testing.T) {
		dir := evidenceFixture(t)
		doc := observeEvidence(t, dir, "parcel", "annotation", 1, "test/parcel_test.go:3", "no recorded result", "AC-02")
		if len(doc.Criteria) != 2 || doc.Criteria[0].Status != "covered" || len(doc.Criteria[0].Runs) != 0 || doc.Criteria[1].Source.Line != 15 || doc.Criteria[1].References == nil {
			t.Fatalf("wrong declaration/evidence rows %+v", doc)
		}
		missing := observeEvidence(t, dir, "parcel:AC-01", "threshold", 1, "NOT MEASURED", "test/parcel_test.go:3")
		if missing.Policy.Status != "not_measured" || missing.Stop == nil || len(missing.Criteria) != 1 || missing.Criteria[0].Status != "no_results" {
			t.Errorf("missing artifact: %+v", missing)
		}
		writeRawFile(t, dir, ".specter-results.json", `{"results":[]}`)
		empty := observeEvidence(t, dir, "parcel:AC-01", "threshold", 1, "FAIL", "no recorded result")
		if empty.Policy.Status != "fail" || empty.Stop != nil {
			t.Errorf("present empty artifact: %+v", empty)
		}
	})
}

// @ac AC-107
func TestScopedCoverageLookupAndIsolation(t *testing.T) {
	t.Run("spec-coverage/AC-107/unknown, ambiguous and isolated gates", func(t *testing.T) {
		dir := evidenceFixture(t)
		for _, s := range []string{"missing-spec", "parcel:AC-99", "parcel:"} {
			doc := observeEvidence(t, dir, s, "annotation", 1, "NOT MEASURED")
			if doc.Target != nil || doc.Stop == nil || doc.Stop.Kind != "unknown_scope" {
				t.Errorf("invalid selection %+v", doc)
			}
		}
		writeRawFile(t, dir, ".specter-results.json", `{"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"passed"},{"spec_id":"parcel","ac_id":"AC-02","status":"failed"}]}`)
		doc := observeEvidence(t, dir, "parcel:AC-01", "zero-tolerance", 0, "PASS")
		if doc.Policy.Status != "pass" || len(doc.Criteria) != 1 || doc.Criteria[0].Status != "covered" {
			t.Errorf("sibling changed verdict %+v", doc)
		}
		out, _, code := runCLISplit(t, dir, "coverage", "--strictness", "zero-tolerance", "--json")
		if code != 2 || strings.Contains(out, `"test_execution"`) {
			t.Errorf("workspace: exit %d, %s", code, out)
		}
		writeRawFile(t, dir, "s.spec.yaml", bareCriterionSpec("parcel", 2)+"    - id: AC-01\n      description: Duplicate.\n      references_constraints: [C-01]\n")
		amb := observeEvidence(t, dir, "parcel:AC-01", "annotation", 1, "ambiguous")
		if amb.Target != nil || amb.Stop == nil {
			t.Errorf("ambiguous selection %+v", amb)
		}
		// Zero percent is a legitimate threshold, and cannot bypass the
		// zero-tolerance requirement to have an annotated test file at all.
		body := strings.Replace(bareCriterionSpec("parcel", 2), "  tier: 2", "  tier: 2\n  coverage_threshold: 0", 1)
		writeRawFile(t, dir, "s.spec.yaml", body)
		writeRawFile(t, dir, "test/parcel_test.go", "package test\n")
		writeRawFile(t, dir, ".specter-results.json", `{"results":[]}`)
		none := observeEvidence(t, dir, "parcel:AC-01", "zero-tolerance", 1, "NOT MEASURED", "at least one annotated test")
		if none.Stop == nil || none.Policy.Status != "not_measured" {
			t.Errorf("empty workspace: %+v", none)
		}
		writeRawFile(t, dir, "test/other_test.go", "package test\n// @spec other\n// @ac AC-01\n")
		control := observeEvidence(t, dir, "parcel:AC-01", "zero-tolerance", 0, "PASS")
		if control.Policy.Status != "pass" || len(control.Criteria) != 1 || control.Criteria[0].Status != "uncovered" {
			t.Errorf("annotated workspace: %+v", control)
		}
	})
}
