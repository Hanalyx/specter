// @spec spec-check
package main

import (
	"fmt"
	"strings"

	"github.com/Hanalyx/specter/internal/annotation"
	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/resolver"
)

func parseCheckTarget(args []string) (*checker.Target, error) {
	if len(args) == 0 {
		return nil, nil
	}
	spec, ac, qualified := strings.Cut(args[0], ":")
	if len(args) != 1 || !annotation.ValidSpecID(spec) || (qualified && !annotation.ValidACID(ac)) {
		return nil, fmt.Errorf("expected one spec-id or spec-id:AC-id, got %q", args)
	}
	return &checker.Target{SpecID: spec, ACID: ac}, nil
}

// Resolve only the target's transitive dependencies. Filtering an already
// resolved graph could drop a relevant cycle when unrelated cycles reach
// the resolver's global diagnostic cap. Retain duplicate declarations so
// the resolver can still report ambiguous IDs.
func checkTargetInputs(inputs []resolver.SpecInput, target checker.Target) ([]resolver.SpecInput, error) {
	dependencies := make(map[string][]string)
	foundSpec := false
	foundAC := false
	for _, input := range inputs {
		s := &input.Spec
		for _, dep := range s.DependsOn {
			dependencies[s.ID] = append(dependencies[s.ID], dep.SpecID)
		}
		if s.ID == target.SpecID {
			foundSpec = true
			for _, ac := range s.AcceptanceCriteria {
				if ac.ID == target.ACID {
					foundAC = true
				}
			}
		}
	}
	if !foundSpec {
		return nil, fmt.Errorf("unknown spec %q", target.SpecID)
	}
	if target.ACID != "" && !foundAC {
		return nil, fmt.Errorf("unknown criterion %q in spec %q", target.ACID, target.SpecID)
	}

	selected := map[string]bool{target.SpecID: true}
	queue := []string{target.SpecID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, dep := range dependencies[id] {
			if !selected[dep] {
				selected[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	var result []resolver.SpecInput
	for _, input := range inputs {
		if selected[input.Spec.ID] {
			result = append(result, input)
		}
	}
	return result, nil
}
