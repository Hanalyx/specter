// @spec spec-coverage
package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/Hanalyx/specter/internal/resolver"
	"github.com/Hanalyx/specter/internal/schema"
)

type selectedCoverageOptions struct {
	json, strict, constraints, failing bool
	tests, domain, strictness          string
}

type evidencePolicyReport struct {
	Strictness string   `json:"strictness,omitempty"`
	Status     string   `json:"status"`
	Threshold  *int     `json:"threshold,omitempty"`
	Reasons    []string `json:"reasons,omitempty"`
}

type selectedRun struct {
	Status   string  `json:"status"`
	Stream   string  `json:"stream"`
	Source   string  `json:"source"`
	Revision *string `json:"tested_revision"`
}

type selectedCriterionEvidence struct {
	ACID string `json:"ac_id"`
	*checkDefinition
	LinkedTests  []coverage.AnnotationLocation `json:"linked_tests"`
	Runs         []selectedRun                 `json:"recorded_results"`
	PolicyStatus string                        `json:"policy_status"`
	Missing      []string                      `json:"missing"`
}

type scopedCoverage struct {
	Scope     string                      `json:"scope"`
	Target    *checkDefinition            `json:"target,omitempty"`
	Policy    evidencePolicyReport        `json:"policy"`
	Criteria  []selectedCriterionEvidence `json:"criteria"`
	Execution struct {
		TestsRun int `json:"tests_run"`
	} `json:"test_execution"`
	Tier1Evidence []coverage.Tier1Evidence      `json:"tier1_evidence,omitempty"`
	Stop          *coverage.StopReason          `json:"stop_reason,omitempty"`
	Constraints   []coverage.ConstraintEvidence `json:"constraints,omitzero"`
	failing       bool
}

func newScopedCoverage(scope string) *scopedCoverage {
	return &scopedCoverage{Scope: scope, Criteria: []selectedCriterionEvidence{}, Policy: evidencePolicyReport{Status: "not_measured"}}
}
func (r *scopedCoverage) refuse(kind coverage.StopKind, message string) (*scopedCoverage, int) {
	r.Stop = &coverage.StopReason{Kind: kind, Message: message}
	return r, 1
}

// Read only the workspace artifact, including when invoked from a subdirectory.
// An unreadable, empty or malformed artifact cannot certify a result.
func readSelectedResults(workspace string) (*coverage.ResultsFile, error) {
	data, err := readBoundedRegularFile(filepath.Join(workspace, ".specter-results.json"), coverage.MaxResultsFileBytes)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf(".specter-results.json is empty")
	}
	return coverage.ParseResultsFile(data)
}

func runSelectedCoverage(args []string, opts selectedCoverageOptions) error {
	r, code := loadSelectedCoverage(args, opts)
	r.failing = opts.failing
	return renderCoverageResult(os.Stdout, opts.json, nil, &coverageGateInputs{selected: r, selectedCode: code}, nil)
}

func loadSelectedCoverage(args []string, opts selectedCoverageOptions) (*scopedCoverage, int) {
	r := newScopedCoverage(strings.Join(args, " "))
	t, err := parseTarget(args)
	if err != nil {
		return r.refuse(coverage.StopUnknownScope, err.Error())
	}
	m, root, err := loadManifestWithNotices()
	if err != nil {
		return r.refuse(coverage.StopManifestError, err.Error())
	}
	if opts.domain != "" && !opts.strict {
		return r.refuse(coverage.StopInvalidFlag, "--scope requires --strict")
	}
	var walkErr error
	discovery := discoveryConfig{manifest: m, root: root, testRoot: root, walkErr: &walkErr}
	files := discoverSpecs(discovery)
	if walkErr != nil {
		r.Stop = &coverage.StopReason{Kind: coverage.StopUnmetPrecondition, Message: discoveryMessage(walkErr)}
		return r, exitDiscovery
	}
	inputs, _, bad := parseAllSpecs(files)
	if bad {
		return r.refuse(coverage.StopUnmetPrecondition, "one or more specs failed to parse")
	}
	target, status, err := locateTarget(inputs, *t, root)
	if err != nil {
		return r.refuse(coverage.StopUnknownScope, err.Error())
	}
	if status != "found" {
		return r.refuse(coverage.StopUnknownScope, "ambiguous selection "+r.Scope)
	}
	r.Target = target
	if opts.domain != "" {
		domain, exists := m.Domains[opts.domain]
		if !exists || !slices.Contains(domain.Specs, t.SpecID) {
			return r.refuse(coverage.StopUnknownScope, fmt.Sprintf("domain %q does not select %s", opts.domain, t.SpecID))
		}
	}
	level := opts.strictness
	if level == "" {
		level = m.GoverningStrictness()
	}
	switch level {
	case "annotation", "threshold", "zero-tolerance":
	default:
		return r.refuse(coverage.StopInvalidFlag, "unknown strictness "+level)
	}
	r.Policy.Strictness = level
	if opts.strict && level == "annotation" {
		return r.refuse(coverage.StopInvalidFlag, "--strict requires threshold or zero-tolerance strictness")
	}
	annotations, err := readSelectedAnnotations(opts.tests, discovery)
	if err != nil {
		r.Stop = &coverage.StopReason{Kind: coverage.StopUnmetPrecondition, Message: discoveryMessage(err)}
		return r, exitDiscovery
	}
	results, err := readSelectedResults(root)
	if err != nil {
		return r.refuse(coverage.StopUnmetPrecondition, "could not read .specter-results.json: "+err.Error())
	}
	for _, input := range inputs {
		if input.Spec.ID == t.SpecID {
			r, code := buildScopedCoverage(input, *t, root, m, level, annotations, results, ".specter-results.json")
			if opts.constraints {
				r.Constraints = coverage.BuildConstraintEvidence([]schema.SpecAST{selectCoverageSpec(input.Spec, *t)}, annotations, results)
			}
			return r, code
		}
	}
	return r.refuse(coverage.StopUnknownScope, "unknown selection "+r.Scope)
}

