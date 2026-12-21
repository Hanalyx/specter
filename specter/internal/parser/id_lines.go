package parser

import (
	"github.com/Hanalyx/specter/internal/schema"
	"gopkg.in/yaml.v3"
)

// Record the keys that supplied each validated ID. Sequence positions match
// the typed criteria even when several entries reuse the same YAML mapping.
func recordIDLines(root *yaml.Node, spec *schema.SpecAST) {
	_, specNode := sourceField(root, "spec")
	spec.IDLine, _ = sourceField(specNode, "id")
	_, constraints := sourceField(specNode, "constraints")
	rules := make(map[string]*schema.IntegerComparison)
	if constraints != nil && len(constraints.Content) == len(spec.Constraints) {
		for i, c := range constraints.Content {
			constraint := &spec.Constraints[i]
			if constraint.Comparison != nil {
				constraint.IDLine, _ = sourceField(c, "id")
				rules[constraint.ID] = constraint.Comparison
			}
		}
	}
	_, criteria := sourceField(specNode, "acceptance_criteria")
	if criteria == nil || len(criteria.Content) != len(spec.AcceptanceCriteria) {
		return
	}
	for i, criterion := range criteria.Content {
		ac := &spec.AcceptanceCriteria[i]
		ac.IDLine, _ = sourceField(criterion, "id")
		for _, id := range ac.ReferencesConstraints {
			b := rules[id]
			if b == nil {
				continue
			}
			_, obj := sourceField(criterion, b.Target.Source)
			if line, node := sourceField(obj, b.Target.Key); line != 0 {
				if num, ok := decimal(node); ok {
					values := ac.ExpectedOutput
					if b.Target.Source == "inputs" {
						values = ac.Inputs
					}
					if _, ok := values[b.Target.Key].(float64); ok {
						values[b.Target.Key] = num
					}
				}
				if ac.ComparisonLines == nil {
					ac.ComparisonLines = map[string]int{}
				}
				ac.ComparisonLines[id] = line
			}
		}
	}
}

// sourceField follows the same precedence as a decoded YAML mapping. An
// explicit key wins over every merge, and earlier merged mappings win over
// later ones. Only validated documents reach this lookup.
func sourceField(mapping *yaml.Node, name string) (line int, value *yaml.Node) {
	mapping = sourceNode(mapping)
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return 0, nil
	}
	var merge *yaml.Node
	for i := 0; i < len(mapping.Content); i += 2 {
		key, val := mapping.Content[i], mapping.Content[i+1]
		if key.ShortTag() == "!!merge" {
			merge = sourceNode(val)
			continue
		}
		field := sourceNode(key).Value
		if key.ShortTag() == "!!binary" {
			// yaml.v3 decodes a binary mapping key before looking up its field.
			_ = key.Decode(&field)
		}
		if field == name {
			return key.Line, sourceNode(val)
		}
	}
	if merge == nil {
		return 0, nil
	}
	if merge.Kind == yaml.SequenceNode {
		for _, entry := range merge.Content {
			if line, value := sourceField(entry, name); value != nil {
				return line, value
			}
		}
		return 0, nil
	}
	return sourceField(merge, name)
}

func sourceNode(node *yaml.Node) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}
