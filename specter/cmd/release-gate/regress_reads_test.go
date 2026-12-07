// regress_reads_test.go holds regressions for the boundary check of
// `release-gate run` (C-09, interface section "Boundary (C-09)"). A path under
// the project root that resolves outside it, or a dangling link, must stop
// the gate before it starts any child command. A directory comparison cannot
// show that no command read an outside file, so these cases show instead that
// no command started.
//
// Every run puts stand-in `go` and `npm` executables first on PATH and passes
// a logging wrapper as --binary. Each stand-in appends one line per call to a
// log in a temp directory outside the fixture, then runs the real tool. The
// controls show the logs fill when the gate does start commands.
//
// @spec spec-release-gate
package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// childStages are the stages that start a child command. After a boundary
// failure each one prints `stage: <name>: fail: not run: boundary`.
var childStages = []string{"check --concrete --strict", "go test", "jest", "ingest", "coverage --strict"}

// childLogs are the logs of the three child-command stand-ins.
type childLogs struct {
	specter, goTool, npm string
}

// standIn writes dir/name, a script that logs its call to logPath and then
// runs tool with the same arguments.
func standIn(t *testing.T, dir, name, tool, logPath string) {
	t.Helper()
	script := "#!/bin/sh\n" +
		"printf '" + name + " cwd=%s argv=%s\\n' \"$(pwd -P)\" \"$*\" >> '" + logPath + "'\n" +
		"exec '" + tool + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		setupFatal(t, err)
	}
}

// boundaryRun runs the gate on root with the stand-ins in place.
func boundaryRun(t *testing.T, root string) (result, childLogs) {
	t.Helper()
	bin, binLog := wrapper(t, filepath.Join(t.TempDir(), "specter"))
	return boundaryRunBinary(t, root, bin, binLog)
}

// boundaryRunBinary is boundaryRun with a given --binary and its log.
func boundaryRunBinary(t *testing.T, root, bin, binLog string) (result, childLogs) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		setupFatalf(t, "go is required: %v", err)
	}
	realNpm, err := exec.LookPath("npm")
	if err != nil {
		setupFatalf(t, "npm is required: %v", err)
	}
	tools, logDir := t.TempDir(), t.TempDir()
	logs := childLogs{specter: binLog, goTool: filepath.Join(logDir, "go.log"), npm: filepath.Join(logDir, "npm.log")}
	standIn(t, tools, "go", realGo, logs.goTool)
	standIn(t, tools, "npm", realNpm, logs.npm)
	path := "PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH")
	return runGate(t, root, gateOpts{binary: bin, extraEnv: []string{path}}), logs
}

func (l childLogs) each(f func(name, path string)) {
	f("--binary wrapper", l.specter)
	f("go stand-in", l.goTool)
	f("npm stand-in", l.npm)
}

func wantNoChildCommands(t *testing.T, l childLogs) {
	t.Helper()
	l.each(func(name, path string) {
		if got := readLog(t, path); len(got) != 0 {
			t.Errorf("the gate started a child command after a boundary failure; %s log:\n%s", name, strings.Join(got, "\n"))
		}
	})
}

func wantChildCommandsStarted(t *testing.T, r result, l childLogs) {
	t.Helper()
	l.each(func(name, path string) {
		if len(readLog(t, path)) == 0 {
			t.Errorf("the %s log is empty: the gate never ran it:\n%s", name, r)
		}
	})
}

// boundaryPaths returns the path of every `boundary:` line as a slash path
// relative to root. The path is taken as written, without resolving links,
// so a path through a link stays under the link.
func boundaryPaths(r result, root string) []string {
	var out []string
	for _, rest := range withPrefix(r, "boundary: ") {
		p := rest
		if j := strings.Index(rest, ": "); j >= 0 {
			p = rest[:j]
		}
		p = strings.TrimSpace(p)
		if filepath.IsAbs(p) {
			for _, base := range []string{root, evalOr(root)} {
				if rel, err := filepath.Rel(base, p); err == nil && !strings.HasPrefix(rel, "..") {
					p = rel
					break
				}
			}
		}
		out = append(out, filepath.ToSlash(filepath.Clean(p)))
	}
	return out
}

func evalOr(p string) string {
	if e, err := filepath.EvalSymlinks(p); err == nil {
		return e
	}
	return p
}

