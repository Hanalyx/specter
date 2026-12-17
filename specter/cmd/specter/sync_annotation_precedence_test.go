// @spec spec-manifest
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// @ac AC-105
func TestSyncAnnotationPrecedence(t *testing.T) {
	// A failed recorded outcome separates all three coverage modes. The
	// unreachable source comment independently probes check-phase routing.
	for _, tc := range []struct {
		phase string
		args  []string
		exits [3]int
	}{
		{"coverage", []string{"sync"}, [3]int{0, 1, 2}},
		{"check", []string{"sync", "--strict", "--only", "check"}, [3]int{0, 1, 1}},
	} {
		for _, format := range []string{"text", "json"} {
			t.Run("spec-manifest/AC-105/"+tc.phase+"/"+format, func(t *testing.T) {
				dir := unreachableWorkspace(t)
				writeResultsJSON(t, dir, `{"results":[{"spec_id":"ua-spec","ac_id":"AC-01","status":"failed","passed":false}]}`)
				args := tc.args
				if format == "json" {
					args = append(args, "--json")
				}
				var first string
				for _, block := range []bool{false, true} {
					for i, level := range []string{"annotation", "threshold", "zero-tolerance"} {
						putManifest(t, dir, uaManifest(level, block))
						stdout, stderr, code := runCLISplit(t, dir, args...)
						want := tc.exits[i]
						if block {
							want = 1
							if !strings.Contains(stderr, "settings.strictness: "+level+" is ignored") {
								t.Errorf("missing conflict warning for %s: %s", level, stderr)
							}
							if i == 0 {
								first = stdout
							} else if stdout != first {
								t.Errorf("annotation block: %s changed stdout\n%s\nwant\n%s", level, stdout, first)
							}
						}
						if code != want {
							t.Fatalf("block %t, %s: exit %d want %d: %s %s", block, level, code, want, stdout, stderr)
						}
						phase := ""
						if want != 0 {
							phase = tc.phase
						}
						assertSyncPolicyOutput(t, format, stdout, phase)
					}
				}
			})
		}
	}
}

func assertSyncPolicyOutput(t *testing.T, format, stdout, phase string) {
	t.Helper()
	if format == "text" {
		if phase != "" && !strings.Contains(stdout, "FAIL "+phase+":") {
			t.Errorf("want failure at %s: %s", phase, stdout)
		}
		want := "suppressed"
		if phase == "check" {
			want = "error"
		}
		if severityOf(stdout) != want {
			t.Errorf("unexpected forecast: %s", stdout)
		}
		return
	}
	var report struct {
		Passed      bool
		StoppedAt   string `json:"stopped_at"`
		Diagnostics []struct{ Kind, Severity string }
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil || report.StoppedAt != phase || report.Passed != (phase == "") {
		t.Fatalf("invalid verdict: %v %s", err, stdout)
	}
	ds := report.Diagnostics
	if phase == "check" {
		if len(ds) != 1 || ds[0].Kind != "unreachable_annotation" || ds[0].Severity != "error" {
			t.Errorf("missing strict forecast: %s", stdout)
		}
	} else if len(ds) != 0 {
		t.Errorf("unexpected diagnostics: %s", stdout)
	}
}
