// @spec spec-explain
package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// @ac AC-14
func TestExplainSurfaceNoTest(t *testing.T) {
	t.Run("spec-explain/AC-14", func(t *testing.T) {
		dir := surfaceWorkspace(t)
		p := "specter.yaml"
		writeRawFile(t, dir, p, strings.Replace(surfaceRead(t, filepath.Join(dir, p)), "strictness: threshold", "annotation: {permissive: false}", 1))
		writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-02", "AC-03"})
		surfaceResults(t, dir, "", "failed", "passed")
		checkCard(t, surfaceRun(t, dir, 0, "explain", "parcel"), []string{"NO TEST", "UNCOVERED", "COVERED"}, nil)
	})
}

// @ac AC-15
func TestExplainSurfaceFailedCriterion(t *testing.T) {
	t.Run("spec-explain/AC-15", func(t *testing.T) {
		dir := surfaceWorkspace(t)
		out := surfaceRun(t, dir, 0, "explain", "parcel")
		p := []string{"parcel_test.go"}
		checkCard(t, out, []string{"UNCOVERED", "COVERED", "COVERED"}, [][]string{p, p, p})
		oneLine(t, out, "  Tier: 2    Coverage: 66% (2/3 ACs)")
		detail := surfaceRun(t, dir, 0, "explain", "parcel:AC-01")
		oneLine(t, detail, "  Status: UNCOVERED")
		checkDetailFiles(t, detail, p)
	})
}

// @ac AC-16
func TestExplainSurfaceNoResults(t *testing.T) {
	t.Run("spec-explain/AC-16", func(t *testing.T) {
		missingManifests(t, func(t *testing.T, dir, hint string) {
			surfaceRemove(t, dir, "parcel_test.go")
			writeAnnotatedTestFile(t, dir, "a_test.go", "parcel", []string{"AC-01"})
			writeAnnotatedTestFile(t, dir, "b_test.go", "parcel", []string{"AC-02"})
			card := surfaceRun(t, dir, 0, "explain", "parcel")
			oneLine(t, card, "  Tier: 2    Coverage: NO RESULTS")
			checkCard(t, card, []string{"NO RESULTS", "NO RESULTS", "NO RESULTS"}, [][]string{{"a_test.go"}, {"b_test.go"}, nil})
			detail := surfaceRun(t, dir, 0, "explain", "parcel:AC-01")
			oneLine(t, detail, "  Status: NO RESULTS")
			checkDetailFiles(t, detail, []string{"a_test.go"})
			for _, out := range []string{card, detail} {
				oneLine(t, out, hint)
				if strings.Contains(out, "%") || strings.Contains(out, "/3 ACs") {
					t.Errorf("unexpected coverage fraction/percentage:\n%s", out)
				}
			}
		})
	})
}
