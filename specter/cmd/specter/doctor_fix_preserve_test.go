// @spec spec-doctor
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @ac AC-40
func TestDoctorFixPreservesUnsafeTrustLevels(t *testing.T) {
	for _, tc := range []struct{ name, data, reason, rewritten string }{
		{"flow", "spec: {id: a, trust_level: high}\n", "flow", ""},
		{"wrapped flow", "spec: {id: a,\n  trust_level: high, version: 1.0.0}\n", "flow", ""},
		{"anchor", "spec:\n  id: a\n  trust_level: &value high\n  other: *value\n", "anchor", ""},
		{"double quoted across keys", "spec:\n  id: a\n  trust_level: \"first\n    # second\"\n  version: 1.0.0\n", "spans multiple lines", ""},
		{"single quoted at EOF", "spec:\n  id: a\n  trust_level: 'first\n\n    # second'", "spans multiple lines", ""},
		{"safe control", "spec:\n  id: a\n  trust_level: high\n", "", "spec:\n  id: a\n"},
		{"quoted entry followed by a comment", "spec:\n  id: a\n  'trust_level': \"first # second\"\n    # user comment\n", "", "spec:\n  id: a\n    # user comment\n"},
	} {
		t.Run("spec-doctor/AC-40/"+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeSpec(t, dir, "a.spec.yaml", tc.data)
			name := filepath.Join("specs", "a.spec.yaml")
			for _, flag := range []string{"--dry-run", "--yes"} {
				out, errOut, code := runCLISplit(t, dir, "doctor", "--fix", flag)
				if code != 0 {
					t.Fatalf("%s exit %d: %s %s", flag, code, out, errOut)
				}
				after, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				want := tc.data
				if tc.reason != "" {
					if strings.Count(out, "  skip "+name+" — ") != 1 || !strings.Contains(out, "1 file(s) need manual edit") || strings.Contains(out, "rewritten") {
						t.Errorf("%s did not report exactly one refused file:\n%s", flag, out)
					}
					for _, line := range strings.Split(out, "\n") {
						if strings.HasPrefix(line, "  skip ") && !strings.Contains(line, tc.reason) {
							t.Errorf("%s skip line lacks %q: %s", flag, tc.reason, line)
						}
					}
				} else {
					action := "would rewrite"
					if flag == "--yes" {
						want = tc.rewritten
						action = "rewrite"
					}
					if !strings.Contains(out, "  "+action+" "+name+" (strip-trust-level)") {
						t.Errorf("%s missing rewrite line:\n%s", flag, out)
					}
				}
				if string(after) != want {
					t.Fatalf("%s: file = %q, want %q", flag, after, want)
				}
			}
		})
	}
}
