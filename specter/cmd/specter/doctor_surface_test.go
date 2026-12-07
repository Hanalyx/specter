// @spec spec-doctor
package main

import (
	"strings"
	"testing"
)

// @ac AC-37
func TestDoctorSurfaceBelowThreshold(t *testing.T) {
	t.Run("spec-doctor/AC-37", func(t *testing.T) {
		out := surfaceRun(t, surfaceWorkspace(t), 1, "doctor")
		oneLine(t, out, "  coverage     [FAIL]  1 spec(s) below tier coverage threshold (2/3 ACs covered)")
		oneLine(t, out, "    parcel: 66% coverage (T2 requires 80%)")
	})
}

// @ac AC-38
func TestDoctorSurfaceNoResults(t *testing.T) {
	t.Run("spec-doctor/AC-38", func(t *testing.T) {
		missingManifests(t, func(t *testing.T, dir, hint string) {
			out := surfaceRun(t, dir, 1, "doctor")
			oneLine(t, out, "  coverage     [FAIL]  "+hint)
			want := "Result: FAIL — fix the issues above before running `specter sync`"
			if !strings.HasSuffix(strings.TrimRight(out, "\n"), want) {
				t.Errorf("missing final line %q:\n%s", want, out)
			}
		})
	})
}

// @ac AC-39
func TestDoctorManifestTestSelection(t *testing.T) {
	for _, tc := range []struct {
		name, annotated, coverageLine, annotationStatus string
		exit                                            int
	}{
		{"inside glob", parcelPythonTest, "  coverage     [PASS]  All 1 spec(s) meet coverage thresholds (3/3 ACs covered)", "PASS", 0},
		{"outside glob", parcelGoTest, "  coverage     [FAIL]  1 spec(s) below tier coverage threshold (0/3 ACs covered)", "WARN", 1},
	} {
		t.Run("spec-doctor/AC-39/"+tc.name, func(t *testing.T) {
			out := surfaceRun(t, selectionWorkspace(t, tc.annotated), tc.exit, "doctor")
			oneLine(t, out, tc.coverageLine)
			if !strings.Contains(out, "\n  annotations  ["+tc.annotationStatus+"]") {
				t.Errorf("want annotation status %s:\n%s", tc.annotationStatus, out)
			}
		})
	}
}
