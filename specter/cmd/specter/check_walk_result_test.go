// @spec spec-check
package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

func checkWalkCase(t *testing.T, scenario string, exit, count int, testScan, manifestGlob bool) {
	t.Helper()
	f := newWalkFixture(t, scenario, manifestGlob)
	args := []string{"check"}
	if testScan {
		args = append(args, "--test")
	}
	f.runFormats(t, exit, args, func(t *testing.T, out walkOutput) {
		if !out.json {
			if exit == 78 {
				if strings.Contains(out.stdout, "passed structural checks") {
					t.Errorf("success on incomplete walk: %s", out.stdout)
				}
			} else if !strings.Contains(out.stdout, fmt.Sprintf("All %d specs passed structural checks.", count)) {
				t.Errorf("wrong structural verdict: %s", out.stdout)
			}
			return
		}
		doc := readWalkDocument[struct {
			Diagnostics []checker.CheckDiagnostic
			Summary     struct{ Errors *int }
		}](t, out.stdout)
		if doc.Summary.Errors == nil {
			t.Fatalf("missing summary.errors: %s", out.stdout)
		}
		if exit == 0 {
			if *doc.Summary.Errors != 0 || len(doc.Diagnostics) != 0 {
				t.Errorf("unexpected check diagnostics: %+v", doc)
			}
			return
		}
		if *doc.Summary.Errors != 1 || len(doc.Diagnostics) != 1 {
			t.Fatalf("want one discovery error, got %+v", doc)
		}
		d := doc.Diagnostics[0]
		if d.Kind != "discovery_error" || d.Severity != "error" {
			t.Errorf("wrong diagnostic: %+v", d)
		}
		f.requireDiagnostic(t, d.Message)
	})
	if testScan && scenario == "test-child" {
		stdout, stderr, code := runCLISplit(t, f.dir, "check")
		if code != 0 || !strings.Contains(stdout, "All 1 specs passed structural checks.") {
			t.Fatalf("plain check must skip test discovery: exit %d, %s %s", code, stdout, stderr)
		}
	}
}

// @ac AC-81
func TestDiscoveryCheckSpecs(t *testing.T) {
	t.Run("spec-check/AC-81/spec walk", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			exit, count int
		}{
			{"root", 78, 0}, {"child", 78, 0}, {"empty", 0, 0}, {"missing", 0, 0}, {"spec-excluded", 0, 1},
		} {
			t.Run(tc.name, func(t *testing.T) { checkWalkCase(t, tc.name, tc.exit, tc.count, false, false) })
		}
	})
}

// @ac AC-82
func TestDiscoveryCheckTests(t *testing.T) {
	t.Run("spec-check/AC-82/test walk", func(t *testing.T) {
		t.Run("test-child", func(t *testing.T) { checkWalkCase(t, "test-child", 78, 1, true, false) })
		t.Run("manifest-glob/test-child", func(t *testing.T) { checkWalkCase(t, "test-child", 78, 1, true, true) })
		t.Run("test-excluded", func(t *testing.T) { checkWalkCase(t, "test-excluded", 0, 1, true, false) })
	})
}