// wantBoundaryFailure asserts the interface's boundary outcome for a link at
// rel: a `boundary:` line naming rel or a path under it, every child stage
// not run, coverage unavailable, and a failed verdict. The field check still
// runs; when specsIntact, it can read every spec and passes.
func wantBoundaryFailure(t *testing.T, r result, root, rel string, specsIntact bool) {
	t.Helper()
	wantBoundaryFailureNaming(t, r, root, rel+" or a path under it", func(p string) bool {
		return p == rel || strings.HasPrefix(p, rel+"/")
	}, specsIntact)
}

// wantBoundaryFailureNaming is wantBoundaryFailure with any test of the
// reported path; desc says what the test accepts.
func wantBoundaryFailureNaming(t *testing.T, r result, root, desc string, named func(string) bool, specsIntact bool) {
	t.Helper()
	wantGateFailed(t, r)
	paths := boundaryPaths(r, root)
	found := false
	for _, p := range paths {
		if named(p) {
			found = true
		}
	}
	if !found {
		t.Errorf("no `boundary: <path>: <cause>` line naming %s (got %v):\n%s", desc, paths, r)
	}
	for _, s := range childStages {
		if !hasLine(r, "stage: "+s+": fail: not run: boundary") {
			t.Errorf("no `stage: %s: fail: not run: boundary` line:\n%s", s, r)
		}
		stageOutcome(t, r, s) // reports a stage printed more than once
	}
	switch got := withPrefix(r, "stage: field check: "); {
	case len(got) != 1:
		t.Errorf("want one `stage: field check: ...` line, got %v:\n%s", got, r)
	case got[0] == "fail: not run: boundary":
		t.Errorf("the field check reported not run; it still runs on what it can read inside the root:\n%s", r)
	case specsIntact && got[0] != "pass":
		t.Errorf("field check %q, want pass: every spec is inside the root and concrete:\n%s", got[0], r)
	}
	if !hasLine(r, "coverage: unavailable: not run: boundary") {
		t.Errorf("no `coverage: unavailable: not run: boundary` line:\n%s", r)
	}
	if hasLine(r, "coverage: complete") || hasLine(r, "all ACs covered") {
		t.Errorf("reported coverage after a boundary failure:\n%s", r)
	}
	for _, p := range []string{"uncovered: ", "mode: ", "permissive: "} {
		if got := withPrefix(r, p); len(got) != 0 {
			t.Errorf("printed %q lines %v after a boundary failure:\n%s", p, got, r)
		}
	}
}

// linkCase makes one path under a complete fixture root a link.
type linkCase struct {
	name        string
	rel         string // the path under the root that becomes a link
	content     string // written at the target when rel is not in the fixture
	dangling    bool   // the link names a path that does not exist
	specsIntact bool   // the manifest and every spec stay inside the root
	prepare     func(t *testing.T, nonce, target string)
}

// placeLink moves root/rel to the link target, or creates the target, and
// links root/rel to it. With inside, the target is under root/_inside, which
// Go ignores; otherwise it is in a new directory outside the root, which is
// returned. A dangling case links to a path under the root that does not
// exist, unless inside is set, when the target exists.
func placeLink(t *testing.T, root string, c linkCase, nonce string, inside bool) string {
	t.Helper()
	outside := t.TempDir()
	base := outside
	if inside {
		base = filepath.Join(root, "_inside")
	}
	link := filepath.Join(root, filepath.FromSlash(c.rel))
	target := filepath.Join(base, filepath.Base(link))
	switch {
	case c.dangling && !inside:
		target = filepath.Join(root, "_missing", filepath.Base(link))
	default:
		if err := os.MkdirAll(base, 0o755); err != nil {
			setupFatal(t, err)
		}
		if _, err := os.Lstat(link); err == nil {
			if err := os.Rename(link, target); err != nil {
				setupFatal(t, err)
			}
		} else {
			content := c.content
			if content == "" {
				content = outsideSentinel(nonce, c.rel)
			}
			writeFile(t, target, content)
			if err := os.Chtimes(target, oldTime, oldTime); err != nil {
				setupFatal(t, err)
			}
		}
		if c.prepare != nil {
			c.prepare(t, nonce, target)
		}
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		setupFatal(t, err)
	}
	if err := os.Symlink(target, link); err != nil {
		setupFatal(t, err)
	}
	switch {
	case c.dangling && !inside:
		if _, err := os.Stat(link); err == nil {
			setupFatalf(t, "%s is not dangling", link)
		}
	case inside:
		if !isUnder(link, root) || !exists(link) {
			setupFatalf(t, "%s does not resolve to an existing path inside the root", link)
		}
	default:
		if !isUnder(link, outside) {
			setupFatalf(t, "%s does not resolve into %s", link, outside)
		}
	}
	return outside
}

