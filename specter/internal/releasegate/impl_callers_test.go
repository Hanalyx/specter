package releasegate

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The repository root, from internal/releasegate. Only the guard reads it,
// and only the three caller files.
const implRepoRoot = "../../.."

func implReadRepo(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(implRepoRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// implCallerRoot carries the three caller files' contents.
func implCallerRoot(t *testing.T, ci, pre, mk string) CallerFiles {
	t.Helper()
	return CallerFiles{CI: []byte(ci), PreRelease: []byte(pre), Makefile: []byte(mk)}
}

// implGuard renders CheckCallers the way check-callers prints it.
func implGuard(t *testing.T, in CallerFiles) (int, string) {
	t.Helper()
	var out bytes.Buffer
	vs := CheckCallers(in)
	for _, v := range vs {
		fmt.Fprintf(&out, "caller: %s: %s\n", v.File, v.Reason)
	}
	if len(vs) > 0 {
		out.WriteString("check-callers: FAIL\n")
		return 1, out.String()
	}
	out.WriteString("check-callers: PASS\n")
	return 0, out.String()
}

// The real callers, read from this checkout, have no violation: the two
// workflows for AC-18 and the Makefile for AC-23.
//
// @spec spec-release-gate
// @ac AC-18 AC-23
func TestImplGuardPassesOnRealCallers(t *testing.T) {
	vs := CheckCallers(implCallerRoot(t, implReadRepo(t, CIWorkflow), implReadRepo(t, PreReleaseWorkflow), implReadRepo(t, MakefilePath)))
	only := func(files ...string) []Violation {
		var out []Violation
		for _, v := range vs {
			for _, f := range files {
				if v.File == f {
					out = append(out, v)
				}
			}
		}
		return out
	}
	t.Run("spec-release-gate/AC-18/real workflows pass the guard", func(t *testing.T) {
		if v := only(CIWorkflow, PreReleaseWorkflow); len(v) > 0 {
			t.Fatalf("%+v", v)
		}
	})
	t.Run("spec-release-gate/AC-23/real Makefile passes the guard", func(t *testing.T) {
		if v := only(MakefilePath); len(v) > 0 {
			t.Fatalf("%+v", v)
		}
	})
}

// implGateLine is the gate step as both real workflows write it.
const implGateLine = "        run: make release-gate\n"

func implMustReplace(t *testing.T, s, old, new string) string {
	t.Helper()
	if !strings.Contains(s, old) {
		t.Fatalf("fixture does not contain %q", old)
	}
	return strings.Replace(s, old, new, 1)
}

// implJobHeader returns the line that opens the job holding the gate step.
func implJobHeader(t *testing.T, wf string) string {
	t.Helper()
	idx := strings.Index(wf, implGateLine)
	if idx < 0 {
		t.Fatal("no gate step")
	}
	lines := strings.Split(wf[:idx], "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		if strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "   ") && strings.HasSuffix(l, ":") {
			return l + "\n"
		}
	}
	t.Fatal("no job header")
	return ""
}

// Each workflow fails the guard under each of AC-18's ten mutations, plus a
// wrong working directory and a second gate step.
//
// @spec spec-release-gate
// @ac AC-18
func TestImplGuardRejectsWorkflowMutations(t *testing.T) {
	mk := implReadRepo(t, MakefilePath)
	for _, file := range []string{CIWorkflow, PreReleaseWorkflow} {
		base := implReadRepo(t, file)
		header := implJobHeader(t, base)
		// A needed job: add one, make the gate job need it, then disable it.
		withNeeded := implMustReplace(t, base, "jobs:\n", "jobs:\n  prep:\n    runs-on: ubuntu-latest\n    if: false\n    steps:\n      - run: echo prep\n")
		withNeeded = implMustReplace(t, withNeeded, header, header+"    needs: [prep]\n")

		mutations := map[string]string{
			"step removed":           implMustReplace(t, base, implGateLine, "        run: echo skipped\n"),
			"step commented":         implMustReplace(t, base, implGateLine, "        # run: make release-gate\n        run: echo skipped\n"),
			"step if false":          implMustReplace(t, base, implGateLine, implGateLine+"        if: false\n"),
			"job if false":           implMustReplace(t, base, header, header+"    if: false\n"),
			"needed job if false":    withNeeded,
			"step continue-on-error": implMustReplace(t, base, implGateLine, implGateLine+"        continue-on-error: true\n"),
			"job continue-on-error":  implMustReplace(t, base, header, header+"    continue-on-error: true\n"),
			"or true":                implMustReplace(t, base, implGateLine, "        run: make release-gate || true\n"),
			"or colon":               implMustReplace(t, base, implGateLine, "        run: make release-gate || :\n"),
			"semicolon true":         implMustReplace(t, base, implGateLine, "        run: make release-gate; true\n"),
			"wrong directory":        implMustReplace(t, base, implGateLine, implGateLine+"        working-directory: .\n"),
			"second gate step":       implMustReplace(t, base, implGateLine, implGateLine+"      - run: make release-gate\n"),
		}
		for name, mutated := range mutations {
			t.Run("spec-release-gate/AC-18/"+filepath.Base(file)+" "+name+" fails", func(t *testing.T) {
				ci, pre := implReadRepo(t, CIWorkflow), implReadRepo(t, PreReleaseWorkflow)
				if file == CIWorkflow {
					ci = mutated
				} else {
					pre = mutated
				}
				code, out := implGuard(t, implCallerRoot(t, ci, pre, mk))
				if code != 1 || !strings.Contains(out, "caller: "+file+": ") || !strings.HasSuffix(out, "check-callers: FAIL\n") {
					t.Fatalf("exit %d:\n%s", code, out)
				}
			})
		}
	}
}

// The pre-release job fails the guard without each piece of its toolchain or
// with a downloaded binary, and passes with equivalent spellings.
//
// @spec spec-release-gate
// @ac AC-19
func TestImplGuardRejectsToolchainGaps(t *testing.T) {
	ci, mk := implReadRepo(t, CIWorkflow), implReadRepo(t, MakefilePath)
	pre := implReadRepo(t, PreReleaseWorkflow)
	// The release-gate job alone, so a removal cannot be satisfied by another job.
	start := strings.Index(pre, "  release-gate:\n")
	end := strings.Index(pre, "  # --- Tier 3")
	if start < 0 || end < start {
		t.Fatal("pre-release workflow layout changed")
	}
	job := pre[start:end]
	cases := map[string]string{
		"setup-go removed": implMustReplace(t, job,
			"      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0\n        with:\n          go-version-file: specter/go.mod\n          cache-dependency-path: specter/go.sum\n", ""),
		"setup-go reads another file": implMustReplace(t, job, "go-version-file: specter/go.mod", "go-version-file: go.mod"),
		"setup-node removed": implMustReplace(t, job,
			"      - uses: actions/setup-node@48b55a011bda9f5d6aeb4c2d9c7362e8dae4041e # v6.4.0\n", "      - uses: actions/cache@v4\n"),
		"setup-node other major": implMustReplace(t, job, "node-version: \"20\"", "node-version: \"22\""),
		"setup-node unpinned":    implMustReplace(t, job, "node-version: \"20\"", "node-version: lts/*"),
		"npm ci removed":         implMustReplace(t, job, "        run: npm ci\n", "        run: npm install\n"),
		"npm ci wrong directory": implMustReplace(t, job, "        working-directory: specter/vscode-extension\n        run: npm ci\n", "        run: npm ci\n"),
		"make build removed":     implMustReplace(t, job, "        run: make build\n", "        run: echo no build\n"),
		"make build disabled":    implMustReplace(t, job, "        run: make build\n", "        run: make build\n        if: false\n"),
		"downloaded binary": implMustReplace(t, job, "      - name: Release gate\n",
			"      - uses: actions/download-artifact@v4\n        with:\n          name: specter-binary\n      - name: Release gate\n"),
		"curl binary": implMustReplace(t, job, "      - name: Release gate\n",
			"      - run: curl -L -o bin/specter https://example.invalid/specter\n      - name: Release gate\n"),
		"gate before build": implMustReplace(t, job, "      - name: Build the candidate binary\n        run: make build\n\n      - name: Release gate\n        run: make release-gate\n",
			"      - name: Release gate\n        run: make release-gate\n\n      - name: Build the candidate binary\n        run: make build\n"),
	}
	for name, mutatedJob := range cases {
		t.Run("spec-release-gate/AC-19/"+name+" fails", func(t *testing.T) {
			mutated := pre[:start] + mutatedJob + pre[end:]
			code, out := implGuard(t, implCallerRoot(t, ci, mutated, mk))
			if code != 1 || !strings.Contains(out, "caller: "+PreReleaseWorkflow+": ") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}
	t.Run("spec-release-gate/AC-19/equivalent setup spellings pass", func(t *testing.T) {
		alt := implMustReplace(t, job, "        working-directory: specter/vscode-extension\n        run: npm ci\n", "        run: cd vscode-extension && npm ci\n")
		alt = implMustReplace(t, alt, "        run: make build\n", "        working-directory: .\n        run: make -C specter build\n")
		if code, out := implGuard(t, implCallerRoot(t, ci, pre[:start]+alt+pre[end:], mk)); code != 0 {
			t.Fatalf("equivalent forms rejected: exit %d:\n%s", code, out)
		}
	})
}

// The Makefile fails the guard under each of AC-23's nine mutations and
// several equivalent spellings of them.
//
// @spec spec-release-gate
// @ac AC-23
func TestImplGuardRejectsMakefileMutations(t *testing.T) {
	ci, pre := implReadRepo(t, CIWorkflow), implReadRepo(t, PreReleaseWorkflow)
	base := implReadRepo(t, MakefilePath)
	prereq := "prerelease: check test-race vulncheck dogfood release-gate\n"
	recipe := "\t./bin/release-gate run\n"
	cases := map[string]string{
		"prerequisite removed":    implMustReplace(t, base, prereq, "prerelease: check test-race vulncheck dogfood\n"),
		"prerequisite commented":  implMustReplace(t, base, prereq, "# "+prereq),
		"ignore all":              base + "\n.IGNORE:\n",
		"ignore release-gate":     base + "\n.IGNORE: release-gate\n",
		"makeflags ignore errors": base + "\nMAKEFLAGS += -i\n",
		"makeflags long form":     base + "\nexport MAKEFLAGS += --ignore-errors\n",
		"makeflags cluster":       base + "\nMAKEFLAGS := -ki\n",
		"target-specific":         base + "\nprerelease: MAKEFLAGS += -i\n",
		"dash prefix":             implMustReplace(t, base, recipe, "\t-./bin/release-gate run\n"),
		"at dash prefix":          implMustReplace(t, base, recipe, "\t@-./bin/release-gate run\n"),
		"or true":                 implMustReplace(t, base, recipe, "\t./bin/release-gate run || true\n"),
		"or colon":                implMustReplace(t, base, recipe, "\t./bin/release-gate run ||:\n"),
		"semicolon true":          implMustReplace(t, base, recipe, "\t./bin/release-gate run; true\n"),
		"continued or true":       implMustReplace(t, base, recipe, "\t./bin/release-gate \\\n\t  run || true\n"),
	}
	for name, mk := range cases {
		t.Run("spec-release-gate/AC-23/"+name+" fails", func(t *testing.T) {
			code, out := implGuard(t, implCallerRoot(t, ci, pre, mk))
			if code != 1 || !strings.Contains(out, "caller: "+MakefilePath+": ") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}
}

// The prerequisite_removed mutation is judged on prerequisites merged across
// every rule line, as make merges them: a separate `prerelease: release-gate`
// line keeps the gate in place, and an assignment that only looks like a rule
// does not.
//
// @spec spec-release-gate
// @ac AC-23
func TestImplGuardMergesPrerequisitesAcrossRuleLines(t *testing.T) {
	ci, pre := implReadRepo(t, CIWorkflow), implReadRepo(t, PreReleaseWorkflow)
	t.Run("spec-release-gate/AC-23/prerequisite on a separate rule line passes", func(t *testing.T) {
		mk := "prerelease: check\n\t@echo done\n\nrelease-gate: build\n\t./bin/release-gate run\n\n" +
			"prerelease: \\\n  release-gate\n"
		if code, out := implGuard(t, implCallerRoot(t, ci, pre, mk)); code != 0 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
	})
	t.Run("spec-release-gate/AC-23/assignment is not a prerequisite", func(t *testing.T) {
		mk := "prerelease: check\nX := prerelease: release-gate\nrelease-gate:\n\tfalse\n"
		if code, _ := implGuard(t, implCallerRoot(t, ci, pre, mk)); code != 1 {
			t.Fatal("assignment read as a prerequisite")
		}
	})
}
