package main_test

// Integration tests for `release-gate run`. Each one builds the command and
// the specter binary, writes a fixture project into a temporary directory and
// runs the gate there as a subprocess. No test runs the gate on the real
// project (spec-release-gate C-09).
//
// Annotation markers in fixture sources are assembled at run time, so the
// text of this file carries none for the real project's coverage to read.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var implMarkSpec, implMarkAC = "// @" + "spec ", "// @" + "ac "

type implBins struct {
	gate, specter string
}

func implBuild(t *testing.T) implBins {
	t.Helper()
	dir := t.TempDir()
	b := implBins{gate: filepath.Join(dir, "release-gate"), specter: filepath.Join(dir, "specter")}
	for _, c := range [][]string{{b.gate, "."}, {b.specter, "../specter"}} {
		cmd := exec.Command("go", "build", "-o", c[0], c[1])
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s: %v\n%s", c[1], err, out)
		}
	}
	return b
}

// implProject describes a fixture project. The zero value is complete:
// three concrete specs at tiers 1 to 3, two passing Go tests and one passing
// jest case, every AC bound to a test.
type implProject struct {
	jestScript string // body of the fake `npm test`; default writes a passing report
}

func implSpecYAML(id string, tier int, acs ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "spec:\n  id: %s\n  version: \"1.0.0\"\n  status: approved\n  tier: %d\n", id, tier)
	b.WriteString("  context: {system: fixture, feature: gate}\n  objective: {summary: \"gate fixture.\"}\n")
	b.WriteString("  constraints:\n    - id: C-01\n      description: \"The value MUST be present\"\n")
	b.WriteString("  acceptance_criteria:\n")
	for _, ac := range acs {
		fmt.Fprintf(&b, "    - id: %s\n      description: \"returns exit code 0 for a valid input\"\n", ac)
		b.WriteString("      inputs: {mode: threshold}\n      expected_output: {exit_code: 0}\n")
		b.WriteString("      references_constraints: [\"C-01\"]\n")
	}
	return b.String()
}

const implPassingJUnit = `<?xml version="1.0"?>
<testsuites><testsuite name="s" tests="1"><testcase classname="c" name="spec-t3/AC-01 passes"/></testsuite></testsuites>`

