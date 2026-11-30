// @spec spec-doctor
package main

import (
	"strings"
	"testing"
	"time"
)

func doctorScan(t *testing.T, pass int) {
	t.Helper()
	s := regularPair(t, "80")
	out := s.run(t, 10*time.Second, "doctor")
	s.boundary(t, pass)
	t.Run("result", func(t *testing.T) {
		label, value := "annotations", "1 annotation(s) found across 2 test file(s)"
		if pass == 1 {
			label, value = "coverage", "[FAIL]"
			// The 80% verdict alone also admits zero coverage. Check the other
			// side of the observed 50% in a separate workspace.
			control := regularPair(t, "50").run(t, 10*time.Second, "doctor")
			if !strings.Contains(control.stdout, "All 1 spec(s) meet coverage thresholds") {
				t.Fatal(control.stdout)
			}
		}
		for _, line := range strings.Split(out.stdout, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), label+" ") && strings.Contains(line, value) {
				return
			}
		}
		t.Errorf("missing %s %s in %s", label, value, out.stdout)
	})
	t.Run("warnings", func(t *testing.T) {
		if n := skipWarnings(out.stderr, overCapName, true); n != 2 {
			t.Errorf("want one oversized warning per scan, got %d: %s", n, out.stderr)
		}
	})
}

// @ac AC-35
func TestDoctorScanCount(t *testing.T) {
	t.Run("spec-doctor/AC-35", func(t *testing.T) { doctorScan(t, 0) })
}

// @ac AC-36
func TestDoctorScanCoverage(t *testing.T) {
	t.Run("spec-doctor/AC-36", func(t *testing.T) { doctorScan(t, 1) })
}
