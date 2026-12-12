package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @spec spec-doctor
// @ac AC-43
func TestDoctorJSONHealth(t *testing.T) {
	t.Run("spec-doctor/AC-43/health and stable findings", func(t *testing.T) {
		dir := t.TempDir()
		broken, err := os.ReadFile("../../testdata/invalid/missing-three-required.spec.yaml")
		if err != nil {
			t.Fatal(err)
		}
		writeSpec(t, dir, "one.spec.yaml", string(broken))
		out, code := runCLI(t, dir, "doctor", "--json")
		var report struct {
			Findings []struct{ Rule, File, Message string }
			Checks   []struct{ Status string }
		}
		if code != 1 || json.Unmarshal([]byte(out), &report) != nil {
			t.Fatalf("exit %d: %s", code, out)
		}
		if len(report.Checks) != 5 {
			t.Fatalf("incomplete checks: %s", out)
		}
		seen := map[string]bool{}
		for _, finding := range report.Findings {
			if finding.File == "specs/one.spec.yaml" && finding.Rule == "required" {
				seen[finding.Message] = true
			}
		}
		if len(seen) != 3 {
			t.Fatalf("missing field findings: %s", out)
		}
		again, _ := runCLI(t, dir, "doctor", "--json")
		if again != out {
			t.Fatal("non-deterministic JSON")
		}
		writeSpec(t, dir, "one.spec.yaml", strings.Replace(minimalValidSpec("one", 3), "  tier:", "  coverage_threshold: 0\n  tier:", 1))
		writeManifest(t, dir, "system:\n  name: health\nsettings:\n  strictness: annotation\n")
		_, textCode := runCLI(t, dir, "doctor")
		out, code = runCLI(t, dir, "doctor", "--json")
		if textCode != 0 || code != 0 || !json.Valid([]byte(out)) {
			t.Fatalf("healthy text %d JSON %d: %s", textCode, code, out)
		}
	})
}

// @spec spec-doctor
// @ac AC-44
func TestDoctorBaselineDelta(t *testing.T) {
	t.Run("spec-doctor/AC-44/new fixed and unchanged", func(t *testing.T) {
		dir := t.TempDir()
		bad := strings.Replace(minimalValidSpec("one", 3), "  tier:", "  legacy_field: true\n  tier:", 1)
		writeSpec(t, dir, "old.spec.yaml", bad)
		writeSpec(t, dir, "kept.spec.yaml", bad)
		brokenYAML := "spec:\n  id: valid\n  [unexpected:\n"
		writeSpec(t, dir, "syntax.spec.yaml", brokenYAML)
		out, _ := runCLI(t, dir, "doctor", "--json")
		base := filepath.Join(dir, "baseline.json")
		if err := os.WriteFile(base, []byte(out), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(dir, "specs", "old.spec.yaml")); err != nil {
			t.Fatal(err)
		}
		writeSpec(t, dir, "kept.spec.yaml", "# new line\n"+bad)
		writeSpec(t, dir, "syntax.spec.yaml", "\n"+brokenYAML)
		writeSpec(t, dir, "new.spec.yaml", bad)
		out, code := runCLI(t, dir, "doctor", "--diff", base, "--json")
		var delta map[string][]struct{ File string }
		var result struct{ Delta json.RawMessage }
		if code != 1 || json.Unmarshal([]byte(out), &result) != nil || json.Unmarshal(result.Delta, &delta) != nil {
			t.Fatalf("exit %d: %s", code, out)
		}
		for group, file := range map[string]string{"new": "new", "fixed": "old", "unchanged": "kept"} {
			found := false
			for _, f := range delta[group] {
				if f.File == "specs/"+file+".spec.yaml" {
					found = true
				}
			}
			if !found {
				t.Errorf("%s missing %s: %s", group, file, out)
			}
		}
		syntaxUnchanged := false
		for _, f := range delta["unchanged"] {
			if f.File == "specs/syntax.spec.yaml" {
				syntaxUnchanged = true
			}
		}
		if !syntaxUnchanged {
			t.Fatalf("repositioned syntax error changed identity: %s", out)
		}
		out, code = runCLI(t, dir, "doctor", "--diff", base)
		if code != 1 || !strings.Contains(out, "Fixed") || !strings.Contains(out, "Unchanged") {
			t.Fatalf("text delta: %s", out)
		}
		for _, input := range []string{"{", "{}", "{\"version\":999,\"findings\":[]}", out} {
			if err := os.WriteFile(base, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			out, code = runCLI(t, dir, "doctor", "--diff", base)
			if code != 1 || !strings.Contains(out, "baseline") {
				t.Fatalf("invalid baseline: %d %s", code, out)
			}
		}
	})
}
