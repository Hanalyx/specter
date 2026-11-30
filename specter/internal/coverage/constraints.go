// @spec spec-coverage
package coverage

import (
	"cmp"
	"slices"

	"github.com/Hanalyx/specter/internal/annotation"
	"github.com/Hanalyx/specter/internal/schema"
)

type EvidencePolicy string

const (
	PolicyUndeclared EvidencePolicy = "undeclared"
	PolicyWaived     EvidencePolicy = "waived"
	PolicyRequired   EvidencePolicy = "required"
)

func evidencePolicy(required *bool) EvidencePolicy {
	switch {
	case required == nil:
		return PolicyUndeclared
	case *required:
		return PolicyRequired
	default:
		return PolicyWaived
	}
}

// ConstraintEvidence shows the records linked through criteria that cite a constraint.
type ConstraintEvidence struct {
	SpecID               string               `json:"spec_id"`
	ConstraintID         string               `json:"constraint_id"`
	Description          string               `json:"description"`
	Policy               EvidencePolicy       `json:"policy"`
	EvidenceWaiverReason string               `json:"evidence_waiver_reason,omitempty"`
	CitedBy              []ConstraintCitation `json:"cited_by"`
	Missing              []MissingEvidence    `json:"missing"`
}

type ConstraintCitation struct {
	ACID        string               `json:"ac_id"`
	Annotations []AnnotationLocation `json:"annotations"`
	RunResults  []RecordedRun        `json:"run_results"`
	Approval    CriterionApproval    `json:"approval"`
}

type AnnotationLocation struct {
	Path string `json:"path"`
	Line int    `json:"line"`
}

type RecordedRun struct {
	Status string `json:"status"`
	Stream string `json:"stream"`
}

type CriterionApproval struct {
	State string `json:"state"`
	Date  string `json:"date,omitempty"`
}

type MissingEvidence struct {
	Kind string `json:"kind"`
	ACID string `json:"ac_id,omitempty"`
}

func approvalFor(ac schema.AcceptanceCriterion) CriterionApproval {
	switch {
	case !ac.ApprovalGate:
		return CriterionApproval{State: "not_gated"}
	case ac.ApprovalDate == "":
		return CriterionApproval{State: "missing"}
	default:
		return CriterionApproval{State: "dated", Date: ac.ApprovalDate}
	}
}

// BuildConstraintEvidence joins on both IDs. Locations come from the source
// scanner and runs from the results reader, independently of coverage mode.
func BuildConstraintEvidence(specs []schema.SpecAST, annotations []AnnotationMatch, results *ResultsFile) []ConstraintEvidence {
	locations := make(map[annotation.Pair][]AnnotationLocation)
	for _, match := range annotations {
		for _, ac := range match.ACIDs {
			key := annotation.Pair{match.SpecID, ac}
			locations[key] = append(locations[key], AnnotationLocation{match.File, match.Lines[ac]})
		}
	}

	runs := make(map[annotation.Pair][]RecordedRun)
	if results != nil {
		for _, entry := range results.Results {
			key := annotation.Pair{entry.SpecID, entry.ACID}
			runs[key] = append(runs[key], RecordedRun{Status: entry.Status, Stream: entry.StreamOf()})
		}
	}

	rows := []ConstraintEvidence{}
	for _, spec := range specs {
		byConstraint := make(map[string][]ConstraintCitation)
		for _, ac := range spec.AcceptanceCriteria {
			key := annotation.Pair{spec.ID, ac.ID}
			citation := ConstraintCitation{
				ACID:        ac.ID,
				Annotations: append([]AnnotationLocation{}, locations[key]...),
				RunResults:  append([]RecordedRun{}, runs[key]...),
				Approval:    approvalFor(ac),
			}
			slices.SortFunc(citation.Annotations, func(a, b AnnotationLocation) int {
				return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
			})
			slices.SortFunc(citation.RunResults, func(a, b RecordedRun) int {
				return cmp.Or(cmp.Compare(a.Stream, b.Stream), cmp.Compare(a.Status, b.Status))
			})
			// Repeating a reference still links this criterion only once.
			seen := make(map[string]bool)
			for _, id := range ac.ReferencesConstraints {
				if !seen[id] {
					byConstraint[id] = append(byConstraint[id], citation)
					seen[id] = true
				}
			}
		}

		for _, constraint := range spec.Constraints {
			citations := byConstraint[constraint.ID]
			if citations == nil {
				citations = []ConstraintCitation{}
			}
			slices.SortFunc(citations, func(a, b ConstraintCitation) int { return cmp.Compare(a.ACID, b.ACID) })
			row := ConstraintEvidence{
				SpecID:       spec.ID,
				ConstraintID: constraint.ID,
				Description:  constraint.Description,
				Policy:       evidencePolicy(constraint.EvidenceRequired),
				CitedBy:      citations,
				Missing:      []MissingEvidence{},
			}
			if row.Policy == PolicyWaived {
				row.EvidenceWaiverReason = constraint.EvidenceWaiverReason
			}
			if row.Policy == PolicyRequired && len(citations) == 0 {
				row.Missing = append(row.Missing, MissingEvidence{Kind: "citation"})
			}
			for _, citation := range citations {
				if row.Policy == PolicyRequired && len(citation.RunResults) == 0 {
					row.Missing = append(row.Missing, MissingEvidence{ACID: citation.ACID, Kind: "run_result"})
				}
				if citation.Approval.State == "missing" {
					row.Missing = append(row.Missing, MissingEvidence{ACID: citation.ACID, Kind: "dated_approval"})
				}
			}
			rows = append(rows, row)
		}
	}
	slices.SortStableFunc(rows, func(a, b ConstraintEvidence) int {
		return cmp.Or(cmp.Compare(a.SpecID, b.SpecID), cmp.Compare(a.ConstraintID, b.ConstraintID))
	})
	return rows
}
