// @spec spec-explain
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func explainLinkSpec() string {
	s := minimalValidSpec("parcel", 2, "AC-01", "AC-02")
	s = strings.Replace(s, "  acceptance_criteria:", "    - id: C-02\n      description: Another constraint\n  acceptance_criteria:", 1)
	s = strings.Replace(s, `references_constraints: ["C-01"]`, `references_constraints: ["C-02", "C-01"]`, 1)
	return strings.Replace(s, `references_constraints: ["C-01"]`, "references_constraints: []", 1)
}

// @ac AC-25
func TestExplainScopedDefinition(t *testing.T) {
	t.Run("spec-explain/AC-25/definitions and unsuccessful lookups", func(t *testing.T) {
		dir := t.TempDir()
		spec := explainLinkSpec()
		writeSpec(t, dir, "parcel.spec.yaml", spec)
		for _, tc := range []struct {
			selector, id, description, cites string
			refs                             []any
		}{
			{"parcel", "parcel", "Test spec for CLI integration tests.", "", nil},
			{"parcel:AC-01", "AC-01", "Test acceptance criterion", " · cites C-02, C-01", []any{"C-02", "C-01"}},
			{"parcel:AC-02", "AC-02", "Test acceptance criterion", " · cites none", []any{}},
		} {
			line := 1 + strings.Count(strings.SplitN(spec, "id: "+tc.id+"\n", 2)[0], "\n")
			doc := explainRowDoc(t, dir, tc.selector)
			sameEvidence(t, doc["scope"], tc.selector)
			sameEvidence(t, doc["target_lookup"], "found")
			target := map[string]any{"source": map[string]any{"file": "specs/parcel.spec.yaml", "line": float64(line)}, "description": tc.description}
			if tc.refs != nil {
				target["references_constraints"] = tc.refs
			}
			sameEvidence(t, doc["target"], target)
			sameEvidence(t, doc["test_execution"], map[string]any{"tests_run": 0.0})
			out := surfaceRun(t, dir, 0, "explain", tc.selector)
			for _, want := range []string{tc.selector + "\n" + tc.description + "\n", fmt.Sprintf("Defined in specs/parcel.spec.yaml:%d%s", line, tc.cites), "0 tests run by this command"} {
				if !strings.Contains(out, want) {
					t.Errorf("%s missing %q in %s", tc.selector, want, out)
				}
			}
		}
		writeSpec(t, dir, "duplicate.spec.yaml", spec)
		for _, tc := range []struct{ target, status string }{{"missing:AC-01", "not_found"}, {"parcel:AC-01", "ambiguous"}} {
			out, _, code := runCLISplit(t, dir, "explain", "--json", tc.target)
			sameEvidence(t, code, 1)
			doc := evidenceDoc(t, out)
			sameEvidence(t, doc["scope"], tc.target)
			sameEvidence(t, doc["target_lookup"], tc.status)
			sameEvidence(t, doc["target"], nil)
			sameEvidence(t, doc["test_execution"], map[string]any{"tests_run": 0.0})
		}
	})
}

// @ac AC-26
func TestExplainImplementationEvidence(t *testing.T) {
	t.Run("spec-explain/AC-26/file and AC-specific source evidence", func(t *testing.T) {
		dir := t.TempDir()
		writeManifest(t, dir, "system: {name: fixture}\nsettings: {strictness: annotation}\n")
		writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-01", "AC-02"})
		source := "package parcel\n// @spec other\n// @ac AC-02\n// @spec parcel\n// @ac AC-01\nvar text = `\n// @ac AC-02\n`\n"
		writeRawFile(t, dir, "src/parcel.go", source)
		nested := filepath.Join(dir, "src")
		for _, tc := range []struct{ file, ac, status string }{{"src/parcel.go", "AC-01", "linked"}, {"src/parcel.go", "AC-02", "unknown"}, {"parcel_test.go", "AC-01", "unknown"}, {"src/missing.go", "AC-01", "unavailable"}} {
			writeSpec(t, dir, "parcel.spec.yaml", explainLinkSpec()+"\n  generated_from:\n    source_file: "+tc.file+"\n")
			selector := "parcel:" + tc.ac
			doc := explainRowDoc(t, nested, selector)
			impl, _ := doc["implementation"].(map[string]any)
			sameEvidence(t, impl["status"], tc.status)
			rows := jsonObjects(t, doc, "criteria", 1)
			sameEvidence(t, rows[0]["files"], []any{"parcel_test.go"})
			text := surfaceRun(t, nested, 0, "explain", selector)
			if tc.status == "linked" {
				locs := jsonObjects(t, impl, "locations", 1)
				sameEvidence(t, locs[0], map[string]any{"file": "src/parcel.go", "line": 5.0, "evidence": "@spec parcel / @ac AC-01"})
				if !strings.Contains(text, "src/parcel.go:5") || !strings.Contains(text, "@spec parcel / @ac AC-01") {
					t.Fatalf("missing source evidence: %s", text)
				}
			} else {
				sameEvidence(t, impl["locations"], []any{})
				if !strings.Contains(text, "Implementation: "+tc.status) {
					t.Fatalf("missing implementation status: %s", text)
				}
			}
		}
	})
}

// @ac AC-26
func TestExplainReportsEveryImplementationLine(t *testing.T) {
	t.Run("spec-explain/AC-26/distinct lines and incomplete scans", func(t *testing.T) {
		dir := t.TempDir()
		writeSpec(t, dir, "parcel.spec.yaml", explainLinkSpec()+"\n  generated_from: {source_file: src/parcel.go}\n")
		const source = "package parcel\n// @spec parcel\n// @ac AC-01 AC-01\nconst One = 1\n// @ac AC-01\nconst Two = 2\n"
		writeRawFile(t, dir, "src/parcel.go", source)
		doc := explainRowDoc(t, dir, "parcel:AC-01")
		implementation := doc["implementation"].(map[string]any)
		locs := jsonObjects(t, implementation, "locations", 2)
		sameEvidence(t, locs[0]["line"], 3.0)
		sameEvidence(t, locs[1]["line"], 5.0)
		writeRawFile(t, dir, "src/parcel.go", source+"var broken = `\n")
		doc = explainRowDoc(t, dir, "parcel:AC-01")
		impl := doc["implementation"].(map[string]any)
		sameEvidence(t, impl["status"], "unavailable")
		sameEvidence(t, impl["locations"], []any{})
	})
}