func readSelectedAnnotations(testsGlob string, discovery discoveryConfig) ([]coverage.AnnotationMatch, error) {
	var walkErr error
	discovery.testRoot = discovery.root
	discovery.walkErr = &walkErr
	files := selectTestFiles(testsGlob, discovery)
	if walkErr != nil {
		return nil, walkErr
	}
	var annotations []coverage.AnnotationMatch
	for _, file := range files {
		data, ok := readAnnotationFile(file)
		if !ok {
			continue
		}
		matches, open := coverage.ExtractEvidenceAnnotations(string(data), filepath.ToSlash(discovery.testPath(file)))
		if open != nil {
			fmt.Fprintf(os.Stderr, "warning: %s:%d: unclosed raw string; annotations omitted\n", checkReportText(open.File), open.Line)
		}
		annotations = append(annotations, matches...)
	}
	return annotations, nil
}

// Limit the classification and threshold denominator to the chosen criteria.
// Preserve the original parsed spec, including explicitly declared thresholds.
func selectCoverageSpec(spec schema.SpecAST, t checker.Target) schema.SpecAST {
	if t.ACID == "" {
		return spec
	}
	for _, ac := range spec.AcceptanceCriteria {
		if ac.ID == t.ACID {
			spec.AcceptanceCriteria = []schema.AcceptanceCriterion{ac}
			var constraints []schema.Constraint
			for _, c := range spec.Constraints {
				if slices.Contains(ac.ReferencesConstraints, c.ID) {
					constraints = append(constraints, c)
				}
			}
			spec.Constraints = constraints
			return spec
		}
	}
	spec.AcceptanceCriteria = nil
	return spec
}

// The input is the uniquely located spec. Results may be from a saved artifact
// or supplied in memory by a runner. Source describes those results.
func buildScopedCoverage(input resolver.SpecInput, t checker.Target, workspace string, m *manifest.Manifest, strictness string, annotations []coverage.AnnotationMatch, results *coverage.ResultsFile, evidenceSource string) (*scopedCoverage, int) {
	selector := t.SpecID
	if t.ACID != "" {
		selector += ":" + t.ACID
	}
	r := newScopedCoverage(selector)
	inputs := []resolver.SpecInput{input}
	definition, lookup, err := locateTarget(inputs, t, workspace)
	if err != nil {
		return r.refuse(coverage.StopUnknownScope, err.Error())
	}
	if lookup != "found" {
		return r.refuse(coverage.StopUnknownScope, "ambiguous selection "+selector)
	}
	r.Target = definition
	spec := selectCoverageSpec(input.Spec, t)
	selected := []schema.SpecAST{spec}
	definitions := make(map[string]*checkDefinition, len(spec.AcceptanceCriteria))
	for _, ac := range spec.AcceptanceCriteria {
		if definitions[ac.ID] != nil {
			return r.refuse(coverage.StopUnknownScope, "ambiguous criterion "+ac.ID+" in "+t.SpecID)
		}
		definitions[ac.ID] = criterionDefinition(r.Target.Source.File, ac)
	}
	res := coverage.Resolve(m, strictness, nil, selected, annotations, m.CoverageThresholds(), results)
	r.Policy.Strictness = res.Strictness
	links := map[string][]coverage.AnnotationLocation{}
	for _, a := range annotations {
		if a.SpecID != t.SpecID {
			continue
		}
		for _, id := range a.ACIDs {
			links[id] = append(links[id], coverage.AnnotationLocation{Path: a.File, Line: a.Lines[id]})
		}
	}
	outcomes := map[string][]selectedRun{}
	var gateResults coverage.ResultsFile
	if results != nil {
		for _, entry := range results.Results {
			if entry.SpecID != t.SpecID || definitions[entry.ACID] == nil {
				continue
			}
			gateResults.Results = append(gateResults.Results, entry)
			outcome := selectedRun{Status: entry.StatusOf(), Stream: entry.StreamOf(), Source: evidenceSource}
			if entry.TestedRevision != "" {
				outcome.Revision = &entry.TestedRevision
			}
			outcomes[entry.ACID] = append(outcomes[entry.ACID], outcome)
		}
	}
	for _, verdict := range res.Verdicts {
		row := selectedCriterionEvidence{
			ACID:            verdict.ACID,
			checkDefinition: definitions[verdict.ACID],
			PolicyStatus:    verdict.Row(res.Mode, res.MissingResults).Status,
			LinkedTests:     append([]coverage.AnnotationLocation{}, links[verdict.ACID]...),
			Runs:            append([]selectedRun{}, outcomes[verdict.ACID]...),
			Missing:         []string{},
		}
		slices.SortFunc(row.LinkedTests, func(a, b coverage.AnnotationLocation) int {
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
		})
		row.LinkedTests = slices.Compact(row.LinkedTests)
		slices.SortStableFunc(row.Runs, func(a, b selectedRun) int {
			return cmp.Or(cmp.Compare(a.Stream, b.Stream), cmp.Compare(a.Status, b.Status))
		})
		if len(row.LinkedTests) == 0 {
			row.Missing = append(row.Missing, "linked_test")
		}
		if len(row.Runs) == 0 {
			row.Missing = append(row.Missing, "recorded_result")
		}
		r.Criteria = append(r.Criteria, row)
	}
	if res.Mode.ZeroTolerance && len(annotations) == 0 {
		for i := range r.Criteria {
			r.Criteria[i].PolicyStatus = "not_measured"
		}
		return r.refuse(coverage.StopUnmetPrecondition, "zero-tolerance strictness requires at least one annotated test file")
	}
	if res.MissingResults {
		return r.refuse(coverage.StopUnmetPrecondition, res.MissingResultsHint(true, m.HasAnnotationPolicy()))
	}
	r.Tier1Evidence = res.Report.Tier1Evidence
	if len(res.Report.Entries) > 0 {
		r.Policy.Threshold = &res.Report.Entries[0].Threshold
	}
	violations, code := decideCoverageGates(res.Report, selected, &gateResults, m, res.Strictness)
	r.Policy.Status = "pass"
	if code != 0 {
		r.Policy.Status = "fail"
	}
	for _, v := range violations {
		r.Policy.Reasons = append(r.Policy.Reasons, v.Phase)
	}
	return r, code
}

