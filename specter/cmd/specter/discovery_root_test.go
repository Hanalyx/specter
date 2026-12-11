package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @spec spec-manifest
// @ac AC-101
func TestManifestRelativeSpecDiscovery(t *testing.T) {
	t.Run("spec-manifest/AC-101/find the same specs from a nested directory", func(t *testing.T) {
		dir := t.TempDir()
		writeManifest(t, dir, "system:\n  name: fixture\nsettings:\n  specs_dir: custom\n  strictness: annotation\n  exclude: ['custom/vendor*']\n")
		for path, body := range map[string]string{
			"custom/demo.spec.yaml":                minimalValidSpec("demo", 1),
			"custom/vendor-copy/ignored.spec.yaml": "invalid: excluded",
			"sub/custom/wrong.spec.yaml":           "invalid: wrong root",
		} {
			full := filepath.Join(dir, path)
			if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
		for _, tc := range []struct {
			command, want string
		}{
			{"parse", "PASS " + filepath.Join("custom", "demo.spec.yaml") + " — demo@1.0.0"},
			{"check", "All 1 specs passed structural checks"},
			{"coverage", "1 specs: 0 passing, 1 failing"},
			{"doctor", "All specs parse cleanly"},
			{"sync", "PASS parse: 1 spec(s) parsed successfully"},
		} {
			t.Run(tc.command, func(t *testing.T) {
				for _, cwd := range []string{dir, filepath.Join(dir, "sub")} {
					out, code := runCLI(t, cwd, tc.command)
					// No test evidence is present. Coverage, doctor and sync fail later.
					if !strings.Contains(out, tc.want) || strings.Contains(out, "wrong.spec.yaml") ||
						strings.Contains(out, "ignored.spec.yaml") {
						t.Errorf("from %s: exit %d, want %q in output:\n%s", cwd, code, tc.want, out)
					}
					if tc.command == "parse" || tc.command == "check" {
						if code != 0 {
							t.Errorf("from %s: exit %d, want 0", cwd, code)
						}
					}
				}
			})
		}
	})
}
