// @spec spec-sync
package main

import (
	"slices"
	"strings"
	"testing"
)

func syncWalkCase(t *testing.T, scenario string, exit int, glob bool) {
	t.Helper()
	f := newWalkFixture(t, scenario, false)
	args := []string{"sync"}
	if glob {
		args = append(args, "--tests", "**/*_test.go")
	}
	f.runFormats(t, exit, args, func(t *testing.T, out walkOutput) {
		if scenario == "empty" || scenario == "missing" {
			if !strings.Contains(out.stdout, "No .spec.yaml files found.") {
				t.Errorf("wrong no-specs result: %s", out.stdout)
			}
			return
		}
		if !out.json {
			if exit == 78 {
				if strings.Contains(out.stdout, "No .spec.yaml files found.") || strings.Contains(out.stdout, "All checks passed.") {
					t.Errorf("misleading discovery verdict: %s", out.stdout)
				}
			} else if !strings.Contains(out.stdout, "PASS parse: 1 spec(s) parsed successfully") || !strings.Contains(out.stdout, "PASS coverage: 1 spec(s) meet coverage thresholds") {
				t.Errorf("missing parse or coverage verdict: %s", out.stdout)
			}
			return
		}
		type phase struct {
			Phase, Message string
			Passed         *bool
		}
		doc := readWalkDocument[struct {
			Passed    *bool
			StoppedAt string `json:"stopped_at"`
			Phases    []phase
		}](t, out.stdout)
		if doc.Passed == nil || *doc.Passed != (exit == 0) {
			t.Errorf("wrong passed field: %s", out.stdout)
		}
		if exit == 78 {
			if doc.StoppedAt != "discovery" || len(doc.Phases) != 1 || doc.Phases[0].Phase != "discovery" || doc.Phases[0].Passed == nil || *doc.Phases[0].Passed {
				t.Fatalf("want failed discovery precondition: %s", out.stdout)
			}
			f.requireDiagnostic(t, doc.Phases[0].Message)
			return
		}
		var phases []string
		for _, p := range doc.Phases {
			phases = append(phases, p.Phase)
			if p.Passed == nil || !*p.Passed {
				t.Errorf("phase did not pass: %+v", p)
			}
		}
		if doc.StoppedAt != "" || !slices.Equal(phases, []string{"parse", "resolve", "check", "coverage"}) {
			t.Fatalf("completed discovery changed the pipeline: %s", out.stdout)
		}
		if !strings.Contains(doc.Phases[0].Message, "1 spec(s) parsed") || !strings.Contains(doc.Phases[3].Message, "1 spec(s) meet coverage thresholds") {
			t.Errorf("partial pipeline input: %s", out.stdout)
		}
	})
}

// @ac AC-23
func TestDiscoverySyncSpecs(t *testing.T) {
	t.Run("spec-sync/AC-23/spec walk", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			exit int
		}{{"root", 78}, {"child", 78}, {"empty", 1}, {"missing", 1}, {"spec-excluded", 0}} {
			t.Run(tc.name, func(t *testing.T) { syncWalkCase(t, tc.name, tc.exit, false) })
		}
	})
}

// @ac AC-24
func TestDiscoverySyncTests(t *testing.T) {
	t.Run("spec-sync/AC-24/test walk", func(t *testing.T) {
		for _, mode := range []string{"default", "cli-glob"} {
			t.Run(mode+"/test-child", func(t *testing.T) { syncWalkCase(t, "test-child", 78, mode == "cli-glob") })
			t.Run(mode+"/test-excluded", func(t *testing.T) { syncWalkCase(t, "test-excluded", 0, mode == "cli-glob") })
		}
	})
}