func printTier1Evidence(w io.Writer, rows []coverage.Tier1Evidence) {
	for _, row := range rows {
		fmt.Fprintf(w, "Tier 1 %s · linked critical ACs %d/%d · recorded passes %d/%d\n",
			checkReportText(row.SpecID), row.CriticalLinked, row.CriticalTotal, row.CriticalPassed, row.CriticalTotal)
		if row.WeakThreshold {
			fmt.Fprintf(w, "  Warning: %s sets the threshold to %d%%, below the recommended 100%%.\n", row.ThresholdSource, row.Threshold)
		}
	}
}

func (r *scopedCoverage) print() {
	printTarget(r.Scope, r.Target)
	fmt.Printf("Coverage policy %s", strings.ToUpper(strings.ReplaceAll(r.Policy.Status, "_", " ")))
	if r.Policy.Strictness != "" {
		fmt.Print(" · ", checkReportText(r.Policy.Strictness))
	}
	if r.Policy.Threshold != nil {
		fmt.Printf(" · threshold %d%%", *r.Policy.Threshold)
	}
	fmt.Println()
	if r.Stop != nil {
		fmt.Println(checkReportText(r.Stop.Message))
	}
	for _, reason := range r.Policy.Reasons {
		fmt.Println(checkReportText(reason))
	}
	printTier1Evidence(os.Stdout, r.Tier1Evidence)
	specID, _, acSelected := strings.Cut(r.Scope, ":")
	for _, row := range r.Criteria {
		if r.failing && row.PolicyStatus == "covered" {
			continue
		}
		fmt.Println()
		if !acSelected {
			printTarget(specID+":"+row.ACID, row.checkDefinition)
		}
		fmt.Println("Criterion coverage", row.PolicyStatus)
		if len(row.LinkedTests) == 0 {
			fmt.Println("Linked tests none")
		}
		for _, link := range row.LinkedTests {
			path := checkReportText(link.Path)
			if link.Line > 0 {
				path += fmt.Sprintf(":%d", link.Line)
			}
			fmt.Println("Linked test", path)
		}
		if len(row.Runs) == 0 {
			fmt.Println("Recorded evidence no recorded result")
		}
		for _, run := range row.Runs {
			revision := "unknown"
			if run.Revision != nil {
				revision = checkReportText(*run.Revision)
			}
			fmt.Printf("Recorded %s · stream %s · %s · tested revision %s\n", checkReportText(run.Status), checkReportText(run.Stream), checkReportText(run.Source), revision)
		}
	}
	if r.Constraints != nil {
		printConstraintEvidence(os.Stdout, r.Constraints)
	}
	fmt.Printf("Test execution %d tests run by this command\n", r.Execution.TestsRun)
}
