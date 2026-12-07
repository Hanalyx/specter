package main

import (
	"encoding/json"
	"testing"
)

// JSON is a YAML subset. Writing the constraint maps directly keeps omission,
// false, null, and author-supplied whitespace distinct in these fixtures.
func writePolicyFixture(t *testing.T, dir string, gated bool, constraints ...map[string]any) {
	t.Helper()
	fixture := map[string]any{
		"spec": map[string]any{
			"id": "parcel-label", "version": "1.0.0", "tier": 2, "status": "approved", "coverage_threshold": 0,
			"context":     map[string]string{"system": "parcel-room", "feature": "labels"},
			"objective":   map[string]string{"summary": "Print a parcel label."},
			"constraints": constraints,
			"acceptance_criteria": []map[string]any{{
				"id": "AC-01", "description": "Print the parcel number.", "approval_gate": gated,
				"references_constraints": []string{"C-01"},
			}},
		},
	}
	raw, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	writeSpec(t, dir, "parcel-label.spec.yaml", string(raw))
}

func policyConstraint(id string, policy map[string]any) map[string]any {
	c := map[string]any{"id": id, "description": "A label MUST identify the parcel.", "type": "business"}
	for k, v := range policy {
		c[k] = v
	}
	return c
}