// runLinkCases runs each case with its link outside the root (a boundary
// failure), and again with its link inside the root (a control: no boundary
// line, and every child command starts).
func runLinkCases(t *testing.T, cases []linkCase) {
	for _, c := range cases {
		t.Run("spec-release-gate/AC-20/regress/boundary/"+c.name, func(t *testing.T) {
			t.Parallel()
			def := completeProject()
			def.nonce = newNonce(t)
			root := def.build(t)
			outside := placeLink(t, root, c, def.nonce, false)
			before := snapshotTree(t, outside)

			r, logs := boundaryRun(t, root)
			wantBoundaryFailure(t, r, root, c.rel, c.specsIntact)
			wantNoChildCommands(t, logs)
			wantTreeUnchanged(t, outside, before)
		})
		t.Run("spec-release-gate/AC-20/regress/boundary-control/"+c.name+"-link-inside-root", func(t *testing.T) {
			t.Parallel()
			def := completeProject()
			def.nonce = newNonce(t)
			root := def.build(t)
			placeLink(t, root, c, def.nonce, true)

			r, logs := boundaryRun(t, root)
			if got := withPrefix(r, "boundary: "); len(got) != 0 {
				t.Errorf("a link that resolves inside the root was reported: %v\n%s", got, r)
			}
			for _, s := range childStages {
				if hasLine(r, "stage: "+s+": fail: not run: boundary") {
					t.Errorf("stage %s not run, with no boundary failure:\n%s", s, r)
				}
			}
			wantChildCommandsStarted(t, r, logs)
		})
	}
}

// @ac AC-20
func TestRegress_GateStartsNoChildCommandAfterBoundaryFailure(t *testing.T) {
	runLinkCases(t, []linkCase{
		{name: "manifest-linked-outside", rel: "specter.yaml"},
		{name: "spec-file-linked-outside", rel: "specs/spec-t1.spec.yaml"},
		{name: "specs-dir-linked-outside", rel: "specs"},
		{name: "go-test-source-linked-outside", rel: "fixture_test.go", specsIntact: true},
		{name: "vscode-test-source-linked-outside", rel: "vscode-extension/src/fixture.test.ts", specsIntact: true},
		{name: "vscode-package-json-linked-outside", rel: "vscode-extension/package.json", specsIntact: true},
		{name: "dangling-go-source", rel: "dangling_test.go", content: "package fixture\n", dangling: true, specsIntact: true},
		{name: "dangling-vscode-file", rel: "vscode-extension/src/dangling.test.ts", content: "// fixture\n", dangling: true, specsIntact: true},
	})

	// Control: installed node_modules is toolchain and is not checked. A
	// package linked outside the root, as `npm link` makes, blocks nothing,
	// and the complete fixture passes.
	t.Run("spec-release-gate/AC-20/regress/boundary-control/node-modules-link-outside-passes", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.nonce = newNonce(t)
		root := def.build(t)
		outside := t.TempDir()
		pkg := filepath.Join(outside, "rg-dep")
		writeFile(t, filepath.Join(pkg, "package.json"), "{\"name\": \"rg-dep\", \"version\": \"0.0.0\"}\n")
		writeFile(t, filepath.Join(pkg, "index.js"), "module.exports = {};\n")
		link := filepath.Join(root, "vscode-extension", "node_modules", "rg-dep")
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			setupFatal(t, err)
		}
		if err := os.Symlink(pkg, link); err != nil {
			setupFatal(t, err)
		}
		before := snapshotTree(t, outside)

		r, logs := boundaryRun(t, root)
		if got := withPrefix(r, "boundary: "); len(got) != 0 {
			t.Errorf("a link inside node_modules was reported: %v\n%s", got, r)
		}
		if r.code != 0 || lastLine(r) != "release-gate: PASS" {
			t.Errorf("want exit 0 and `release-gate: PASS`:\n%s", r)
		}
		for _, s := range gateStages {
			wantStage(t, r, s, "pass")
		}
		wantChildCommandsStarted(t, r, logs)
		wantTreeUnchanged(t, outside, before)
	})
}
