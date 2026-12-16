// @spec spec-sync
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/Hanalyx/specter/internal/resolver"
)

type selectedSyncOptions struct {
	json, run, strict  bool
	tests, only, level string
}
type syncPhase struct {
	Phase   string `json:"phase"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}
type syncRecorded struct {
	ACID string `json:"ac_id"`
	selectedRun
}
type selectedSyncReport struct {
	Scope       string                    `json:"scope"`
	Target      *checkDefinition          `json:"target,omitempty"`
	Lookup      string                    `json:"target_lookup"`
	Phases      []syncPhase               `json:"phases"`
	Reason      string                    `json:"reason,omitempty"`
	Passed      bool                      `json:"passed"`
	Source      string                    `json:"evidence_source"`
	Policy      *evidencePolicyReport     `json:"coverage_policy,omitempty"`
	Recorded    []syncRecorded            `json:"recorded_results,omitempty"`
	Diagnostics []checker.CheckDiagnostic `json:"diagnostics,omitempty"`
	Execution   selectedExecution         `json:"test_execution"`

	Tier1Evidence []coverage.Tier1Evidence `json:"tier1_evidence,omitempty"`
}

func runSelectedSync(ctx context.Context, args []string, opts selectedSyncOptions) (int, error) {
	r := selectedSyncReport{Scope: strings.Join(args, " "), Lookup: "not_run", Source: "none", Execution: selectedExecution{Tests: []observedGoTest{}, Complete: true}}
	for _, p := range []string{"parse", "resolve", "check", "coverage"} {
		r.Phases = append(r.Phases, syncPhase{Phase: p, Status: "not_run"})
	}
	code := r.validate(ctx, args, opts)
	r.Passed = code == 0
	if opts.json {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			return 1, err
		}
	} else {
		r.print()
	}
	if code == exitDiscovery {
		return code, errDiscovery
	}
	return code, nil
}
func (r *selectedSyncReport) stop(phase int, code int, message string) int {
	r.Reason = message
	if phase >= 0 {
		r.Phases[phase].Status = "failed"
		r.Phases[phase].Message = message
	}
	return code
}
func (r *selectedSyncReport) complete(phase int, message string) {
	r.Phases[phase].Status = "passed"
	r.Phases[phase].Message = message
}
func (r *selectedSyncReport) validate(ctx context.Context, args []string, opts selectedSyncOptions) int {
	target, err := parseTarget(args)
	if err != nil {
		return r.stop(-1, 1, err.Error())
	}
	if target == nil {
		return r.stop(-1, 1, "--run requires a spec or criterion selector")
	}
	if opts.only != "" {
		return r.stop(-1, 1, "scoped sync validates all four phases; omit --only")
	}
	if opts.level != "" && !slices.Contains([]string{"annotation", "threshold", "zero-tolerance"}, opts.level) {
		return r.stop(-1, 1, "invalid coverage strictness "+opts.level)
	}
	m, workspace, err := loadManifestWithNotices()
	if err != nil {
		return r.stop(-1, 1, err.Error())
	}
	var walkErr error
	discovery := discoveryConfig{manifest: m, root: workspace, testRoot: workspace, walkErr: &walkErr}
	paths := discoverSpecs(discovery)
	if walkErr != nil {
		return r.stop(0, exitDiscovery, discoveryMessage(walkErr))
	}
	inputs, specs, problems, bad := parseAllSpecsDetailed(paths)
	if bad {
		reason := "one or more workspace specs failed to parse"
		if len(problems) > 0 {
			reason = fmt.Sprintf("%s: %s", problems[0].File, problems[0].Message)
		}
		return r.stop(0, 1, reason)
	}
	r.complete(0, fmt.Sprintf("%d workspace specs parsed", len(inputs)))
	r.Target, r.Lookup, err = locateTarget(inputs, *target, workspace)
	if err != nil {
		return r.stop(1, 1, err.Error())
	}
	if r.Lookup != "found" {
		return r.stop(1, 1, "ambiguous target "+r.Scope)
	}
	closure := checkTargetInputs(inputs, *target)
	graph := resolver.ResolveSpecs(closure)
	var blockers []string
	for _, d := range graph.Diagnostics {
		if d.Severity == "error" {
			blockers = append(blockers, d.Message)
		}
	}
	if len(blockers) > 0 {
		return r.stop(1, 1, strings.Join(blockers, "; "))
	}
	r.complete(1, "selected dependencies resolved")
	files := map[string]string{}
	var annotations []coverage.AnnotationMatch
	paths = selectTestFiles(opts.tests, discovery)
	if walkErr != nil {
		return r.stop(2, exitDiscovery, discoveryMessage(walkErr))
	}
	for _, path := range paths {
		data, ok := readAnnotationFile(path)
		if !ok {
			if opts.run {
				return r.stop(2, 1, "cannot enumerate fresh evidence from unreadable test file "+path)
			}
			continue
		}
		relative := filepath.ToSlash(discovery.testPath(path))
		files[relative] = string(data)
		matches, open := coverage.ExtractEvidenceAnnotations(string(data), relative)
		if open != nil {
			if opts.run {
				return r.stop(2, 1, fmt.Sprintf("%s:%d: unclosed raw string prevents complete selection", open.File, open.Line))
			}
			fmt.Fprintf(os.Stderr, "warning: %s:%d: unclosed raw string; annotations omitted\n", checkReportText(open.File), open.Line)
		}
		annotations = append(annotations, matches...)
	}
	extra := manifest.DomainTierDiagnostics(specs, m)
	if opts.strict {
		extra = append(extra, checker.TestDiagnostics(files, specs, target, m.GoverningStrictness())...)
	}
	result := checker.CheckSpecs(graph, &checker.CheckOptions{Target: target, Strict: opts.strict || m.Settings.Strict, WarnOnDraft: m.Settings.WarnOnDraft, ExtraDiagnostics: extra})
	r.Diagnostics = result.Diagnostics
	if result.Summary.Errors > 0 {
		return r.stop(2, 1, fmt.Sprintf("%d structural errors", result.Summary.Errors))
	}
	r.complete(2, fmt.Sprintf("%d structural findings", len(result.Diagnostics)))
	node := graph.Nodes[target.SpecID]
	return r.checkEvidence(ctx, resolver.SpecInput{Spec: node.Spec, File: node.File}, *target, workspace, m, opts, files, annotations)
}
func (r *selectedSyncReport) checkEvidence(ctx context.Context, input resolver.SpecInput, target checker.Target, workspace string, m *manifest.Manifest, opts selectedSyncOptions, files map[string]string, annotations []coverage.AnnotationMatch) int {
	level := opts.level
	if level == "" {
		if opts.strict {
			level = "zero-tolerance"
		} else {
			level = m.GoverningStrictness()
		}
	}
	var evidence *coverage.ResultsFile
	var err error
	if opts.run {
		r.Source = "fresh evidence requested"
		var ids []string
		for _, ac := range selectCoverageSpec(input.Spec, target).AcceptanceCriteria {
			ids = append(ids, ac.ID)
		}
		plan, planErr := selectedGoPlan(target.SpecID, ids, annotations, files)
		if planErr != nil {
			return r.stop(3, 1, planErr.Error())
		}
		evidence, err = runSelectedGo(ctx, workspace, target.SpecID, plan, &r.Execution)
		if r.Execution.Invocations > 0 {
			r.Source = "fresh Go invocation"
		}
		if err != nil {
			return r.stop(3, 1, err.Error())
		}
	} else {
		r.Source = "recorded .specter-results.json"
		evidence, err = readSelectedResults(workspace)
		if err != nil {
			return r.stop(3, 1, err.Error())
		}
	}
	projection, code := buildScopedCoverage(input, target, workspace, m, level, annotations, evidence, r.Source)
	r.Policy = &projection.Policy
	r.Tier1Evidence = projection.Tier1Evidence
	if !opts.run {
		for _, row := range projection.Criteria {
			for _, run := range row.Runs {
				r.Recorded = append(r.Recorded, syncRecorded{row.ACID, run})
			}
		}
	}
	if code != 0 {
		reason := "selected coverage policy failed"
		if projection.Stop != nil {
			reason = projection.Stop.Message
		} else if len(projection.Policy.Reasons) > 0 {
			reason = strings.Join(projection.Policy.Reasons, ", ")
		}
		return r.stop(3, code, reason)
	}
	r.complete(3, "selected coverage policy passed")
	return 0
}
func (r *selectedSyncReport) print() {
	printTarget(r.Scope, r.Target)
	fmt.Println("Target lookup", r.Lookup)
	for _, phase := range r.Phases {
		fmt.Printf("%s %s %s\n", phase.Phase, phase.Status, checkReportText(phase.Message))
	}
	for _, d := range r.Diagnostics {
		fmt.Println(checkReportText(formatCheckDiagnostic(d)))
	}
	if r.Reason != "" {
		fmt.Println("Reason", checkReportText(r.Reason))
	}
	fmt.Println("Evidence", r.Source)
	if r.Policy != nil {
		fmt.Printf("Coverage policy %s · %s", checkReportText(r.Policy.Status), checkReportText(r.Policy.Strictness))
		if r.Policy.Threshold != nil {
			fmt.Printf(" · threshold %d%%", *r.Policy.Threshold)
		}
		fmt.Println()
	}
	printTier1Evidence(os.Stdout, r.Tier1Evidence)
	for _, expected := range r.Execution.Expected {
		fmt.Printf("Expected %s %s · %s\n", checkReportText(expected.ACID), checkReportText(expected.Name), checkReportText(expected.File))
	}
	if r.Execution.Invocations > 0 {
		fmt.Printf("Go runner invocations %d\n", r.Execution.Invocations)
	}
	for _, run := range r.Recorded {
		revision := "unknown"
		if run.Revision != nil {
			revision = *run.Revision
		}
		fmt.Printf("%s recorded %s · stream %s · tested revision %s\n", checkReportText(run.ACID), checkReportText(run.Status), checkReportText(run.Stream), checkReportText(revision))
	}
	fmt.Printf("Test execution %d tests run by this command\n", r.Execution.TestsRun)
	for _, test := range r.Execution.Tests {
		kind := "wider"
		if test.Target {
			kind = "target"
		}
		fmt.Printf("%s %s %s %s\n", kind, checkReportText(test.Package), checkReportText(test.Name), test.Outcome)
	}
	if !r.Execution.Complete {
		fmt.Println("Execution observations incomplete; additional outcomes or starts may be unknown.")
	}
	if r.Execution.TestsRun > 0 {
		revision := r.Execution.Revision
		if revision == "" {
			revision = "unknown"
		}
		fmt.Println("Tested revision", checkReportText(revision))
	}
	if r.Passed {
		fmt.Println("Sync PASS")
	} else {
		fmt.Println("Sync FAIL")
	}
}
