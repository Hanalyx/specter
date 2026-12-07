// @spec spec-parse
package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/parser"
)

type policyParseDocument struct {
	OK    bool `json:"ok"`
	Value struct {
		Constraints []map[string]any `json:"constraints"`
	} `json:"value"`
	Errors []parser.ParseError `json:"errors"`
}

func parsePolicyFixture(t *testing.T, dir string, wantExit int) policyParseDocument {
	t.Helper()
	out, err, exit := runCLISplit(t, dir, "parse", "--json")
	if exit != wantExit {
		t.Fatalf("parse exited %d, want %d: %s%s", exit, wantExit, out, err)
	}
	var doc policyParseDocument
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.OK != (wantExit == 0) {
		t.Fatalf("unexpected parse verdict: %s", out)
	}
	return doc
}

func acceptedWaiver(t *testing.T, dir string) {
	t.Helper()
	writePolicyFixture(t, dir, false, policyConstraint("C-01", map[string]any{"evidence_required": false, "evidence_waiver_reason": "Reviewed."}))
	parsePolicyFixture(t, dir, 0)
}

func TestParseEvidencePolicy(t *testing.T) {
	// @ac AC-24
	t.Run("spec-parse/AC-24/round trip", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			policy map[string]any
		}{
			{"omitted", map[string]any{}}, {"required", map[string]any{"evidence_required": true}},
			{"waived", map[string]any{"evidence_required": false, "evidence_waiver_reason": " Reviewed. "}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				c := policyConstraint("C-01", tc.policy)
				writePolicyFixture(t, dir, false, c)
				doc := parsePolicyFixture(t, dir, 0)
				if len(doc.Value.Constraints) != 1 {
					t.Fatalf("constraints: %#v", doc.Value.Constraints)
				}
				got := doc.Value.Constraints[0]
				for _, key := range []string{"evidence_required", "evidence_waiver_reason"} {
					want, present := tc.policy[key]
					v, ok := got[key]
					if ok != present || v != want {
						t.Errorf("%s: got %v (present %t), want %v (present %t)", key, v, ok, want, present)
					}
				}
				writePolicyFixture(t, dir, false, got)
				parsePolicyFixture(t, dir, 0)
			})
		}
	})
	// @ac AC-25
	t.Run("spec-parse/AC-25/invalid waiver or policy", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			policy map[string]any
			field  string
		}{
			{"missing reason", map[string]any{"evidence_required": false}, "evidence_waiver_reason"},
			{"empty reason", map[string]any{"evidence_required": false, "evidence_waiver_reason": ""}, "evidence_waiver_reason"},
			{"space", map[string]any{"evidence_required": false, "evidence_waiver_reason": " "}, "evidence_waiver_reason"},
			{"tab", map[string]any{"evidence_required": false, "evidence_waiver_reason": "\t"}, "evidence_waiver_reason"},
			{"nonbreaking space", map[string]any{"evidence_required": false, "evidence_waiver_reason": "\u00a0"}, "evidence_waiver_reason"},
			{"null reason", map[string]any{"evidence_required": false, "evidence_waiver_reason": nil}, "evidence_waiver_reason"},
			{"string policy", map[string]any{"evidence_required": "false"}, "evidence_required"},
			{"null policy", map[string]any{"evidence_required": nil}, "evidence_required"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				acceptedWaiver(t, dir)
				writePolicyFixture(t, dir, false, policyConstraint("C-01", tc.policy))
				doc := parsePolicyFixture(t, dir, 1)
				for _, e := range doc.Errors {
					if strings.Contains(e.Path+" "+e.Message, tc.field) {
						return
					}
				}
				t.Errorf("expected diagnostic naming %s: %+v", tc.field, doc.Errors)
			})
		}
	})
	// @ac AC-26
	t.Run("spec-parse/AC-26/stale reason", func(t *testing.T) {
		for _, policy := range []string{"omitted", "true"} {
			t.Run(policy, func(t *testing.T) {
				dir := t.TempDir()
				acceptedWaiver(t, dir)
				declaration := map[string]any{"evidence_waiver_reason": "Reviewed."}
				if policy == "true" {
					declaration["evidence_required"] = true
				}
				writePolicyFixture(t, dir, false, policyConstraint("C-01", declaration))
				t.Run("rejected", func(t *testing.T) { parsePolicyFixture(t, dir, 1) })
				t.Run("diagnostic", func(t *testing.T) {
					doc := parsePolicyFixture(t, dir, 1)
					for _, e := range doc.Errors {
						msg := e.Path + " " + e.Message
						if strings.Contains(msg, "evidence_waiver_reason") && strings.Contains(e.Message, "evidence_required") && strings.Contains(e.Message, "false") {
							return
						}
					}
					t.Errorf("expected a diagnostic naming the stale reason and the false policy that permits it: %+v", doc.Errors)
				})
			})
		}
	})
}
