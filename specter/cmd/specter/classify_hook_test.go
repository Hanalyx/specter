// @spec spec-classify
package main

import (
	"encoding/json"
	"go/ast"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/manifest"
)

// @ac AC-02
func TestClassifyNewBranch(t *testing.T) {
	t.Run("spec-classify/AC-02", func(t *testing.T) {
		dir := setupBareGitRepo(t)
		base := runGitInDir(t, dir, "rev-parse", "HEAD")
		remote := commitC37(t, dir, "remote", map[string]string{"remote.md": "remote\n"})
		runGitInDir(t, dir, "update-ref", "refs/remotes/origin/main", remote)
		runGitInDir(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
		runGitInDir(t, dir, "checkout", "-qb", "local", base)
		local := commitC37(t, dir, "local", map[string]string{"new.go": "package p\n"})
		const zero = manifest.ZeroSha

		t.Run("hook", func(t *testing.T) {
			bin := buildPushDiffProbe(t)
			check := func(t *testing.T, head, remote string, wantCode int, wantTrace string) {
				t.Helper()
				out, code, trace := runPushDiffProbe(t, bin, dir, pushLine(head, remote), false, "pre-push-check")
				if code != wantCode || trace != wantTrace {
					t.Errorf("hook exit %d, shared classifier input %q; want %d, %q\n%s", code, trace, wantCode, wantTrace, out)
				}
				if wantCode == 1 && !strings.Contains(out, "new.go") {
					t.Errorf("hook diagnostic missing new.go: %s", out)
				}
			}
			t.Run("merge base", func(t *testing.T) { check(t, local, zero, 1, "[new.go]\n") })
			t.Run("deleted ref", func(t *testing.T) { check(t, zero, remote, 0, "") })
			runGitInDir(t, dir, "symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
			t.Run("no origin HEAD", func(t *testing.T) { check(t, local, zero, 0, "") })
		})
		t.Run("driver/merge base", func(t *testing.T) {
			assertClassifyReport(t, dir, base+".."+local, "", 0, map[string][]string{"implementation": {"new.go"}}, nil, nil, nil)
		})
		for _, rev := range []string{zero + ".." + local, base + ".." + zero} {
			t.Run("driver/"+rev, func(t *testing.T) {
				assertClassifyRefusal(t, dir, "unmet_precondition", zero, rev)
			})
		}
	})
}

type hookRangeWant struct {
	buckets    map[string][]string
	formatting []string
	hookExit   int
	failure    string // reason for impl.go, when its committed base cannot be compared
}

func checkHookRange(t *testing.T, dir, base, head string, want hookRangeWant) {
	t.Helper()
	t.Run("hook", func(t *testing.T) {
		out, code := runCLIWithStdin(t, dir, pushLine(head, base), "pre-push-check")
		if code != want.hookExit {
			t.Errorf("hook exit %d, want %d\n%s", code, want.hookExit, out)
		}
	})
	t.Run("shared_summary", func(t *testing.T) {
		t.Chdir(dir)
		changes, err := gitDiffChanges(base, head)
		if err != nil {
			t.Fatal(err)
		}
		diff, err := gitDiffUnified(base, head)
		if err != nil && want.failure != "read" {
			t.Fatal(err)
		}
		s := manifest.SummarizePushDiff(changes, diff)
		for name, paths := range map[string][]string{
			"test": s.TestFilesChanged, "spec": s.SpecFilesChanged,
			"doc": s.DocFilesChanged, "implementation": s.ImplFilesChanged,
		} {
			if !slices.Equal(paths, want.buckets[name]) {
				t.Errorf("SummarizePushDiff %s = %v, want %v", name, paths, want.buckets[name])
			}
		}
	})
	var failures map[string]string
	var forbidden []string
	plainExit, forbidExit := 0, 0
	if len(want.buckets["implementation"]) > 0 {
		forbidden, forbidExit = []string{"implementation"}, 11
	}
	if want.failure != "" {
		failures = map[string]string{"impl.go": want.failure}
		plainExit, forbidExit = 12, 12
	}
	t.Run("driver/plain", func(t *testing.T) {
		assertClassifyReport(t, dir, base+".."+head, "", plainExit, want.buckets, want.formatting, nil, failures)
	})
	t.Run("driver/forbid implementation", func(t *testing.T) {
		assertClassifyReport(t, dir, base+".."+head, "implementation", forbidExit, want.buckets, want.formatting, forbidden, failures)
	})
}

// @ac AC-04
func TestClassifyHookParity(t *testing.T) {
	t.Run("spec-classify/AC-04", func(t *testing.T) {
		impl := hookRangeWant{buckets: map[string][]string{"implementation": {"impl.go"}}, hookExit: 1}
		format := hookRangeWant{formatting: []string{"impl.go"}}
		testEdit := c37TestFile + "\nfunc TestG(t *testing.T) {}\n"
		for _, tc := range []struct {
			name  string
			files map[string]string
			want  hookRangeWant
		}{
			{"docs and spec", map[string]string{"README.md": "doc\n", "p.spec.yaml": "spec: {}\n"}, hookRangeWant{buckets: map[string][]string{"doc": {"README.md"}, "spec": {"p.spec.yaml"}}}},
			{"other only", map[string]string{"go.mod": "module p\n"}, hookRangeWant{buckets: map[string][]string{"other": {"go.mod"}}}},
			{"test only", map[string]string{"impl_test.go": testEdit}, hookRangeWant{buckets: map[string][]string{"test": {"impl_test.go"}}}},
			{"implementation only", map[string]string{"impl.go": c37ExecChange}, impl},
			{"implementation plus annotation", map[string]string{"impl.go": c37ExecChange, "impl_test.go": c37TestFile + "// @ac AC-02\n"}, hookRangeWant{buckets: map[string][]string{"test": {"impl_test.go"}, "implementation": {"impl.go"}}}},
			{"import regrouping", map[string]string{"impl.go": c37FormatOnly}, format},
			{"regrouping plus test", map[string]string{"impl.go": c37FormatOnly, "impl_test.go": testEdit}, hookRangeWant{buckets: map[string][]string{"test": {"impl_test.go"}}, formatting: format.formatting}},
			{"added Go", map[string]string{"new.go": c37Base}, hookRangeWant{buckets: map[string][]string{"implementation": {"new.go"}}, hookExit: 1}},
			{"preserved blank line", map[string]string{"impl.go": strings.Replace(c37Base, "\n\treturn nil", "\n\n\treturn nil", 1)}, impl},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir, base := setupC37Repo(t)
				head := commitC37(t, dir, tc.name, tc.files)
				checkHookRange(t, dir, base, head, tc.want)
			})
		}
		for _, tc := range c37SemanticChanges {
			t.Run(tc.name, func(t *testing.T) {
				dir, base := setupC37Repo(t)
				head := commitC37(t, dir, tc.name, map[string]string{"impl.go": tc.head})
				checkHookRange(t, dir, base, head, impl)
			})
		}
		for _, tc := range []struct {
			name, path, before, after string
			want                      hookRangeWant
		}{
			{"comment edited", "impl.go", c37Base + "// first\n", c37Base + "// second\n", impl},
			{"Python whitespace", "impl.py", "x = 1\n", "x = 1 \n", hookRangeWant{buckets: map[string][]string{"implementation": {"impl.py"}}, hookExit: 1}},
			{"unparseable Go base", "impl.go", classifyBrokenGo, c37Base, hookRangeWant{buckets: impl.buckets, hookExit: 1, failure: "parse"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := setupBareGitRepo(t)
				base := commitC37(t, dir, "base", map[string]string{tc.path: tc.before})
				head := commitC37(t, dir, tc.name, map[string]string{tc.path: tc.after})
				checkHookRange(t, dir, base, head, tc.want)
			})
		}
		for _, tc := range []struct {
			name, source string
			want         hookRangeWant
		}{
			{"UTF-8 formatting", c37FormatOnly, hookRangeWant{formatting: []string{"café.go"}}},
			{"UTF-8 semantic", c37ExecChange, hookRangeWant{buckets: map[string][]string{"implementation": {"café.go"}}, hookExit: 1}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := setupBareGitRepo(t)
				runGitInDir(t, dir, "config", "core.quotePath", "true")
				base := commitC37(t, dir, "base", map[string]string{"café.go": c37Base})
				head := commitC37(t, dir, tc.name, map[string]string{"café.go": tc.source})
				checkHookRange(t, dir, base, head, tc.want)
			})
		}
		t.Run("deleted Go", func(t *testing.T) {
			dir := setupBareGitRepo(t)
			base := commitC37(t, dir, "base", map[string]string{"old.go": c37Base})
			runGitInDir(t, dir, "rm", "old.go")
			head := commitC37(t, dir, "delete", nil)
			checkHookRange(t, dir, base, head, hookRangeWant{buckets: map[string][]string{"implementation": {"old.go"}}, hookExit: 1})
		})
		t.Run("unreadable Go base", func(t *testing.T) {
			dir, base := setupC37Repo(t)
			head := commitC37(t, dir, "regroup", map[string]string{"impl.go": c37FormatOnly})
			removeClassifyObject(t, dir, base+":impl.go")
			checkHookRange(t, dir, base, head, hookRangeWant{buckets: impl.buckets, hookExit: 1, failure: "read"})
		})
		for _, tc := range []struct {
			name, message, committed, workPath, workBody string
			stage                                        bool
			want                                         hookRangeWant
		}{
			{"staged semantic edit", "regroup", c37FormatOnly, "impl.go", c37ExecChange, true, format},
			{"base in worktree", "flip", c37ExecChange, "impl.go", c37Base, false, impl},
			{"trailer", "flip\n\nFormat-Only: true", c37ExecChange, "", "", false, impl},
			{"invalid manifest semantic", "flip", c37ExecChange, "specter.yaml", ": : not yaml\n", false, impl},
			{"invalid manifest format", "regroup", c37FormatOnly, "specter.yaml", ": : not yaml\n", false, format},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir, base := setupC37Repo(t)
				head := commitC37(t, dir, tc.message, map[string]string{"impl.go": tc.committed})
				if tc.workPath != "" {
					writeRawFile(t, dir, tc.workPath, tc.workBody)
				}
				if tc.stage {
					runGitInDir(t, dir, "add", tc.workPath)
				}
				checkHookRange(t, dir, base, head, tc.want)
			})
		}
		for _, tc := range pushGrammarFixtures() {
			t.Run("grammar-"+tc.name, func(t *testing.T) {
				dir, base, head, path := tc.commits(t)
				bucket := "test"
				if tc.docs {
					bucket = "doc"
				}
				want := hookRangeWant{buckets: map[string][]string{bucket: {path}}, hookExit: tc.exit}
				switch tc.impl {
				case grammarSemanticImpl:
					want.buckets["implementation"] = []string{"impl.go"}
				case grammarBaseImpl:
				default:
					want.formatting = []string{"impl.go"}
				}
				checkHookRange(t, dir, base, head, want)
			})
		}
	})
}