func implWriteProject(t *testing.T, p implProject) string {
	t.Helper()
	root := t.TempDir()
	goSrc := "package fixture\n\nimport \"testing\"\n\n" +
		implMarkSpec + "spec-t1\n" + implMarkAC + "AC-01\n" +
		"func TestOne(t *testing.T) { t.Run(\"spec-t1/AC-01\", func(t *testing.T) {}) }\n\n" +
		implMarkSpec + "spec-t2\n" + implMarkAC + "AC-01\n" +
		"func TestTwo(t *testing.T) { t.Run(\"spec-t2/AC-01\", func(t *testing.T) {}) }\n"
	jest := p.jestScript
	if jest == "" {
		jest = "cat > junit.xml <<'EOF'\n" + implPassingJUnit + "\nEOF\n"
	}
	files := map[string]string{
		"specter.yaml":       "schema_version: 1\nsystem:\n  name: fixture\nsettings:\n  specs_dir: specs\n",
		"specs/t1.spec.yaml": implSpecYAML("spec-t1", 1, "AC-01"),
		"specs/t2.spec.yaml": implSpecYAML("spec-t2", 2, "AC-01"),
		"specs/t3.spec.yaml": implSpecYAML("spec-t3", 3, "AC-01"),
		"go.mod":             "module example.com/fixture\n\ngo 1.22\n",
		"fixture_test.go":    goSrc,
		"vscode-extension/src/__tests__/t3.test.ts": implMarkSpec + "spec-t3\n" + implMarkAC + "AC-01\n" +
			"test('spec-t3/AC-01 passes', () => {});\n",
		"vscode-extension/fake-test.sh": jest,
	}
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// implFakeBin returns a directory holding a fake `npm` that runs the
// fixture's fake-test.sh for `npm test`, plus any extra tools given.
func implFakeBin(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	// IMPL_NPM_MARK, when set, records that npm started and where.
	tools := map[string]string{"npm": "#!/bin/sh\n[ \"$1\" = test ] || exit 64\n" +
		"[ -n \"$IMPL_NPM_MARK\" ] && pwd >> \"$IMPL_NPM_MARK\"\nexec sh ./fake-test.sh\n"}
	for k, v := range extra {
		tools[k] = v
	}
	for name, body := range tools {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type implResult struct {
	code   int
	stdout string
	stderr string
}

func (r implResult) has(line string) bool {
	for _, l := range strings.Split(r.stdout, "\n") {
		if l == line {
			return true
		}
	}
	return false
}

func (r implResult) hasPrefix(prefix string) bool {
	for _, l := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

func implRun(t *testing.T, gate string, env []string, args ...string) implResult {
	t.Helper()
	cmd := exec.Command(gate, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return implResult{code: code, stdout: out.String(), stderr: errb.String()}
}

func implGate(t *testing.T, b implBins, root, fakeBin, binary string, env ...string) implResult {
	t.Helper()
	if binary == "" {
		binary = b.specter
	}
	env = append(env, "PATH="+fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return implRun(t, b.gate, env, "run", "--project-root", root, "--binary", binary)
}

func implExpect(t *testing.T, r implResult, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if !r.has(l) {
			t.Errorf("missing line %q", l)
		}
	}
	if t.Failed() {
		t.Logf("exit %d\nstdout:\n%s", r.code, r.stdout)
	}
}

func implReject(t *testing.T, r implResult, prefixes ...string) {
	t.Helper()
	for _, p := range prefixes {
		if r.hasPrefix(p) {
			t.Errorf("unexpected line starting %q", p)
		}
	}
	if t.Failed() {
		t.Logf("stdout:\n%s", r.stdout)
	}
}

// C-04 newness: a jest run that leaves a report this run did not write,
// here an old report copied in with its timestamp kept, is a missing report,
// and that stale report is not ingested.
//
// @spec spec-release-gate
// @ac AC-11
func TestImplStaleCopiedReportIsNotNew(t *testing.T) {
	b := implBuild(t)
	t.Run("spec-release-gate/AC-11/report copied with an old timestamp is not ingested", func(t *testing.T) {
		root := implWriteProject(t, implProject{jestScript: "cp -p ../old.xml junit.xml\n"})
		p := filepath.Join(root, "old.xml")
		if err := os.WriteFile(p, []byte(implPassingJUnit), 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		r := implGate(t, b, root, implFakeBin(t, nil), "")
		implExpect(t, r, "missing report: vscode-extension/junit.xml", "release-gate: FAIL")
		if !strings.Contains(r.stdout, "was not written by this run") || !r.hasPrefix("stage: jest: fail: ") {
			t.Fatalf("cause not named:\n%s", r.stdout)
		}
		// Only the Go report was ingested: the stale jest result for
		// spec-t3 is not in this run's results file.
		data, err := os.ReadFile(filepath.Join(root, ".specter-results.json"))
		if err != nil || strings.Contains(string(data), "spec-t3") {
			t.Fatalf("stale report ingested or results missing: %v\n%s", err, data)
		}
	})
}

// implMoveOut moves rel out of the project root into a fresh outside
// directory and leaves a symbolic link in its place. With inside set, the
// target directory is inside the root instead, which is the control.
func implMoveOut(t *testing.T, root, rel string, inside bool) string {
	t.Helper()
	base := t.TempDir()
	if inside {
		base = filepath.Join(root, "relocated")
	}
	target := filepath.Join(base, filepath.Base(rel))
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.Rename(src, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, src); err != nil {
		t.Fatal(err)
	}
	return target
}

func implReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// implChildStages are the stages that start a child command.
var implChildStages = []string{"check --concrete --strict", "go test", "jest", "ingest", "coverage --strict"}

// implExpectBlocked checks the interface's Boundary outcome: a boundary line
// for each named path, every child stage `not run: boundary`, coverage
// unavailable for that reason, no runner command line, and FAIL.
func implExpectBlocked(t *testing.T, r implResult, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if !r.hasPrefix("boundary: " + p + ": ") {
			t.Errorf("no boundary line for %s", p)
		}
	}
	for _, s := range implChildStages {
		implExpect(t, r, "stage: "+s+": fail: not run: boundary")
	}
	implExpect(t, r, "coverage: unavailable: not run: boundary", "release-gate: FAIL")
	implReject(t, r, "run: ", "exec: ", "coverage: complete")
	if r.code != 1 {
		t.Errorf("exit %d", r.code)
	}
}

// implSpy returns a fake bin directory whose go and npm only record that they
// started, and a wrapper specter binary that does the same before running the
// real one. Any marker file afterward means a child command started.
func implSpy(t *testing.T, b implBins) (fakeBin, binary string, started func() []string) {
	t.Helper()
	marks := t.TempDir()
	rec := func(name string) string { return "echo started > " + filepath.Join(marks, name) + "\n" }
	fakeBin = implFakeBin(t, map[string]string{
		"go":  "#!/bin/sh\n" + rec("go") + "exit 0\n",
		"npm": "#!/bin/sh\n" + rec("npm") + "exit 0\n",
	})
	binary = filepath.Join(t.TempDir(), "specter")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"+rec("specter")+"exec "+b.specter+" \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	started = func() []string {
		entries, _ := os.ReadDir(marks)
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	return fakeBin, binary, started
}

// C-09: no cleanup, read, write or child command goes through a link that
// leaves the project root. Each case has a control with the link inside.
//
// @spec spec-release-gate
// @ac AC-20
func TestImplGateStaysInsideRoot(t *testing.T) {
	b := implBuild(t)

	t.Run("spec-release-gate/AC-20/extension directory linked outside", func(t *testing.T) {
		for _, inside := range []bool{false, true} {
			root := implWriteProject(t, implProject{})
			ext := implMoveOut(t, root, "vscode-extension", inside)
			sentinel := filepath.Join(ext, "junit.xml")
			if err := os.WriteFile(sentinel, []byte("sentinel"), 0o644); err != nil {
				t.Fatal(err)
			}
			mark := filepath.Join(t.TempDir(), "npm-started")
			r := implGate(t, b, root, implFakeBin(t, nil), "", "IMPL_NPM_MARK="+mark)
			_, npmErr := os.Stat(mark)
			if inside {
				// Control: an inside link is followed. The stale report is
				// removed, npm runs, and the gate passes.
				implExpect(t, r, "stage: jest: pass", "release-gate: PASS")
				if npmErr != nil {
					t.Error("control: npm did not start")
				}
				if implReadFile(t, sentinel) == "sentinel" {
					t.Error("control: stale report was not replaced")
				}
				continue
			}
			if got := implReadFile(t, sentinel); got != "sentinel" {
				t.Errorf("outside junit.xml was touched: %q", got)
			}
			if npmErr == nil {
				t.Error("npm started in a directory outside the root")
			}
			implExpectBlocked(t, r, "vscode-extension")
			implExpect(t, r, "stage: field check: pass")
		}
	})

	t.Run("spec-release-gate/AC-20/evidence files linked outside are left alone", func(t *testing.T) {
		for _, rel := range []string{".specter-results.json", ".specter-go-results.json"} {
			for _, inside := range []bool{false, true} {
				root := implWriteProject(t, implProject{})
				p := filepath.Join(root, rel)
				if err := os.WriteFile(p, []byte("sentinel"), 0o644); err != nil {
					t.Fatal(err)
				}
				target := implMoveOut(t, root, rel, inside)
				fake, bin, started := implSpy(t, b)
				if inside {
					fake, bin = implFakeBin(t, nil), ""
				}
				r := implGate(t, b, root, fake, bin)
				if got := implReadFile(t, target); got != "sentinel" {
					t.Errorf("%s inside=%v: link target was modified: %q", rel, inside, got)
				}
				if inside {
					// Control: the link itself is removed, never its target,
					// and the gate passes with a fresh file in its place.
					implExpect(t, r, "release-gate: PASS")
					if info, err := os.Lstat(p); err != nil || !info.Mode().IsRegular() {
						t.Errorf("control: %s not rewritten as a regular file: %v", rel, err)
					}
					continue
				}
				implExpectBlocked(t, r, rel)
				if s := started(); len(s) > 0 {
					t.Errorf("%s: child commands started: %v", rel, s)
				}
			}
		}
	})

	// The reviewer's cases: an input a child command would read is a link
	// out of the root. No child may start, so nothing reads it.
	inputs := map[string]func(t *testing.T, root, outside string){
		"manifest": func(t *testing.T, root, outside string) {
			implMoveFile(t, filepath.Join(root, "specter.yaml"), filepath.Join(outside, "specter.yaml"))
		},
		"spec file": func(t *testing.T, root, outside string) {
			implMoveFile(t, filepath.Join(root, "specs/t2.spec.yaml"), filepath.Join(outside, "t2.spec.yaml"))
		},
		"Go test source": func(t *testing.T, root, outside string) {
			src := "package fixture\n\nimport \"testing\"\n\nfunc TestHelper(t *testing.T) {}\n"
			if err := os.MkdirAll(outside, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(outside, "helper_test.go"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(outside, "helper_test.go"), filepath.Join(root, "helper_test.go")); err != nil {
				t.Fatal(err)
			}
		},
		"extension source dir": func(t *testing.T, root, outside string) {
			implMoveFile(t, filepath.Join(root, "vscode-extension/src"), filepath.Join(outside, "src"))
		},
	}
	linkOf := map[string]string{"manifest": "specter.yaml", "spec file": "specs/t2.spec.yaml",
		"Go test source": "helper_test.go", "extension source dir": "vscode-extension/src"}
	for name, place := range inputs {
		t.Run("spec-release-gate/AC-20/"+name+" linked outside", func(t *testing.T) {
			// Control: the same link pointing inside the root passes.
			root := implWriteProject(t, implProject{})
			place(t, root, filepath.Join(root, "relocated"))
			if r := implGate(t, b, root, implFakeBin(t, nil), ""); r.code != 0 {
				t.Fatalf("control failed: exit %d\n%s", r.code, r.stdout)
			}

			root = implWriteProject(t, implProject{})
			outside := t.TempDir()
			place(t, root, outside)
			fake, bin, started := implSpy(t, b)
			r := implGate(t, b, root, fake, bin)
			implExpectBlocked(t, r, linkOf[name])
			if s := started(); len(s) > 0 {
				t.Errorf("child commands started: %v", s)
			}
		})
	}

	t.Run("spec-release-gate/AC-20/dangling link", func(t *testing.T) {
		root := implWriteProject(t, implProject{})
		if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "docs-link")); err != nil {
			t.Fatal(err)
		}
		fake, bin, started := implSpy(t, b)
		r := implGate(t, b, root, fake, bin)
		implExpectBlocked(t, r, "docs-link")
		implExpect(t, r, "stage: field check: pass")
		if s := started(); len(s) > 0 {
			t.Errorf("child commands started: %v", s)
		}
	})

	t.Run("spec-release-gate/AC-20/a link a runner creates blocks the later stages", func(t *testing.T) {
		root := implWriteProject(t, implProject{})
		outside := t.TempDir()
		mark := filepath.Join(t.TempDir(), "npm-started")
		fake := implFakeBin(t, map[string]string{"go": "#!/bin/sh\nln -s " + outside + " escape\nexit 0\n"})
		r := implGate(t, b, root, fake, "", "IMPL_NPM_MARK="+mark)
		implExpect(t, r, "stage: check --concrete --strict: pass", "stage: jest: fail: not run: boundary",
			"stage: ingest: fail: not run: boundary", "stage: coverage --strict: fail: not run: boundary",
			"coverage: unavailable: not run: boundary", "release-gate: FAIL")
		if !r.hasPrefix("boundary: escape: ") {
			t.Errorf("no boundary line for the new link")
		}
		if _, err := os.Stat(mark); err == nil {
			t.Error("npm started after the boundary failure")
		}
	})

	t.Run("spec-release-gate/AC-20/toolchain and binary links are outside the boundary", func(t *testing.T) {
		// node_modules is toolchain and the candidate binary is outside C-09,
		// so links there to outside paths do not block the gate.
		root := implWriteProject(t, implProject{})
		if err := os.Symlink(t.TempDir(), filepath.Join(root, "vscode-extension", "node_modules")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(b.specter, filepath.Join(root, "bin", "specter")); err != nil {
			t.Fatal(err)
		}
		r := implGate(t, b, root, implFakeBin(t, nil), "bin/specter")
		implExpect(t, r, "release-gate: PASS")
		implReject(t, r, "boundary:")
	})

	t.Run("spec-release-gate/AC-20/caller file linked outside", func(t *testing.T) {
		for _, inside := range []bool{false, true} {
			repo := t.TempDir()
			for _, rel := range []string{".github/workflows/ci.yml", ".github/workflows/pre-release-test.yml", "specter/Makefile"} {
				data := implReadFile(t, filepath.Join("../../..", rel))
				dst := filepath.Join(repo, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(dst, []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			implMoveOut(t, repo, ".github/workflows", inside)
			r := implRun(t, b.gate, nil, "check-callers", "--repo-root", repo)
			if inside {
				if r.code != 0 {
					t.Errorf("control: exit %d\n%s", r.code, r.stdout)
				}
				continue
			}
			if r.code != 1 || !strings.Contains(r.stdout, "caller: .github/workflows/ci.yml: ") || !strings.Contains(r.stdout, "outside the root") {
				t.Fatalf("exit %d\n%s", r.code, r.stdout)
			}
		}
	})
}

// implChmodTree sets mode on path and restores 0755 before TempDir cleanup.
// Callers leave the case out when running as root.
func implChmodTree(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

// C-09: a check that cannot see a path is incomplete, and an incomplete check
// is a boundary failure. Each case has a control with normal permissions.
// Permissions do not bind root, so as root the cases are left out before
// any AC subtest is created.
//
// @spec spec-release-gate
// @ac AC-20
func TestImplIncompleteScanIsABoundaryFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Log("AC-20 incomplete-scan cases omitted: permission checks do not apply to root")
		return
	}
	b := implBuild(t)
	cases := []struct {
		name  string
		mode  os.FileMode
		dir   string // relative to root; "." is the root itself
		path  string // the path the boundary line names
		cause string
	}{
		{"directory that cannot be listed", 0o000, "docs", "docs", "cannot be listed"},
		{"entries that cannot be inspected", 0o444, "docs", "docs/notes.txt", "cannot be inspected"},
		{"root that cannot be listed", 0o311, ".", ".", "cannot be listed"},
	}
	for _, c := range cases {
		t.Run("spec-release-gate/AC-20/"+c.name+" blocks the gate", func(t *testing.T) {
			for _, control := range []bool{true, false} {
				root := implWriteProject(t, implProject{})
				docs := filepath.Join(root, "docs")
				if err := os.MkdirAll(docs, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(docs, "notes.txt"), []byte("n"), 0o644); err != nil {
					t.Fatal(err)
				}
				fake, bin, started := implSpy(t, b)
				if control {
					// Control: the same tree with normal permissions starts
					// its child commands and prints no boundary line.
					r := implGate(t, b, root, fake, bin)
					implReject(t, r, "boundary:")
					if len(started()) == 0 {
						t.Fatal("control: no child command started")
					}
					continue
				}
				implChmodTree(t, filepath.Join(root, c.dir), c.mode)
				r := implGate(t, b, root, fake, bin)
				implExpectBlocked(t, r, c.path)
				if !strings.Contains(r.stdout, "boundary: "+c.path+": "+c.cause) {
					t.Errorf("cause not named:\n%s", r.stdout)
				}
				if s := started(); len(s) > 0 {
					t.Errorf("child commands started: %v", s)
				}
			}
		})
	}
}

// C-09: each coverage call is its own child command with its own check. A
// link that appears after the first call blocks the second, so coverage is
// unavailable and the stage fails. The control runs the same wrapper without
// creating the link.
//
// @spec spec-release-gate
// @ac AC-20
func TestImplSecondCoverageCallHasItsOwnCheck(t *testing.T) {
	b := implBuild(t)
	t.Run("spec-release-gate/AC-20/second coverage call has its own boundary check", func(t *testing.T) { implSecondCoverageCall(t, b) })
}

func implSecondCoverageCall(t *testing.T, b implBins) {
	for _, makeLink := range []bool{false, true} {
		root := implWriteProject(t, implProject{})
		marks := t.TempDir()
		jsonMark := filepath.Join(marks, "json")
		link := ""
		if makeLink {
			link = "ln -s " + t.TempDir() + " " + filepath.Join(root, "escape") + "\n"
		}
		wrapper := filepath.Join(t.TempDir(), "specter")
		script := "#!/bin/sh\n" +
			"if [ \"$1\" = coverage ] && [ \"$#\" -eq 2 ]; then\n  " + b.specter + " \"$@\"\n  code=$?\n  " + link + "  exit $code\nfi\n" +
			"if [ \"$1\" = coverage ]; then echo started > " + jsonMark + "; fi\n" +
			"exec " + b.specter + " \"$@\"\n"
		if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		r := implGate(t, b, root, implFakeBin(t, nil), wrapper)
		_, jsonErr := os.Stat(jsonMark)
		if !makeLink {
			implExpect(t, r, "coverage: complete", "release-gate: PASS")
			if jsonErr != nil {
				t.Error("control: the JSON coverage call did not run")
			}
			continue
		}
		implExpect(t, r, "stage: ingest: pass", "coverage: unavailable: not run: boundary", "release-gate: FAIL")
		implReject(t, r, "coverage: complete", "uncovered:", "all ACs covered")
		if !r.hasPrefix("boundary: escape: ") || !strings.Contains(r.stdout, "stage: coverage --strict: fail: coverage report not run: boundary") {
			t.Fatalf("stdout:\n%s", r.stdout)
		}
		if jsonErr == nil {
			t.Error("the JSON coverage call started after the boundary failure")
		}
	}
}

// implAncestorManifest reports whether any parent of dir holds specter.yaml.
func implAncestorManifest(dir string) bool {
	for d := filepath.Dir(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "specter.yaml")); err == nil {
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

// C-09: with no specter.yaml at the root, the product walks up and loads the
// first one it finds. A manifest in a parent directory is outside the root,
// so the gate starts no child command. The parent here declares a
// distinguishable specs_dir, and the product's own run shows it would apply.
// The cases need temporary directories with no specter.yaml above them; when
// one exists they are left out before any AC subtest is created.
//
// @spec spec-release-gate
// @ac AC-20
func TestImplParentManifestIsABoundaryFailure(t *testing.T) {
	if implAncestorManifest(t.TempDir()) {
		t.Log("AC-20 parent-manifest cases omitted: a parent of the temporary directory holds specter.yaml")
		return
	}
	b := implBuild(t)
	nested := func(t *testing.T, ownManifest bool) (parent, root string) {
		t.Helper()
		parent = t.TempDir()
		root = filepath.Join(parent, "project")
		if err := os.Rename(implWriteProject(t, implProject{}), root); err != nil {
			t.Fatal(err)
		}
		if !ownManifest {
			if err := os.Remove(filepath.Join(root, "specter.yaml")); err != nil {
				t.Fatal(err)
			}
		}
		manifest := "schema_version: 1\nsystem:\n  name: parent\nsettings:\n  specs_dir: elsewhere\n"
		if err := os.WriteFile(filepath.Join(parent, "specter.yaml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		return parent, root
	}

	t.Run("spec-release-gate/AC-20/parent manifest blocks the gate", func(t *testing.T) {
		parent, root := nested(t, false)
		// Precondition: the product in the nested root really uses the
		// parent's settings. Its parse reports the parent's specs_dir.
		cmd := exec.Command(b.specter, "parse")
		cmd.Dir = root
		out, _ := cmd.CombinedOutput()
		if !strings.Contains(string(out), `"elsewhere"`) {
			t.Fatalf("precondition: product did not load the parent manifest:\n%s", out)
		}
		// The gate checks existence only, so an unreadable parent manifest is
		// found just the same.
		if os.Geteuid() != 0 {
			implChmodFile(t, filepath.Join(parent, "specter.yaml"), 0o000)
		}
		fake, bin, started := implSpy(t, b)
		r := implGate(t, b, root, fake, bin)
		implExpectBlocked(t, r, "specter.yaml")
		if !strings.Contains(r.stdout, filepath.Join(parent, "specter.yaml")) {
			t.Errorf("the parent manifest is not named:\n%s", r.stdout)
		}
		if s := started(); len(s) > 0 {
			t.Errorf("child commands started: %v", s)
		}
	})

	t.Run("spec-release-gate/AC-20/control the root's own manifest wins", func(t *testing.T) {
		_, root := nested(t, true)
		r := implGate(t, b, root, implFakeBin(t, nil), "")
		implReject(t, r, "boundary:")
		implExpect(t, r, "release-gate: PASS")
	})

	t.Run("spec-release-gate/AC-20/control no manifest anywhere uses the defaults", func(t *testing.T) {
		root := implWriteProject(t, implProject{})
		if err := os.Remove(filepath.Join(root, "specter.yaml")); err != nil {
			t.Fatal(err)
		}
		fake, bin, started := implSpy(t, b)
		r := implGate(t, b, root, fake, bin)
		implReject(t, r, "boundary:")
		implExpect(t, r, "manifest: no specter.yaml at the project root; Specter defaults apply")
		if len(started()) == 0 {
			t.Error("no child command started")
		}
	})
}

func implChmodFile(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
}

// implMoveFile moves src to dst (creating dst's directory) and links src to it.
func implMoveFile(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dst, src); err != nil {
		t.Fatal(err)
	}
}

// C-06: a coverage document that is not a measurement is `unavailable`, prints
// no uncovered or all-covered line, and fails the stage (AC-21's outcome for a
// coverage run that produced no valid report). The control passes the real
// product's document through the same wrapper, and the complete fixture
// passes with the all-covered line (AC-22).
//
// @spec spec-release-gate
// @ac AC-21 AC-22
func TestImplCoverageMustBeAMeasurement(t *testing.T) {
	b := implBuild(t)
	wrapper := func(t *testing.T, doc string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "specter")
		script := "#!/bin/sh\n"
		if doc != "" {
			script += "if [ \"$1\" = coverage ]; then\n  [ \"$3\" = --json ] && printf '%s\\n' '" + doc + "'\n  exit 0\nfi\n"
		}
		script += "exec " + b.specter + " \"$@\"\n"
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, doc := range map[string]string{
		"entries null":       `{"entries":null,"summary":{}}`,
		"entries empty":      `{"entries":[],"summary":{}}`,
		"entry empty object": `{"entries":[{}],"summary":{}}`,
		"empty object":       `{}`,
	} {
		t.Run("spec-release-gate/AC-21/"+name+" coverage document is unavailable", func(t *testing.T) {
			root := implWriteProject(t, implProject{})
			r := implGate(t, b, root, implFakeBin(t, nil), wrapper(t, doc))
			implExpect(t, r, "stage: ingest: pass", "release-gate: FAIL")
			implReject(t, r, "coverage: complete", "uncovered:", "all ACs covered", "mode:", "permissive:")
			if !r.hasPrefix("coverage: unavailable: ") || !r.hasPrefix("stage: coverage --strict: fail: ") || r.code != 1 {
				t.Fatalf("exit %d\n%s", r.code, r.stdout)
			}
		})
	}
	t.Run("spec-release-gate/AC-22/control real document through the wrapper is complete", func(t *testing.T) {
		root := implWriteProject(t, implProject{})
		r := implGate(t, b, root, implFakeBin(t, nil), wrapper(t, ""))
		implExpect(t, r, "coverage: complete", "all ACs covered", "release-gate: PASS")
	})
}
