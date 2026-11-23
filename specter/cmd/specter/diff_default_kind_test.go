// CLI test for the default kind of `specter diff`.
//
// @spec spec-diff
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	specdiff "github.com/Hanalyx/specter/internal/diff"
	"github.com/Hanalyx/specter/internal/parser"
)

// `specter diff <path1> <path2>` with no kind argument runs the spec kind and
// prints what v1.x printed. The CLI has no explicit spelling for the spec
// kind (AC-12 was withdrawn), so the reference is the spec-kind engine itself:
// specdiff.DiffSpecs called in-process on the same two revisions. The coverage
// kind is run on the same two arguments to show the two kinds do not agree on
// this input, so a dispatcher that picked the other kind fails here.
//
// @ac AC-11
func TestDiff_NoKindArgumentDispatchesSpecKind(t *testing.T) {
	t.Run("spec-diff/AC-11/no kind argument dispatches the spec kind", func(t *testing.T) {
		env := hermeticGitEnv(t)
		dir := t.TempDir()
		specPath := filepath.Join(dir, "a.spec.yaml")

		mustGit(t, dir, env, "init", "--quiet", "--initial-branch=main")
		if err := os.WriteFile(specPath, []byte(specV1), 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, env, "add", "a.spec.yaml")
		mustGit(t, dir, env, "commit", "--quiet", "-m", "v1")
		// HEAD~1 must hold v1 and the working tree v2, as in the AC input:
		// the first argument is read from git, the second from disk.
		if err := os.WriteFile(specPath, []byte(specV2), 0644); err != nil {
			t.Fatal(err)
		}
		mustGit(t, dir, env, "add", "a.spec.yaml")
		mustGit(t, dir, env, "commit", "--quiet", "-m", "v2")

		out, code := runIn(t, dir, env, os.Args[0], "diff", "a.spec.yaml@HEAD~1", "a.spec.yaml")
		if code != 0 {
			t.Fatalf("exit = %d, want 0. output:\n%s", code, out)
		}

		// v1.x output for this pair, byte for byte. Removing AC-02 makes the
		// change breaking; the rest is the per-item listing in v1.x order:
		// criteria, then constraints, then dependencies.
		const want = "spec example 1.0.0 → 2.0.0 [breaking]\n" +
			"\n" +
			"  ~AC-01: First AC → First AC - updated description\n" +
			"  -AC-02: Second AC\n" +
			"  +AC-03: Third AC\n" +
			"  +C-02: New constraint\n" +
			"  ~depends_on auth: any → ^1.0.0\n"
		if out != want {
			t.Errorf("output differs from the v1.x spec-kind report.\n got:\n%s\nwant:\n%s", out, want)
		}

		// The classification the CLI printed is the one the spec-kind engine
		// computes for these two revisions.
		before := parser.ParseSpec(specV1)
		after := parser.ParseSpec(specV2)
		if !before.OK || !after.OK {
			t.Fatalf("fixture specs do not parse: %v %v", before.Errors, after.Errors)
		}
		engine := specdiff.DiffSpecs(*before.Value, *after.Value)
		if engine.Class != specdiff.ChangeBreaking {
			t.Fatalf("fixture is not a breaking change for the spec kind (got %q), so it cannot tell the kinds apart", engine.Class)
		}
		header := strings.SplitN(out, "\n", 2)[0]
		if !strings.HasSuffix(header, "["+string(engine.Class)+"]") {
			t.Errorf("header %q does not carry the spec-kind classification %q", header, engine.Class)
		}

		// The coverage kind, given the same two arguments, does something
		// else: it cannot read a spec revision as a coverage report.
		covOut, covCode := runIn(t, dir, env, os.Args[0], "diff", "coverage", "a.spec.yaml@HEAD~1", "a.spec.yaml")
		if covCode == code && covOut == out {
			t.Errorf("the coverage kind produced the same result as the default, so this input does not show which kind ran:\n%s", covOut)
		}
		if covCode == 0 {
			t.Errorf("`diff coverage` accepted a spec file, exit 0:\n%s", covOut)
		}
	})
}
