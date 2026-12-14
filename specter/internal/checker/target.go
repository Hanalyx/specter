// @spec spec-check
package checker

// Target selects a spec or one of its acceptance criteria.
type Target struct {
	SpecID string
	ACID   string
}

// includes uses the location supplied by the rule that produced the finding.
// Some rules attach to the whole spec (for example, a draft status warning).
// An orphan constraint, by definition, is not referenced by any criterion.
func (t Target) includes(d CheckDiagnostic) bool {
	spec := d.SpecID
	if d.subject.SpecID != "" {
		spec = d.subject.SpecID
	}
	if spec != t.SpecID {
		return false
	}
	if t.ACID == "" {
		return true
	}
	if d.Kind == "orphan_constraint" {
		return false
	}
	return d.subject.ACID == "" || d.subject.ACID == t.ACID
}
