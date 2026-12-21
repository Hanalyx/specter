// @spec spec-check
package checker

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strconv"

	"github.com/Hanalyx/specter/internal/schema"
)

// ExampleFinding is present only on a comparison. Its line numbers refer to
// the validated YAML, including keys inherited through aliases.
type ExampleFinding struct {
	ACID           string               `json:"ac_id,omitempty"`
	Status         string               `json:"status"`
	Target         schema.ExampleTarget `json:"target"`
	Expected       expectedInteger      `json:"expected"`
	Observed       *exampleValue        `json:"observed,omitempty"`
	Outcome        string               `json:"outcome,omitempty"`
	AppliesTo      string               `json:"applies_to,omitempty"`
	Line           int                  `json:"line,omitempty"`
	ConstraintLine int                  `json:"constraint_line,omitempty"`
}

type expectedInteger struct {
	Type    string `json:"type"`
	Minimum *int64 `json:"minimum,omitempty"`
	Maximum *int64 `json:"maximum,omitempty"`
}

type exampleValue struct {
	Present bool            `json:"present"`
	Type    string          `json:"type,omitempty"`
	Value   json.RawMessage `json:"value,omitempty"`
}

func checkExamples(spec *schema.SpecAST, scope *Target) []CheckDiagnostic {
	if scope != nil && scope.SpecID != spec.ID {
		return nil
	}
	single := scope != nil && scope.ACID != ""
	var out []CheckDiagnostic
	rules := make(map[string]schema.Constraint)
	for _, c := range spec.Constraints {
		if c.Comparison != nil {
			rules[c.ID] = c
		}
	}
	if len(rules) == 0 {
		return nil
	}
	applicable := make(map[string]bool)
	for i := range spec.AcceptanceCriteria {
		ac := &spec.AcceptanceCriteria[i]
		if single && scope.ACID != ac.ID {
			continue
		}
		seen := map[string]bool{}
		for _, ref := range ac.ReferencesConstraints {
			c, ok := rules[ref]
			if !ok || seen[ref] {
				continue
			}
			seen[ref] = true
			d := compareExample(spec.ID, c, ac)
			if d.Status != "inapplicable" {
				applicable[ref] = true
			}
			out = append(out, d)
		}
	}
	if !single {
		for _, c := range spec.Constraints {
			if c.Comparison != nil && !applicable[c.ID] {
				out = append(out, compareExample(spec.ID, c, nil))
			}
		}
	}
	return out
}

func compareExample(spec string, c schema.Constraint, ac *schema.AcceptanceCriterion) CheckDiagnostic {
	b := c.Comparison
	f := &ExampleFinding{Status: "no_applicable_examples", Target: b.Target, Expected: expectedInteger{b.Type, b.Minimum, b.Maximum}, AppliesTo: b.AppliesTo, Line: c.IDLine, ConstraintLine: c.IDLine}
	var subject Target
	if ac != nil {
		subject = Target{SpecID: spec, ACID: ac.ID}
		f.ACID = ac.ID
		f.Outcome = ac.Outcome
		f.Line = ac.IDLine
		switch {
		case b.AppliesTo != "" && ac.Outcome == "":
			f.Status = "unevaluable"
		case b.AppliesTo != "" && ac.Outcome != b.AppliesTo:
			f.Status = "inapplicable"
		default:
			if line := ac.ComparisonLines[c.ID]; line > 0 {
				f.Line = line
			}
			values := ac.ExpectedOutput
			if b.Target.Source == "inputs" {
				values = ac.Inputs
			}
			value, ok := values[b.Target.Key]
			f.Observed, f.Status = evaluateInteger(value, ok, b)
		}
	}
	severity := "error"
	if f.Status == "satisfied" || f.Status == "inapplicable" {
		severity = "info"
	}
	return CheckDiagnostic{Kind: "example_comparison", Severity: severity, SpecID: spec, ConstraintID: c.ID, ExampleFinding: f, subject: subject, Message: f.message()}
}

func evaluateInteger(value any, present bool, b *schema.IntegerComparison) (*exampleValue, string) {
	o := &exampleValue{Present: present}
	if !present {
		return o, "unevaluable"
	}
	raw, err := json.Marshal(value)
	if err != nil {
		o.Type = "non-JSON"
		return o, "unevaluable"
	}
	o.Value = raw
	switch v := value.(type) {
	case nil:
		o.Type = "null"
	case string:
		o.Type = "string"
	case bool:
		o.Type = "boolean"
	case []any:
		o.Type = "array"
	case int, int64, uint64, float64, json.Number:
		// Compare native integers without a lossy conversion to float64.
		n := new(big.Int)
		switch x := v.(type) {
		case json.Number:
			value, whole, overflow := schema.DecimalInt64(x)
			if !whole {
				o.Type = "number"
				return o, "unevaluable"
			}
			if overflow {
				o.Type = "integer"
				if value < 0 && b.Minimum != nil || value > 0 && b.Maximum != nil {
					return o, "violated"
				}
				return o, "satisfied"
			}
			n.SetInt64(value)
		case int:
			n.SetInt64(int64(x))
		case int64:
			n.SetInt64(x)
		case uint64:
			n.SetUint64(x)
		case float64:
			if math.Trunc(x) != x {
				o.Type = "number"
				return o, "unevaluable"
			}
			big.NewFloat(x).Int(n)
		}
		o.Type = "integer"
		if b.Minimum != nil && n.Cmp(big.NewInt(*b.Minimum)) < 0 || b.Maximum != nil && n.Cmp(big.NewInt(*b.Maximum)) > 0 {
			return o, "violated"
		}
		return o, "satisfied"
	default:
		o.Type = "object"
	}
	return o, "unevaluable"
}

func (f *ExampleFinding) message() string {
	msg := f.Status
	if f.ACID != "" {
		msg = f.ACID + " " + msg
	}
	key := strconv.Quote(f.Target.Key)
	msg += " " + f.Target.Source + "." + key[1:len(key)-1] + " expected integer"
	if f.Expected.Minimum != nil {
		msg += fmt.Sprintf(" >= %d", *f.Expected.Minimum)
	}
	if f.Expected.Maximum != nil {
		msg += fmt.Sprintf(" <= %d", *f.Expected.Maximum)
	}
	if f.AppliesTo != "" {
		msg += " applies_to=" + f.AppliesTo
	}
	if f.Outcome != "" {
		msg += " outcome=" + f.Outcome
	} else if f.ACID != "" && f.AppliesTo != "" {
		msg += " missing outcome"
	}
	if o := f.Observed; o != nil {
		if !o.Present {
			return msg + " missing key"
		}
		msg += " observed " + o.Type + " " + string(o.Value)
	}
	return msg
}
