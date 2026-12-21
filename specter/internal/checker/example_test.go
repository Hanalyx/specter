// @spec spec-check
package checker

import (
	"testing"

	"github.com/Hanalyx/specter/internal/schema"
)

// @ac AC-98
func TestCitingExamples(t *testing.T) {
	t.Run("spec-check/AC-98/mixed outcomes and exact integers", func(t *testing.T) {
		spec := makeSpec("limits", 2)
		maximum := int64(1 << 53)
		spec.Constraints[0].Comparison = &schema.IntegerComparison{
			Type: "integer", Maximum: &maximum, AppliesTo: "success",
			Target: schema.ExampleTarget{Source: "inputs", Key: "n"},
		}
		base := spec.AcceptanceCriteria[0]
		spec.AcceptanceCriteria = nil
		for _, tc := range []struct {
			id, outcome string
			n           int64
		}{
			{"AC-01", "rejection", maximum + 1},
			{"AC-02", "success", maximum},
			{"AC-03", "success", maximum + 1},
		} {
			ac := base
			ac.ID, ac.Outcome = tc.id, tc.outcome
			ac.Inputs = map[string]any{"n": tc.n}
			spec.AcceptanceCriteria = append(spec.AcceptanceCriteria, ac)
		}
		got := checkExamples(&spec, nil)
		if len(got) != 3 || got[0].Status != "inapplicable" || got[1].Status != "satisfied" || got[2].Status != "violated" || string(got[2].Observed.Value) != "9007199254740993" {
			t.Fatalf("unexpected findings: %+v", got)
		}
		if got := checkExamples(&spec, &Target{SpecID: "limits", ACID: "AC-01"}); len(got) != 1 || got[0].Status != "inapplicable" {
			t.Fatalf("unrelated examples affected scoped check: %+v", got)
		}
	})
}
