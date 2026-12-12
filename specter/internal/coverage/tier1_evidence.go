// @spec spec-coverage
package coverage

import "github.com/Hanalyx/specter/internal/schema"

// Tier1Evidence describes critical criteria and the threshold used for one
// measured Tier 1 spec or criterion selection. Its fields do not decide exits.
type Tier1Evidence struct {
	SpecID          string `json:"spec_id"`
	Threshold       int    `json:"threshold"`
	ThresholdSource string `json:"threshold_source"`
	CriticalTotal   int    `json:"critical_total"`
	CriticalLinked  int    `json:"critical_linked"`
	CriticalPassed  int    `json:"critical_passed"`
	WeakThreshold   bool   `json:"weak_threshold"`
}

func hasThresholdOverride(spec schema.SpecAST) bool {
	return spec.CoverageThresholdSet || spec.CoverageThreshold > 0
}

func describeTier1Evidence(spec schema.SpecAST, entry SpecCoverageEntry, manifestTier1 bool) Tier1Evidence {
	source := "default"
	switch {
	case hasThresholdOverride(spec):
		source = "spec.coverage_threshold"
	case manifestTier1:
		source = "settings.coverage.tier1"
	}
	e := Tier1Evidence{SpecID: spec.ID, Threshold: entry.Threshold, ThresholdSource: source, WeakThreshold: entry.Threshold < 100}
	seen := make(map[string]bool)
	for i, ac := range spec.AcceptanceCriteria {
		if ac.Priority != "critical" || seen[ac.ID] {
			continue
		}
		seen[ac.ID] = true
		e.CriticalTotal++
		row := entry.Criteria[i]
		if len(row.Files) > 0 {
			e.CriticalLinked++
		}
		if row.ResultStatus != nil && *row.ResultStatus == "passed" {
			e.CriticalPassed++
		}
	}
	return e
}
