// @spec spec-coverage
package main

import (
	"encoding/json"
	"slices"
	"sort"
	"testing"

	"github.com/Hanalyx/specter/internal/coverage"
)

// @ac AC-81
func TestCoverageAnnotationGrammarCLI(t *testing.T) {
	t.Run("spec-coverage/AC-81", func(t *testing.T) {
		for _, c := range []struct {
			name, source       string
			code               int
			covered, uncovered []string
			pct                float64
			passes             bool
		}{
			{"suffix", "// @spec a\n// @ac AC-01x AC-02\n", 1, []string{"AC-02"}, []string{"AC-01"}, 50, false},
			{"empty", "// @spec a\n// @ac AC-01\n// @spec \n// @ac AC-02\n", 1, []string{"AC-01"}, []string{"AC-02"}, 50, false},
			{"control", "/**\n * @spec a\n * @ac AC-01 AC-02\n */\n", 0, []string{"AC-01", "AC-02"}, []string{}, 100, true},
		} {
			t.Run(c.name, func(t *testing.T) {
				dir := t.TempDir()
				writeManifestWithStrictness(t, dir, "annotation")
				writeDefectSpec(t, dir, defectSpec{id: "a", tier: 2, acIDs: []string{"AC-01", "AC-02"}})
				writeRawFile(t, dir, "case.test.ts", c.source)
				stdout, stderr, code := runCLISplit(t, dir, "coverage", "--json", "--tests", "*.test.ts")
				if code != c.code {
					t.Errorf("exit = %d; want %d; stderr: %s", code, c.code, stderr)
				}
				var report coverage.CoverageReport
				if err := json.Unmarshal([]byte(stdout), &report); err != nil {
					t.Fatalf("JSON: %v; stdout: %s; stderr: %s", err, stdout, stderr)
				}
				if len(report.Entries) != 1 {
					t.Fatalf("entries = %+v", report.Entries)
				}
				e := report.Entries[0]
				if e.SpecID != "a" || e.TotalACs != 2 || e.Threshold != 80 || e.CoveragePct != c.pct || e.PassesThreshold != c.passes {
					t.Errorf("entry = %+v", e)
				}
				sort.Strings(e.CoveredACs)
				sort.Strings(e.UncoveredACs)
				if !slices.Equal(e.CoveredACs, c.covered) || !slices.Equal(e.UncoveredACs, c.uncovered) {
					t.Errorf("covered=%v uncovered=%v; want %v %v", e.CoveredACs, e.UncoveredACs, c.covered, c.uncovered)
				}
				if !slices.Equal(e.TestFiles, []string{"case.test.ts"}) {
					t.Errorf("test_files = %v", e.TestFiles)
				}
			})
		}
	})
}
