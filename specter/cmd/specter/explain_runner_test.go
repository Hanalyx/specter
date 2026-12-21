// @spec spec-explain
package main

import (
	"strings"
	"testing"
)

// @ac AC-27
func TestExplainRunnerPair(t *testing.T) {
	t.Run("spec-explain/AC-27/runner examples", func(t *testing.T) {
		for _, tc := range []struct{ file, marker, runner string }{
			{"demo_test.go", "//", `t.Run("user-create/AC-01", func(t *testing.T) {`},
			{"demo.test.ts", "//", `it('user-create/AC-01', () => {`},
			{"demo.test.js", "//", `it('user-create/AC-01', () => {`},
			{"test_demo.py", "#", "@pytest.mark.spec(\"user-create\", \"AC-01\")\n    def test_user_create_ac_01():"},
		} {
			t.Run(tc.file, func(t *testing.T) {
				dir := t.TempDir()
				writeSpec(t, dir, "user-create.spec.yaml", minimalValidSpec("user-create", 2, "AC-01"))
				writeRawFile(t, dir, tc.file, "")
				out, code := runCLI(t, dir, "explain", "user-create:AC-01")
				want := tc.marker + " @spec user-create\n    " + tc.marker + " @ac AC-01"
				if code != 0 || !strings.Contains(out, want) || !strings.Contains(out, tc.runner) || strings.Contains(out, "@spec user_create") {
					t.Fatalf("exit %d, want %q and %q in output:\n%s", code, want, tc.runner, out)
				}
			})
		}
	})
}
