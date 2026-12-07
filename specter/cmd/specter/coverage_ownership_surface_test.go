// @spec spec-coverage
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The overlay instruments two existing decisions in copies of the shipped
// sources. Each process exercises its real command path, including sync's
// delegated phase. With identical all-passed inputs we can distinguish a
// computed verdict from an independent count which happens to agree with it.
type surfaceProbe struct {
	dir          string
	replacements map[string]string
}

func (p *surfaceProbe) replace(t *testing.T, original, body string) {
	t.Helper()
	abs, err := filepath.Abs(original)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(p.dir, fmt.Sprintf("%d-%s", len(p.replacements), filepath.Base(original)))
	if err := os.WriteFile(dest, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	p.replacements[abs] = dest
}

func (p *surfaceProbe) instrumentMethod(t *testing.T, file, method string, prologue func(*ast.FuncDecl) string) {
	t.Helper()
	src := surfaceRead(t, file)
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, file, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Recv == nil || fd.Name.Name != method {
			continue
		}
		at := fs.Position(fd.Body.Lbrace).Offset + 1
		p.replace(t, file, src[:at]+"\n"+prologue(fd)+"\n"+src[at:])
		return
	}
	t.Fatalf("missing existing observation point %s in %s", method, file)
}

func ownershipBinary(t *testing.T) string {
	t.Helper()
	p := surfaceProbe{t.TempDir(), map[string]string{}}
	p.instrumentMethod(t, "../../internal/coverage/verdict.go", "Covered", func(fd *ast.FuncDecl) string {
		recv := fd.Recv.List[0].Names[0].Name
		mode := fd.Type.Params.List[0].Names[0].Name
		return fmt.Sprintf("if %s.SpecID == \"parcel\" { return !%s.Strict || %s.ACID == \"AC-03\" }", recv, mode, recv)
	})
	p.instrumentMethod(t, "../../internal/manifest/types.go", "GoverningStrictness", func(*ast.FuncDecl) string { return "if mode := ownershipObservedMode(); mode != \"\" { return mode }" })
	p.replace(t, "../../internal/manifest/ownership_probe.go", `package manifest
import ("runtime";"os";"fmt")
func ownershipObservedMode()string{
 pc,_,_,ok:=runtime.Caller(2)
 if !ok {panic("missing mode caller")}
 fmt.Fprintln(os.Stderr,"mode owner:",runtime.FuncForPC(pc).Name())
 return os.Getenv("PROBE_COVERAGE_MODE")
}
`)
	// Named differential source copy: testdata/coverage-ownership/private_labels.go.in.
	// Replace formatted writes via the AST; local variable names in the
	// classifier, fraction and status expressions play no part in the check.
	fs := token.NewFileSet()
	for name, f := range parseProductionFiles(t, fs, ".") {
		var offsets []struct{ start, end int }
		alias := importBinding(f, "fmt")
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Printf" {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if ok && id.Name == alias && len(call.Args) == 5 {
				offsets = append(offsets, struct{ start, end int }{fs.Position(sel.Pos()).Offset, fs.Position(sel.End()).Offset})
			}
			return true
		})
		if len(offsets) == 0 {
			continue
		}
		src := surfaceRead(t, name)
		for _, pos := range slices.Backward(offsets) {
			src = src[:pos.start] + "ownershipPrintf" + src[pos.end:]
		}
		p.replace(t, name, src)
	}
	p.replace(t, "ownership_private_labels.go", surfaceRead(t, "testdata/coverage-ownership/private_labels.go.in"))
	b, err := json.Marshal(map[string]any{"Replace": p.replacements})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.dir, "overlay.json")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(p.dir, "specter")
	if out, err := exec.Command("go", "build", "-overlay", path, "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("building ownership probe: %v\n%s", err, out)
	}
	return bin
}

func importBinding(f *ast.File, path string) string {
	for _, im := range f.Imports {
		if im.Path.Value == strconv.Quote(path) {
			if im.Name != nil {
				return im.Name.Name
			}
			return filepath.Base(path)
		}
	}
	return ""
}

// The global prohibition includes CLI sources outside the exercised branches.
func checkBuilderOwnership(t *testing.T) {
	t.Helper()
	fs := token.NewFileSet()
	for _, f := range parseProductionFiles(t, fs, ".") {
		alias := importBinding(f, "github.com/Hanalyx/specter/internal/coverage")
		if alias == "" {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "BuildCoverageReport" {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == alias {
				t.Errorf("%s: CLI uses annotation-only report builder", fs.Position(sel.Pos()))
			}
			return true
		})
	}
}

