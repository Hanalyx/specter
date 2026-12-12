// @spec spec-check
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/resolver"
	"github.com/Hanalyx/specter/internal/schema"
	"github.com/Hanalyx/specter/internal/textfmt"
)

type definitionSource struct {
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
}

type checkDefinition struct {
	Description string           `json:"description"`
	Source      definitionSource `json:"source"`
	References  *[]string        `json:"references_constraints,omitempty"`
}

type structuralReport struct {
	Status         string `json:"status"`
	Lookup         string `json:"target_lookup"`
	Resolution     string `json:"dependency_resolution"`
	Findings       *int   `json:"findings,omitempty"`
	AnnotationScan bool   `json:"annotation_scan"`
	Concrete       bool   `json:"concrete_check"`
}

type scopedCheckReport struct {
	scope      string
	Target     *checkDefinition `json:"target,omitempty"`
	Structural structuralReport `json:"structural_check"`
	Execution  struct {
		TestsRun int `json:"tests_run"`
	} `json:"test_execution"`
}

func newScopedCheckReport(args []string) *scopedCheckReport {
	if len(args) == 0 {
		return nil
	}
	return &scopedCheckReport{
		scope:      strings.Join(args, " "),
		Structural: structuralReport{Status: "not_run", Lookup: "not_run", Resolution: "not_run"},
	}
}

// Only publish a definition when an ID identifies one declaration. The resolver
// and structural checker retain ownership of diagnostics for duplicate IDs.
func locateTarget(inputs []resolver.SpecInput, target checker.Target, root string) (*checkDefinition, string, error) {
	var input *resolver.SpecInput
	for i := range inputs {
		if inputs[i].Spec.ID != target.SpecID {
			continue
		}
		if input != nil {
			return nil, "ambiguous", nil
		}
		input = &inputs[i]
	}
	if input == nil {
		return nil, "not_found", fmt.Errorf("unknown spec %q", target.SpecID)
	}
	file := input.File
	if root != "" && filepath.IsAbs(file) {
		file, _ = filepath.Rel(root, file) // discovered inside this workspace
	}
	s := &input.Spec
	definition := &checkDefinition{
		Description: s.Objective.Summary,
		Source:      definitionSource{File: filepath.ToSlash(file), Line: s.IDLine},
	}
	if target.ACID != "" {
		for _, ac := range s.AcceptanceCriteria {
			if ac.ID != target.ACID {
				continue
			}
			if definition.References != nil {
				return nil, "ambiguous", nil
			}
			definition = criterionDefinition(definition.Source.File, ac)
		}
		if definition.References == nil {
			return nil, "not_found", fmt.Errorf("unknown criterion %q in spec %q", target.ACID, target.SpecID)
		}
	}
	return definition, "found", nil
}

func criterionDefinition(file string, ac schema.AcceptanceCriterion) *checkDefinition {
	references := append([]string{}, ac.ReferencesConstraints...)
	return &checkDefinition{
		Description: ac.Description,
		Source:      definitionSource{File: file, Line: ac.IDLine},
		References:  &references,
	}
}

// Keep prose readable and prevent a selector, definition, path or diagnostic
// from writing control sequences or inserting another row into the report.
func checkReportText(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return textfmt.SingleLine(s)
	}
	return s
}

func printTarget(selector string, target *checkDefinition) {
	fmt.Println(checkReportText(selector))
	if target != nil {
		fmt.Println(checkReportText(target.Description))
		source := checkReportText(target.Source.File)
		if target.Source.Line > 0 {
			source += fmt.Sprintf(":%d", target.Source.Line)
		}
		if target.References != nil {
			citations := strings.Join(*target.References, ", ")
			if citations == "" {
				citations = "none"
			}
			source += " · cites " + checkReportText(citations)
		}
		fmt.Println("Defined in", source)
		fmt.Println()
	}
}

func (report *scopedCheckReport) print() {
	printTarget(report.scope, report.Target)
	s := report.Structural
	lookup := map[string]string{
		"not_run":   "target lookup not run",
		"found":     "target found",
		"not_found": "target not found",
		"ambiguous": "target ambiguous",
	}
	dependencies := map[string]string{
		"not_run":  "dependency resolution not run",
		"resolved": "dependencies resolved",
		"failed":   "dependency resolution failed",
	}
	progress := []string{lookup[s.Lookup], dependencies[s.Resolution]}
	if s.Findings != nil {
		progress = append(progress, fmt.Sprintf("%d %s", *s.Findings, pluralize("finding", *s.Findings)))
	}
	fmt.Printf("Structural check %s · %s\n", strings.ToUpper(strings.ReplaceAll(s.Status, "_", " ")), strings.Join(progress, ", "))
	var optional []string
	if s.AnnotationScan {
		optional = append(optional, "annotation scan")
	}
	if s.Concrete {
		optional = append(optional, "concrete examples")
	}
	if len(optional) > 0 {
		fmt.Println("Optional checks", strings.Join(optional, ", "))
	}
	fmt.Printf("Test execution %d tests run by this command\n", report.Execution.TestsRun)
}