// Instrument the shared function in a Go build overlay. The private copy has
// the same body and no trace. Changing the binding only in a classify process
// also works when both commands call through the same range reader.
func buildPushDiffProbe(t *testing.T) string {
	t.Helper()
	p := surfaceProbe{t.TempDir(), map[string]string{}}
	fs := token.NewFileSet()
	const pkg = "../../internal/manifest"
	for file, f := range parseProductionFiles(t, fs, pkg) {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "SummarizePushDiff" {
				continue
			}
			source := surfaceRead(t, file)
			start := fs.Position(fn.Name.Pos()).Offset
			endName := fs.Position(fn.Name.End()).Offset
			body := fs.Position(fn.Body.Lbrace).Offset + 1
			end := fs.Position(fn.End()).Offset
			changes := fn.Type.Params.List[0].Names[0].Name
			private := "func probePrivatePushDiff" + source[endName:end]
			observed := "probeObservedPushDiff" + source[endName:body] + "\nrecordProbePaths(" + changes + ")\n"
			p.replace(t, file, source[:start]+observed+source[body:]+"\n"+private+"\n")
		}
	}
	if len(p.replacements) != 1 {
		t.Fatalf("found %d definitions of manifest.SummarizePushDiff, want 1", len(p.replacements))
	}
	p.replace(t, pkg+"/classify_probe.go", `package manifest
import ("fmt"; "os")
var SummarizePushDiff = probeObservedPushDiff
func init() {
	if os.Args[1] == "classify" && os.Getenv("SPECTER_PROBE_PRIVATE") == "1" {
		SummarizePushDiff = probePrivatePushDiff
	}
}
func recordProbePaths(changes []FileChange) {
	f, err := os.OpenFile(os.Getenv("SPECTER_PROBE_TRACE"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil { panic(err) }
	var paths []string
	for _, c := range changes { paths = append(paths, c.Path) }
	if _, err := fmt.Fprintln(f, paths); err != nil { panic(err) }
	if err := f.Close(); err != nil { panic(err) }
}
`)
	b, err := json.Marshal(map[string]any{"Replace": p.replacements})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(p.dir, "overlay.json")
	if err := os.WriteFile(overlay, b, 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(p.dir, "specter")
	if out, err := exec.Command("go", "build", "-overlay", overlay, "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build classifier probe: %v\n%s", err, out)
	}
	return bin
}

