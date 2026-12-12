package main

import (
	"fmt"
	"strings"
	"testing"
)

// A distinct AC may have a recorded pass without an annotating file. The
// linked high-priority AC checks that the critical denominator stays at three.
func tierOneWorkspace(t *testing.T, specThreshold, manifestThreshold, mode string) string {
	t.Helper()
	dir := t.TempDir()
	spec := minimalValidSpec("purchase", 1, "AC-01", "AC-02", "AC-03", "AC-04")
	spec = strings.Replace(spec, "priority: high", "priority: critical", 3)
	if specThreshold != "" {
		spec += "  coverage_threshold: " + specThreshold + "\n"
	}
	writeSpec(t, dir, "purchase.spec.yaml", spec)
	settings := "system: {name: demo}\nsettings:\n  strictness: " + mode + "\n"
	if manifestThreshold != "" {
		settings += "  coverage: {tier1: " + manifestThreshold + "}\n"
	}
	writeManifest(t, dir, settings)
	writeAnnotatedTestFile(t, dir, "purchase_test.go", "purchase", []string{"AC-01", "AC-01", "AC-02", "AC-04"})
	return dir
}

func tierOneResults(t *testing.T, dir, nonpass string) {
	t.Helper()
	writeResultsJSON(t, dir, fmt.Sprintf(`{"results":[
		{"spec_id":"purchase","ac_id":"AC-01","status":"passed"},
		{"spec_id":"purchase","ac_id":"AC-02","status":"passed","stream":"unit"},
		{"spec_id":"purchase","ac_id":"AC-02","status":%q,"stream":"integration"},
		{"spec_id":"purchase","ac_id":"AC-03","status":"passed"},
		{"spec_id":"purchase","ac_id":"AC-04","status":"passed"}
	]}`, nonpass))
}

type tierOneEvidenceWant struct {
	total, linked, passed int
	threshold             int
	source                string
}

