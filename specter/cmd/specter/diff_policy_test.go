// @spec spec-diff
package main

import (
	"strings"
	"testing"
)

// @ac AC-22
// @ac AC-23
// @ac AC-24
// @ac AC-25
// @ac AC-26
func TestDiffPolicy(t *testing.T) {
	base := minimalValidSpec("example", 2)
	policy := func(value string) string {
		return strings.Replace(base, "enforcement: error", "enforcement: "+value, 1)
	}
	implicit := strings.Replace(base, "      enforcement: error\n", "", 1)
	check := func(t *testing.T, old, next, class, row string) {
		t.Helper()
		dir := t.TempDir()
		writeRawFile(t, dir, "old.spec.yaml", old)
		writeRawFile(t, dir, "new.spec.yaml", next)
		for _, gate := range []bool{false, true} {
			args := []string{"diff", "old.spec.yaml", "new.spec.yaml"}
			want := 0
			if gate {
				args = append(args, "--exit-code")
				if class == "breaking" {
					want = 10
				}
			}
			out, err, code := runCLISplit(t, dir, args...)
			if code != want || out != "spec example 1.0.0 → 1.0.0 ["+class+"]\n\n  "+row+"\n" {
				t.Errorf("%v: exit %d want %d, output %q, stderr %s", args, code, want, out, err)
			}
		}
	}
	t.Run("spec-diff/AC-22/weaker", func(t *testing.T) {
		check(t, base, strings.Replace(policy("warning"), "MUST work correctly", "MUST validate input", 1), "breaking", "~C-01: MUST work correctly → MUST validate input\n  ~C-01: enforcement: error → warning")
		check(t, base, policy("warning"), "breaking", "~C-01: enforcement: error → warning")
		check(t, policy("warning"), policy("info"), "breaking", "~C-01: enforcement: warning → info")
		check(t, base, implicit, "breaking", "~C-01: enforcement: error → default (warning)")
	})
	t.Run("spec-diff/AC-23/stronger", func(t *testing.T) {
		check(t, implicit, base, "breaking", "~C-01: enforcement: default (warning) → error")
		check(t, policy("info"), base, "breaking", "~C-01: enforcement: info → error")
	})
	t.Run("spec-diff/AC-24/weaker", func(t *testing.T) {
		check(t, base, minimalValidSpec("example", 3), "breaking", "~tier: 2 → 3")
		check(t, policy("info"), minimalValidSpec("example", 3), "breaking", "~tier: 2 → 3\n  ~C-01: enforcement: info → error")
	})
	t.Run("spec-diff/AC-25/stronger", func(t *testing.T) {
		check(t, base, minimalValidSpec("example", 1), "breaking", "~tier: 2 → 1")
		check(t, base, strings.Replace(minimalValidSpec("example", 1), "enforcement: error", "enforcement: info", 1), "breaking", "~tier: 2 → 1\n  ~C-01: enforcement: error → info")
	})
	t.Run("spec-diff/AC-26/equivalent defaults", func(t *testing.T) {
		check(t, implicit, policy("warning"), "patch", "~C-01: enforcement: default (warning) → warning")
		check(t, policy("warning"), implicit, "patch", "~C-01: enforcement: warning → default (warning)")
	})
}
