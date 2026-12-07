// @spec spec-check
package checker

import (
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/resolver"
	"github.com/Hanalyx/specter/internal/schema"
)

// @ac AC-77
func TestCheckSpecsDiagnosticOrder(t *testing.T) {
	t.Run("spec-check/AC-77", func(t *testing.T) {
		g := makeGraph(map[string]*resolver.SpecNode{}, nil)
		for _, id := range []string{"zulu", "beta", "alpha"} {
			s := makeSpec(id, 2)
			s.Status = "draft"
			s.Constraints = append(s.Constraints, schema.Constraint{ID: "C-09"}, schema.Constraint{ID: "C-02"})
			s.AcceptanceCriteria = append(s.AcceptanceCriteria, schema.AcceptanceCriterion{ID: "AC-02", ReferencesConstraints: []string{"C-01"}})
			g.Nodes[id] = &resolver.SpecNode{Spec: s}
		}
		want := []string{"draft_spec alpha", "draft_spec beta", "draft_spec zulu",
			"orphan_constraint alpha C-09", "orphan_constraint alpha C-02",
			"orphan_constraint beta C-09", "orphan_constraint beta C-02",
			"orphan_constraint zulu C-09", "orphan_constraint zulu C-02"}
		var runs [20][]CheckDiagnostic
		for i := range runs {
			runs[i] = CheckSpecs(g, &CheckOptions{WarnOnDraft: true}).Diagnostics
		}
		t.Run("severity", func(t *testing.T) {
			for i, ds := range runs {
				if len(ds) != len(want) {
					t.Fatalf("run %d: got %d findings, want %d", i+1, len(ds), len(want))
				}
				for _, d := range ds {
					if d.Severity != "warning" {
						t.Fatalf("run %d: %+v should be a warning", i+1, d)
					}
				}
			}
		})
		t.Run("rows", func(t *testing.T) {
			for i, ds := range runs {
				var got []string
				for _, d := range ds {
					got = append(got, strings.TrimSpace(d.Kind+" "+d.SpecID+" "+d.ConstraintID))
				}
				if !slices.Equal(got, want) {
					t.Fatalf("run %d: got %v, want %v", i+1, got, want)
				}
			}
		})
	})
}
