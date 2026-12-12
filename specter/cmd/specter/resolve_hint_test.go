// @spec spec-resolve
package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// @ac AC-27
func TestResolveCreationHint(t *testing.T) {
	for _, tc := range []struct{ name, config, file, hint string }{
		{"default", "system: {name: demo}", "specs/sub/auth.spec.yaml", "specs/spec-session.spec.yaml"},
		{"custom", "system: {name: demo}\nsettings: {specs_dir: custom}", "custom/sub/auth.spec.yaml", "custom/spec-session.spec.yaml"},
		{"no manifest", "", "docs/specs/auth.spec.yaml", "docs/specs/spec-session.spec.yaml"},
	} {
		t.Run("spec-resolve/AC-27/"+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.config != "" {
				writeManifest(t, dir, tc.config+"\n")
			}
			data := minimalValidSpec("auth", 2, "AC-01") + "\n  depends_on:\n    - spec_id: spec-session\n"
			writeRawFile(t, dir, tc.file, data)
			_, stderr, code := runCLISplit(t, dir, "resolve")
			want := "  fix: create " + filepath.FromSlash(tc.hint) + " with `id: spec-session`\n"
			if code != 1 || !strings.Contains(stderr, want) {
				t.Fatalf("exit %d, want hint %q in %s", code, want, stderr)
			}
		})
	}
}
