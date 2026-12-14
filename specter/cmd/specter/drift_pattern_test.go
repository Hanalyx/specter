package main

import (
	"os"
	"strings"
	"testing"
)

// @spec spec-doctor
// @ac AC-42
func TestDoctorSharedPatternBelowFirstRank(t *testing.T) {
	t.Run("spec-doctor/AC-42/shared and disjoint files", func(t *testing.T) {
		checkSharedDrift(t, "doctor", 1, "Every 2 discovered spec hit the same failure")
	})
}

// @spec spec-manifest
// @ac AC-102
func TestInitSharedPatternBelowFirstRank(t *testing.T) {
	t.Run("spec-manifest/AC-102/shared and disjoint files", func(t *testing.T) {
		checkSharedDrift(t, "init", 0, "Every failing spec hit the same error")
	})
}

func checkSharedDrift(t *testing.T, command string, wantCode int, phrase string) {
	t.Helper()
	broken, err := os.ReadFile("../../testdata/invalid/missing-three-required.spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	withUnknown := func(spec string) string {
		return strings.Replace(spec, "spec:\n", "spec:\n  legacy_field: true\n", 1)
	}
	for _, tt := range []struct {
		name      string
		first     string
		wantDrift bool
	}{
		{"shared", withUnknown(string(broken)), true},
		{"disjoint", string(broken), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeSpec(t, dir, "first.spec.yaml", tt.first)
			writeSpec(t, dir, "second.spec.yaml", withUnknown(minimalValidSpec("second", 3)))
			out, code := runCLI(t, dir, command)
			if code != wantCode || strings.Contains(out, "schema version drift") != tt.wantDrift {
				t.Fatalf("%s exited %d, want %d, drift=%v:\n%s", command, code, wantCode, tt.wantDrift, out)
			}
			if tt.wantDrift && !strings.Contains(out, phrase+": [additionalProperties] at \"spec\".") {
				t.Errorf("shared pattern missing from diagnosis:\n%s", out)
			}
			if !tt.wantDrift && !strings.Contains(out, "[required] at \"spec\" — 3 occurrence(s) across 1 file(s)") {
				t.Errorf("disjoint pattern missing from ranked output:\n%s", out)
			}
		})
	}
}