func runSurfaceProbe(t *testing.T, dir, bin string, env []string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func checkModeOwner(t *testing.T, out string, common *string) {
	t.Helper()
	var owners []string
	for _, line := range strings.Split(out, "\n") {
		if fn, ok := strings.CutPrefix(line, "mode owner: "); ok && !slices.Contains(owners, fn) {
			owners = append(owners, fn)
		}
	}
	if len(owners) != 1 {
		t.Errorf("mode source has callers %v, want one shared owner", owners)
		return
	}
	if *common == "" {
		*common = owners[0]
	} else if owners[0] != *common {
		t.Errorf("mode owner %s differs from %s", owners[0], *common)
	}
}

func ownershipLabels(card string) []string {
	var ids []string
	for _, r := range parcelRow.FindAllStringSubmatch(card, -1) {
		if r[1] == "COVERED" {
			ids = append(ids, r[2])
		}
	}
	return ids
}

// @ac AC-98
func TestCoverageSurfaceOwnership(t *testing.T) {
	t.Run("spec-coverage/AC-98", func(t *testing.T) {
		t.Run("production-builder-sites", checkBuilderOwnership)
		bin := ownershipBinary(t)
		dir := surfaceWorkspace(t)
		surfaceResults(t, dir, "passed", "passed", "passed")
		var common string
		for _, mode := range []string{"threshold", "annotation"} {
			env := []string{"PROBE_COVERAGE_MODE=" + mode}
			labels := []string{"AC-01", "AC-02", "AC-03"}
			verdict, pct, detail, count, exit := "PASS", "100%", "COVERED", 3, 0
			if mode == "threshold" {
				labels = []string{"AC-03"}
				verdict, pct, detail, count, exit = "FAIL", "33%", "UNCOVERED", 1, 1
			}
			fraction := fmt.Sprintf("%d/3", count)
			for _, cmd := range []string{"coverage", "sync", "explain", "detail", "doctor", "watch"} {
				t.Run(mode+"/"+cmd, func(t *testing.T) {
					if cmd == "watch" {
						w := launchSurfaceWatch(t, dir, bin, env)
						w.expect(1, watchFraction(verdict, count))
						w.stop()
						checkModeOwner(t, surfaceRead(t, w.path), &common)
						return
					}
					args := []string{cmd}
					wantExit := exit
					if cmd == "explain" || cmd == "detail" {
						args = []string{"explain", "parcel"}
						wantExit = 0
						if cmd == "detail" {
							args[1] = "parcel:AC-01"
						}
					}
					out, code := runSurfaceProbe(t, dir, bin, env, args...)
					checkModeOwner(t, out, &common)
					if code != wantExit {
						t.Errorf("exit %d, want %d", code, wantExit)
					}
					switch cmd {
					case "coverage":
						for _, line := range strings.Split(out, "\n") {
							f := strings.Fields(line)
							if len(f) == 6 && f[0] == "parcel" && f[3] == strconv.Itoa(count) && f[4] == pct && f[5] == verdict {
								return
							}
						}
						t.Errorf("coverage did not consume probed verdict:\n%s", out)
					case "sync":
						msg := "1 spec(s) meet coverage thresholds"
						if exit == 1 {
							msg = "1 spec(s) below coverage threshold"
						}
						oneLine(t, out, "  "+verdict+" coverage: "+msg)
					case "doctor":
						for _, line := range strings.Split(out, "\n") {
							if strings.HasPrefix(line, "  coverage ") && strings.Contains(line, "["+verdict+"]") && strings.Contains(line, "("+fraction+" ACs covered)") {
								return
							}
						}
						t.Errorf("doctor did not consume probed verdict:\n%s", out)
					case "explain":
						if got := ownershipLabels(out); !slices.Equal(got, labels) {
							t.Errorf("rendered COVERED labels %v, shared verdict %v", got, labels)
						}
						oneLine(t, out, "  Tier: 2    Coverage: "+pct+" ("+fraction+" ACs)")
					case "detail":
						oneLine(t, out, "  Status: "+detail)
					}
				})
			}
		}
		t.Run("private-annotation-label-source-copy", func(t *testing.T) {
			env := []string{"PROBE_COVERAGE_MODE=threshold"}
			clean, cleanCode := runSurfaceProbe(t, dir, bin, env, "explain", "parcel")
			mutant, code := runSurfaceProbe(t, dir, bin, append(env, "PRIVATE_EXPLAIN_LABELS=1"), "explain", "parcel")
			if cleanCode != 0 || code != 0 {
				t.Fatalf("explain exits: clean %d, private copy %d:\n%s", cleanCode, code, mutant)
			}
			checkModeOwner(t, mutant, &common)
			for _, id := range []string{"AC-01", "AC-02", "AC-03"} {
				oneLine(t, mutant, "private annotation label: "+id)
			}
			header := "  Tier: 2    Coverage: 33% (1/3 ACs)"
			oneLine(t, clean, header)
			oneLine(t, mutant, header)
			expected := []string{"AC-03"}
			if !slices.Equal(ownershipLabels(clean), expected) || !slices.Equal(ownershipLabels(mutant), []string{"AC-01", "AC-02", "AC-03"}) {
				t.Errorf("explain label ownership: clean %v, private annotation set %v, shared verdict %v", ownershipLabels(clean), ownershipLabels(mutant), expected)
			}
		})
	})
}
