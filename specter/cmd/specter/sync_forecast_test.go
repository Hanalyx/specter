// @spec spec-sync
package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// @ac AC-36
func TestSyncReachability(t *testing.T) {
	t.Run("spec-sync/AC-36/strict forecast and target isolation", func(t *testing.T) {
		const source = "package p\n// @spec example\n// @ac AC-01\n"
		for _, tc := range []struct {
			name, settings, declaration, kind, severity string
			exit                                        int
		}{
			{"threshold", "strictness: threshold", "func TestQuiet(t *testing.T) {}", "unreachable_annotation", "error", 1},
			{"zero", "strictness: zero-tolerance", "func TestQuiet(t *testing.T) {}", "unreachable_annotation", "error", 1},
			{"suppressed", "strictness: annotation", "func TestQuiet(t *testing.T) {}", "", "", 0},
			{"block", "strictness: annotation\n  annotation: {permissive: true}", "func TestQuiet(t *testing.T) {}", "unreachable_annotation", "error", 1},
			{"unknown", "strictness: threshold", "var quiet = 1", "unreachable_annotation_unknown", "warning", 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := setupCheckTestDir(t, "example", []string{"AC-01", "AC-02"}, source+tc.declaration+"\n")
				writeManifest(t, dir, "system: {name: sample}\nsettings:\n  "+tc.settings+"\n")
				want := map[string]int{}
				if tc.kind != "" {
					want[tc.kind+"/"+tc.severity] = 1
				}
				rows := referenceGrammarCLI(t, dir, true, want, tc.exit)
				for _, args := range [][]string{{"sync", "--strict", "--only", "check", "--strictness", "annotation"}, {"sync", "--only", "check"}} {
					scan := args[1] == "--strict"
					expected := rows
					exit := tc.exit
					if !scan {
						expected = nil
						exit = 0
					}
					text, _, code := runCLISplit(t, dir, args...)
					out, _, jcode := runCLISplit(t, dir, append(args, "--json")...)
					var doc struct {
						selectedSyncReport
						StoppedAt string `json:"stopped_at"`
					}
					if code != exit || jcode != exit || json.Unmarshal([]byte(out), &doc) != nil || len(doc.Diagnostics) != len(expected) || doc.Passed != (exit == 0) {
						t.Fatalf("%v exits %d/%d: %s %s", args, code, jcode, text, out)
					}
					for i, d := range expected {
						got := doc.Diagnostics[i]
						if got.Kind != d.Kind || got.Severity != d.Severity || got.Message != d.Message || !strings.Contains(text, d.Message) {
							t.Errorf("want %+v in %s and %s", d, out, text)
						}
					}
				}
				if tc.name != "threshold" {
					return
				}
				for _, target := range []string{"", "example", "example:AC-01", "example:AC-02"} {
					args := []string{"sync", "--strict", "--json"}
					if target != "" {
						args = append(args, target)
					}
					out, _, code := runCLISplit(t, dir, args...)
					var doc struct {
						selectedSyncReport
						StoppedAt string `json:"stopped_at"`
					}
					if json.Unmarshal([]byte(out), &doc) != nil || len(doc.Phases) < 3 {
						t.Fatal(out)
					}
					if target == "example:AC-02" {
						if doc.Phases[2].Status != "passed" || len(doc.Diagnostics) != 0 {
							t.Fatalf("unrelated forecast: %s", out)
						}
					} else if code != 1 || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Kind != tc.kind || doc.Phases[2].Phase != "check" || (target == "" && doc.StoppedAt != "check") || (target != "" && doc.Phases[2].Status != "failed") {
						t.Errorf("missing forecast %v: %s", args, out)
					}
				}
			})
		}
	})
}
