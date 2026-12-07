// @spec spec-coverage
package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/coverage"
)

func coverageWalkCase(t *testing.T, scenario string, glob bool, exit, count int) {
	t.Helper()
	f := newWalkFixture(t, scenario, glob)
	f.runFormats(t, exit, []string{"coverage"}, func(t *testing.T, out walkOutput) {
		if scenario == "test-child" && !strings.Contains(strings.ToLower(out.stderr), "discover") {
			t.Errorf("stderr must identify test discovery: %s", out.stderr)
		}
		if !out.json {
			switch {
			case exit == 78:
				if strings.Contains(out.stdout, "Spec Coverage Report") {
					t.Errorf("rendered partial report: %s", out.stdout)
				}
			case count == 0:
				if !strings.Contains(out.stdout, "0 specs: 0 passing, 0 failing") {
					t.Errorf("empty report: %s", out.stdout)
				}
			default:
				if !strings.Contains(out.stdout, "sample") || !strings.Contains(out.stdout, "1 specs: 1 passing, 0 failing") {
					t.Errorf("wrong coverage: %s", out.stdout)
				}
			}
			return
		}
		fields := readWalkDocument[map[string]json.RawMessage](t, out.stdout)
		rawCount, present := fields["spec_candidates_count"]
		if count < 0 {
			if present {
				t.Errorf("incomplete spec discovery reported spec_candidates_count %s", rawCount)
			}
		} else if !present || string(rawCount) != strconv.Itoa(count) {
			t.Errorf("spec_candidates_count %s, want %d", rawCount, count)
		}
		doc := readWalkDocument[coverage.CoverageReport](t, out.stdout)
		if exit == 78 {
			zeroSummary := map[string]int{"total_specs": 0, "fully_covered": 0, "partially_covered": 0, "uncovered": 0, "passing": 0, "failing": 0}
			summary := readWalkDocument[map[string]int](t, string(fields["summary"]))
			if doc.Entries == nil || len(doc.Entries) != 0 || !maps.Equal(summary, zeroSummary) {
				t.Errorf("wrong refusal placeholders: %s", out.stdout)
			}
			if doc.StopReason == nil || doc.StopReason.Kind != "unmet_precondition" {
				t.Fatalf("wrong stop reason: %+v", doc.StopReason)
			}
			if !strings.Contains(strings.ToLower(doc.StopReason.Message), "discover") {
				t.Errorf("stop reason does not identify discovery: %s", doc.StopReason.Message)
			}
			f.requireDiagnostic(t, doc.StopReason.Message)
			return
		}
		if fields["stop_reason"] != nil || len(doc.Entries) != count || doc.Summary.TotalSpecs != count {
			t.Fatalf("wrong completed report: %s", out.stdout)
		}
		if count == 1 && (doc.Entries[0].SpecID != "sample" || !slices.Equal(doc.Entries[0].CoveredACs, []string{"AC-01"})) {
			t.Errorf("wrong visible evidence: %+v", doc.Entries)
		}
	})
}

// @ac AC-93
func TestDiscoveryCoverageSpecs(t *testing.T) {
	t.Run("spec-coverage/AC-93/candidate counts", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			exit, count int
		}{
			{"root", 78, -1}, {"child", 78, -1}, {"empty", 0, 0}, {"missing", 0, 0}, {"spec-excluded", 0, 1},
		} {
			t.Run(tc.name, func(t *testing.T) { coverageWalkCase(t, tc.name, false, tc.exit, tc.count) })
		}
	})
}

// @ac AC-94
func TestDiscoveryCoverageTests(t *testing.T) {
	t.Run("spec-coverage/AC-94/test discovery", func(t *testing.T) {
		for _, mode := range []string{"default", "manifest-glob"} {
			t.Run(mode+"/test-child", func(t *testing.T) { coverageWalkCase(t, "test-child", mode == "manifest-glob", 78, 1) })
			t.Run(mode+"/test-excluded", func(t *testing.T) { coverageWalkCase(t, "test-excluded", mode == "manifest-glob", 0, 1) })
		}
	})
}
