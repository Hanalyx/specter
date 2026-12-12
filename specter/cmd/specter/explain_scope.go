// @spec spec-explain
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/reverse"
	"github.com/Hanalyx/specter/internal/schema"
)

type explainScope struct {
	Scope          string               `json:"scope"`
	Lookup         string               `json:"target_lookup"`
	Target         *checkDefinition     `json:"target,omitempty"`
	Implementation *implementationLinks `json:"implementation,omitempty"`
	TestExecution  struct {
		TestsRun int `json:"tests_run"`
	} `json:"test_execution"`
}

type implementationLinks struct {
	Status    string                   `json:"status"`
	Locations []implementationLocation `json:"locations"`
}

type implementationLocation struct {
	definitionSource
	Evidence string `json:"evidence"`
}

func (report explainScope) print() {
	printTarget(report.Scope, report.Target)
	if report.Target == nil {
		fmt.Println("Target lookup:", report.Lookup)
	}
	if impl := report.Implementation; impl != nil {
		fmt.Println("Implementation:", impl.Status)
		for _, loc := range impl.Locations {
			fmt.Printf("  %s:%d (%s)\n", checkReportText(loc.File), loc.Line, loc.Evidence)
		}
	}
	fmt.Printf("Test execution %d tests run by this command\n\n", report.TestExecution.TestsRun)
}

func (report explainScope) refuseExplainLookup(jsonOutput bool, count int, message string, details ...string) error {
	refusal := coverageRefusal(false, coverage.StopUnknownScope, checkReportText(message), count, details...)
	if !jsonOutput {
		report.print()
	} else {
		doc := struct {
			*coverage.CoverageReport
			explainScope
		}{refusal, report}
		if err := json.NewEncoder(os.Stdout).Encode(doc); err != nil {
			return err
		}
	}
	return errSilent
}

func implementationEvidence(workspace string, spec *schema.SpecAST, acID string, tests []string, discovery discoveryConfig) *implementationLinks {
	result := &implementationLinks{Status: "unknown", Locations: []implementationLocation{}}
	if spec.GeneratedFrom == nil || spec.GeneratedFrom.SourceFile == "" {
		return result
	}
	path := filepath.Clean(filepath.FromSlash(spec.GeneratedFrom.SourceFile))
	source := filepath.ToSlash(path)
	for _, test := range tests {
		if filepath.Clean(discovery.testPath(test)) == path {
			return result
		}
	}
	if slices.ContainsFunc(spec.GeneratedFrom.TestFiles, func(name string) bool { return filepath.Clean(filepath.FromSlash(name)) == path }) {
		return result
	}
	var adapter reverse.Adapter
	switch filepath.Ext(source) {
	case ".go":
		adapter = &reverse.GoAdapter{}
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		adapter = &reverse.TypeScriptAdapter{}
	case ".py":
		adapter = &reverse.PythonAdapter{}
	default:
		result.Status = "unavailable"
		return result
	}
	if adapter.IsTestFile("/" + source) {
		return result
	}
	data, ok := readImplementationSource(workspace, path)
	if !ok {
		result.Status = "unavailable"
		return result
	}
	matches, incomplete := coverage.ExtractEvidenceAnnotations(string(data), source)
	if incomplete != nil {
		result.Status = "unavailable"
		return result
	}
	for _, match := range matches {
		if line := match.Lines[acID]; match.SpecID == spec.ID && line > 0 {
			result.Status = "linked"
			result.Locations = append(result.Locations, implementationLocation{
				definitionSource{File: source, Line: line}, "@spec " + spec.ID + " / @ac " + acID,
			})
		}
	}
	result.Locations = slices.Compact(result.Locations) // repeated tokens on the same source line
	return result
}

// Source provenance names a workspace file. Refuse links in this path so a
// test or an external file cannot become source evidence through a second name.
func readImplementationSource(workspace, path string) ([]byte, bool) {
	if !filepath.IsLocal(path) {
		return nil, false
	}
	if workspace == "" {
		workspace = "."
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, false
	}
	defer func() { _ = root.Close() }()
	for name := path; name != "."; name = filepath.Dir(name) {
		info, err := root.Lstat(name)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil, false
		}
	}
	f, err := root.OpenFile(path, os.O_RDONLY|annotationNonblock, 0)
	if err != nil {
		return nil, false
	}
	data, err := readBoundedHandle(f, checker.MaxTestFileBytes)
	return data, err == nil
}
