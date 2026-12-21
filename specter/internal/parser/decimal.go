// @spec spec-parse
package parser

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Hanalyx/specter/internal/schema"
	"gopkg.in/yaml.v3"
)

// yaml.v3 decodes decimals through float64. Retain the written number for
// comparisons, normalizing only YAML syntax JSON cannot represent directly.
func decimal(node *yaml.Node) (json.Number, bool) {
	if node == nil || node.ShortTag() != "!!float" {
		return "", false
	}
	s := strings.ReplaceAll(node.Value, "_", "")
	s = strings.TrimPrefix(s, "+")
	s, negative := strings.CutPrefix(s, "-")
	suffix := ""
	if i := strings.IndexAny(s, "Ee"); i >= 0 {
		s, suffix = s[:i], s[i:]
	}
	integer, fraction, hasPoint := strings.Cut(s, ".")
	integer = strings.TrimLeft(integer, "0")
	if integer == "" {
		integer = "0"
	}
	if hasPoint && fraction != "" {
		integer += "." + fraction
	}
	if negative {
		integer = "-" + integer
	}
	value := integer + suffix
	return json.Number(value), json.Valid([]byte(value))
}

func exactBounds(root *yaml.Node, spec *schema.SpecAST) []ParseError {
	_, specNode := sourceField(root, "spec")
	_, list := sourceField(specNode, "constraints")
	ids := make(map[string]int)
	for _, c := range spec.Constraints {
		ids[c.ID]++
	}
	var errs []ParseError
	for i, c := range spec.Constraints {
		if c.Comparison == nil {
			continue
		}
		path := fmt.Sprintf("spec.constraints[%d].comparison", i)
		if ids[c.ID] > 1 {
			errs = append(errs, ParseError{Path: path, Type: "validation", Message: "ambiguous comparison constraint ID " + c.ID})
		}
		if list == nil || i >= len(list.Content) {
			continue
		}
		_, rule := sourceField(list.Content[i], "comparison")
		for _, bound := range []struct {
			name string
			dest *int64
		}{{"minimum", c.Comparison.Minimum}, {"maximum", c.Comparison.Maximum}} {
			if bound.dest == nil {
				continue
			}
			line, node := sourceField(rule, bound.name)
			if num, ok := decimal(node); ok {
				n, whole, overflow := schema.DecimalInt64(num)
				if !whole || overflow {
					errs = append(errs, ParseError{Path: path + "." + bound.name, Type: "validation", Line: line, Message: "expected a signed 64-bit integer"})
				} else {
					*bound.dest = n
				}
			}
		}
	}
	return errs
}
