// @spec spec-coverage
package coverage

import (
	"fmt"

	"github.com/Hanalyx/specter/internal/schema"
)

// ModePolicy provides the manifest declarations used to resolve and describe coverage.
type ModePolicy interface {
	GoverningStrictness() string
	HasAnnotationPolicy() bool
	DeclaresTier1Threshold() bool
}

type Resolution struct {
	Strictness     string
	Mode           ClassifyMode
	MissingResults bool
	Verdicts       []CriterionVerdict // available even when required results are missing
	Report         *CoverageReport    // nil until coverage can be measured
}

// Resolve classifies all criteria using the effective policy. Missing required
// results leave the verdicts available for annotation locations, with no
// measured report entries or threshold decisions.
func Resolve(policy ModePolicy, override string, scopedSpecs map[string]bool, specs []schema.SpecAST, annotations []AnnotationMatch, thresholds map[int]int, results *ResultsFile) Resolution {
	level := override
	if level == "" && policy != nil {
		level = policy.GoverningStrictness()
	}
	if level == "" {
		level = "threshold"
	}
	mode := ClassifyMode{
		Strict:             level == "threshold" || level == "zero-tolerance",
		ZeroTolerance:      level == "zero-tolerance",
		ScopedSpecs:        scopedSpecs,
		AnnotationDeclared: policy != nil && policy.HasAnnotationPolicy(),
	}
	report := buildCoverageReportCore(specs, annotations, thresholds, results, mode)
	resolved := Resolution{
		Strictness:     level,
		Mode:           mode,
		Verdicts:       report.Verdicts,
		MissingResults: mode.Strict && results == nil,
	}
	if !resolved.MissingResults {
		// The builder emits one entry per input spec and one criterion row per
		// declared AC, both in input order. Describe the measured rows only.
		manifestTier1 := policy != nil && policy.DeclaresTier1Threshold()
		for i, spec := range specs {
			if spec.Tier == 1 {
				report.Tier1Evidence = append(report.Tier1Evidence, describeTier1Evidence(spec, report.Entries[i], manifestTier1))
			}
		}
		resolved.Report = report
	}
	return resolved
}

func (r Resolution) MissingResultsHint(strictnessFlag, annotationDeclared bool) string {
	hint := fmt.Sprintf("strictness %q requires .specter-results.json — run 'specter ingest' first", r.Strictness)
	if strictnessFlag {
		return hint + ", or use --strictness annotation for structural coverage"
	}
	if !annotationDeclared {
		return hint + ", or set settings.strictness: annotation in specter.yaml for structural coverage"
	}
	return hint
}
