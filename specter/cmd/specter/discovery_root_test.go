package main

import (
	"encoding/json"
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

// @spec spec-manifest
// @ac AC-101
func TestDiscoveredParsePaths(t *testing.T) {
	t.Run("spec-manifest/AC-101/display a manifest-relative path", func(t *testing.T) {
		root := t.TempDir()
		writeManifest(t, root, "system: {name: fixture}\n")
		writeSpec(t, root, "broken.spec.yaml", "invalid: shape\n")
		child := filepath.Join(root, "child")
		if err := os.Mkdir(child, 0755); err != nil {
			t.Fatal(err)
		}
		relative := filepath.Join("specs", "broken.spec.yaml")
		text, code := runCLI(t, child, "parse")
		if code != 1 || !strings.HasPrefix(text, "FAIL "+relative+"\n") {
			t.Errorf("parse: exit %d, output %s", code, text)
		}
		for _, paths := range [][]string{nil, {filepath.Join("..", relative)}} {
			args := append([]string{"parse", "--json"}, paths...)
			out, code := runCLI(t, child, args...)
			var record struct{ File string }
			if err := json.Unmarshal([]byte(out), &record); err != nil {
				t.Fatal(err)
			}
			want := relative
			if len(paths) != 0 {
				want = paths[0]
			}
			if code != 1 || record.File != want {
				t.Errorf("%v: exit %d, file %q, want 1 and %q", args, code, record.File, want)
			}
		}
	})
}

// @spec spec-manifest
// @ac AC-101
func TestSpecDiscoveryExcludedRootName(t *testing.T) {
	t.Run("spec-manifest/AC-101/exclusions apply beneath the workspace", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "vendor")
		writeRawFile(t, root, "specter.yaml", "system: {name: fixture}\nsettings: {specs_dir: .}\n")
		writeRawFile(t, root, "demo.spec.yaml", minimalValidSpec("demo", 1))
		writeRawFile(t, root, "sub/vendor/ignored.spec.yaml", "invalid: excluded")
		for _, cwd := range []string{root, filepath.Join(root, "sub")} {
			out, code := runCLI(t, cwd, "check")
			if code != 0 || !strings.Contains(out, "All 1 specs passed") {
				t.Errorf("from %s: exit %d, output %s", cwd, code, out)
			}
		}
	})
}