func runPushDiffProbe(t *testing.T, bin, dir, stdin string, private bool, args ...string) (string, int, string) {
	t.Helper()
	traceDir := t.TempDir()
	writeRawFile(t, traceDir, "trace", "")
	trace := filepath.Join(traceDir, "trace")
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), "SPECTER_PROBE_TRACE="+trace, "SPECTER_PROBE_PRIVATE=0")
	if private {
		cmd.Env = append(cmd.Env, "SPECTER_PROBE_PRIVATE=1")
	}
	out, err := cmd.CombinedOutput()
	if err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return string(out), cmd.ProcessState.ExitCode(), surfaceRead(t, trace)
}

// @ac AC-04
func TestClassifyHookOwnership(t *testing.T) {
	t.Run("spec-classify/AC-04/ownership", func(t *testing.T) {
		bin := buildPushDiffProbe(t)
		dir, base := setupC37Repo(t)
		head := commitC37(t, dir, "flip", map[string]string{"impl.go": c37ExecChange})
		const wantTrace = "[impl.go]\n"
		t.Run("hook", func(t *testing.T) {
			for _, private := range []bool{false, true} {
				out, code, trace := runPushDiffProbe(t, bin, dir, pushLine(head, base), private, "pre-push-check")
				if code != 1 || trace != wantTrace {
					t.Errorf("private=%t: hook exit %d, trace %q; want 1, %q\n%s", private, code, trace, wantTrace, out)
				}
			}
		})
		t.Run("driver", func(t *testing.T) {
			args := []string{"classify", base + ".." + head, "--json"}
			out, code, trace := runPushDiffProbe(t, bin, dir, "", false, args...)
			if code != 0 || trace != wantTrace {
				t.Fatalf("classify exit %d, trace %q; want 0, %q\n%s", code, trace, wantTrace, out)
			}
			privateOut, privateCode, privateTrace := runPushDiffProbe(t, bin, dir, "", true, args...)
			if privateCode != code || privateOut != out {
				t.Fatalf("private classifier changed exit or output: exit %d\n%s\noriginal:\n%s", privateCode, privateOut, out)
			}
			if privateTrace != "" {
				t.Errorf("private classifier still reached the observed function: %q", privateTrace)
			}
		})
	})
}