// Exercise the normal command and its JSON renderer. The integer result stays
// observable even when the warning identifies missing critical evidence.
func checkTierOneEvidence(t *testing.T, dir string, exit int, want *tierOneEvidenceWant, args ...string) {
	t.Helper()
	out, stderr, code := runCLISplit(t, dir, args...)
	if code != exit {
		t.Fatalf("%v: exit %d, want %d\n%s%s", args, code, exit, out, stderr)
	}
	text := out + stderr
	jsonOut, jsonErr, jsonCode := runCLISplit(t, dir, append(args, "--json")...)
	if jsonCode != exit {
		t.Fatalf("%v --json: exit %d, want %d\n%s%s", args, jsonCode, exit, jsonOut, jsonErr)
	}
	doc := evidenceDoc(t, jsonOut)
	rows, exists := doc["tier1_evidence"]
	if want == nil {
		if exists || strings.Contains(strings.ToLower(text), "linked critical acs") {
			t.Fatalf("%v unexpectedly reported Tier 1 evidence: %v\n%s", args, rows, text)
		}
		return
	}
	list, ok := rows.([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("%v: tier1_evidence = %#v, want one row", args, rows)
	}
	row := list[0].(map[string]any)
	for key, value := range map[string]any{"spec_id": "purchase", "critical_total": float64(want.total), "critical_linked": float64(want.linked), "critical_passed": float64(want.passed), "threshold": float64(want.threshold), "threshold_source": want.source, "weak_threshold": want.threshold < 100} {
		sameEvidence(t, row[key], value)
	}
	for _, fragment := range []string{fmt.Sprintf("linked critical ACs %d/%d", want.linked, want.total), fmt.Sprintf("recorded passes %d/%d", want.passed, want.total)} {
		if !strings.Contains(strings.ToLower(text), strings.ToLower(fragment)) {
			t.Errorf("%v: missing %q\n%s", args, fragment, text)
		}
	}
	if want.threshold < 100 {
		for _, part := range []string{want.source, fmt.Sprintf("%d%%", want.threshold), "100%"} {
			if !strings.Contains(text, part) {
				t.Errorf("%v: missing %q in weak-threshold report\n%s", args, part, text)
			}
		}
	}
}

// @spec spec-coverage
// @ac AC-108
func TestCoverageCriticalEvidenceCounts(t *testing.T) {
	t.Run("spec-coverage/AC-108/independent counts and selected scope", func(t *testing.T) {
		dir := tierOneWorkspace(t, "", "", "annotation")
		// Only two of four ACs have both a link and a known pass, so the
		// existing default Tier 1 policy fails even with 3/4 links.
		for _, artifact := range []string{"absent", "empty"} {
			if artifact == "empty" {
				writeResultsJSON(t, dir, `{"results":[]}`)
			}
			checkTierOneEvidence(t, dir, 1, &tierOneEvidenceWant{3, 2, 0, 100, "default"}, "coverage")
			checkTierOneEvidence(t, dir, 0, &tierOneEvidenceWant{1, 1, 0, 100, "default"}, "coverage", "purchase:AC-01")
			if artifact == "absent" {
				checkTierOneEvidence(t, dir, 1, nil, "coverage", "--strictness", "threshold")
			}
		}
		for _, outcome := range []string{"failed", "errored"} {
			tierOneResults(t, dir, outcome)
			checkTierOneEvidence(t, dir, 1, &tierOneEvidenceWant{3, 2, 2, 100, "default"}, "coverage")
			checkTierOneEvidence(t, dir, 1, &tierOneEvidenceWant{1, 0, 1, 100, "default"}, "coverage", "purchase:AC-03")
		}
		for _, tier := range []int{2, 3} {
			id := fmt.Sprintf("tier-%d", tier)
			writeSpec(t, dir, id+".spec.yaml", strings.Replace(minimalValidSpec(id, tier, "AC-01"), "priority: high", "priority: critical", 1))
			writeAnnotatedTestFile(t, dir, id+"_test.go", id, []string{"AC-01"})
			checkTierOneEvidence(t, dir, 0, nil, "coverage", id)
		}
	})
}

// @spec spec-coverage
// @ac AC-109
func TestCoverageCriticalThresholdAdvisory(t *testing.T) {
	t.Run("spec-coverage/AC-109/effective override and existing gate exits", func(t *testing.T) {
		for _, tc := range []struct {
			spec, manifest, source string
			threshold, exit        int
		}{
			{"", "50", "settings.coverage.tier1", 50, 0},
			{"", "100", "settings.coverage.tier1", 100, 1},
			{"0", "50", "spec.coverage_threshold", 0, 0},
			{"100", "50", "spec.coverage_threshold", 100, 1},
		} {
			dir := tierOneWorkspace(t, tc.spec, tc.manifest, "threshold")
			tierOneResults(t, dir, "failed")
			checkTierOneEvidence(t, dir, tc.exit, &tierOneEvidenceWant{3, 2, 2, tc.threshold, tc.source}, "coverage")
			checkTierOneEvidence(t, dir, 0, &tierOneEvidenceWant{0, 0, 0, tc.threshold, tc.source}, "coverage", "purchase:AC-04")
			checkTierOneEvidence(t, dir, 2, &tierOneEvidenceWant{3, 2, 2, tc.threshold, tc.source}, "coverage", "--strictness", "zero-tolerance")
		}
	})
}

// @spec spec-sync
// @ac AC-35
func TestSyncCriticalEvidenceParity(t *testing.T) {
	t.Run("spec-sync/AC-35/workspace, selected and unmeasured phases", func(t *testing.T) {
		dir := tierOneWorkspace(t, "0", "50", "annotation")
		checkTierOneEvidence(t, dir, 0, &tierOneEvidenceWant{3, 2, 0, 0, "spec.coverage_threshold"}, "sync")
		checkTierOneEvidence(t, dir, 0, &tierOneEvidenceWant{1, 1, 0, 0, "spec.coverage_threshold"}, "sync", "purchase:AC-02")
		checkTierOneEvidence(t, dir, 0, nil, "sync", "--only", "parse")
		tierOneResults(t, dir, "errored")
		writeManifest(t, dir, "system: {name: demo}\nsettings:\n  coverage: {tier1: 50}\n  annotation: {permissive: true}\n")
		checkTierOneEvidence(t, dir, 0, &tierOneEvidenceWant{3, 2, 2, 0, "spec.coverage_threshold"}, "sync")
		checkTierOneEvidence(t, dir, 0, &tierOneEvidenceWant{1, 1, 0, 0, "spec.coverage_threshold"}, "sync", "purchase:AC-02")
		standard := tierOneWorkspace(t, "", "50", "zero-tolerance")
		tierOneResults(t, standard, "failed")
		checkTierOneEvidence(t, standard, 2, &tierOneEvidenceWant{3, 2, 2, 50, "settings.coverage.tier1"}, "sync")
	})
}
