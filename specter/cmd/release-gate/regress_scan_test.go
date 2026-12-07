// regress_scan_test.go holds regressions for three more parts of the boundary
// check of `release-gate run` (C-09, interface section "Boundary (C-09)"):
//
//   - An incomplete scan: a directory under the root that cannot be listed,
//     or an entry in it that cannot be inspected, is a boundary failure.
//   - A check before each child command: a link that appears during the run
//     blocks every command not yet started, including the second coverage
//     call.
//   - A parent manifest: a root with no specter.yaml under a directory that
//     holds one would make the product load the outside manifest.
//
// The runs reuse boundaryRun from regress_reads_test.go: stand-in go and npm
// first on PATH and a logging --binary wrapper, each with a log outside the
// fixture.
//
// @spec spec-release-gate
package main_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// --- incomplete scan --------------------------------------------------------

// lockDir sets mode on dir and restores 0o755 before the temp dir is removed.
// It fails through setupFatal when the mode cannot bind: as root, or when the
// directory can still be listed (or, for 0o600, its entries inspected).
func lockDir(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if os.Geteuid() == 0 {
		setupFatal(t, "running as root: a directory mode cannot stop the gate from listing it")
	}
	if err := os.Chmod(dir, mode); err != nil {
		setupFatal(t, err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if mode&0o400 == 0 {
		if _, err := os.ReadDir(dir); err == nil {
			setupFatalf(t, "mode %o did not stop listing %s", mode, dir)
		}
		return
	}
	if _, err := os.Lstat(filepath.Join(dir, "kept.txt")); err == nil {
		setupFatalf(t, "mode %o did not stop inspecting the entries of %s", mode, dir)
	}
}

// @ac AC-20
func TestRegress_IncompleteScanIsABoundaryFailure(t *testing.T) {
	modes := []struct {
		name string
		mode os.FileMode
	}{
		{"mode-300-not-listable", 0o300},
		{"mode-000-not-listable", 0o000},
		{"mode-600-entries-not-inspectable", 0o600},
	}
	for _, rel := range []string{"locked", "vscode-extension/locked"} {
		for _, m := range modes {
			t.Run("spec-release-gate/AC-20/regress/scan/"+strings.ReplaceAll(rel, "/", "-")+"/"+m.name, func(t *testing.T) {
				t.Parallel()
				root := completeProject().build(t)
				dir := filepath.Join(root, filepath.FromSlash(rel))
				writeFile(t, filepath.Join(dir, "kept.txt"), "kept\n")
				lockDir(t, dir, m.mode)

				r, logs := boundaryRun(t, root)
				wantBoundaryFailure(t, r, root, rel, true)
				wantNoChildCommands(t, logs)
			})
		}
		// Control: the same directory, listable, blocks nothing.
		t.Run("spec-release-gate/AC-20/regress/scan-control/"+strings.ReplaceAll(rel, "/", "-")+"-mode-755-passes", func(t *testing.T) {
			t.Parallel()
			root := completeProject().build(t)
			writeFile(t, filepath.Join(root, filepath.FromSlash(rel), "kept.txt"), "kept\n")

			r, logs := boundaryRun(t, root)
			wantPassNoBoundary(t, r)
			wantChildCommandsStarted(t, r, logs)
		})
	}
}

// wantPassNoBoundary asserts a passing run with every stage passed and no
// `boundary:` line.
func wantPassNoBoundary(t *testing.T, r result) {
	t.Helper()
	if got := withPrefix(r, "boundary: "); len(got) != 0 {
		t.Errorf("unexpected `boundary:` lines %v:\n%s", got, r)
	}
	if r.code != 0 || lastLine(r) != "release-gate: PASS" {
		t.Errorf("want exit 0 and `release-gate: PASS`:\n%s", r)
	}
	for _, s := range gateStages {
		wantStage(t, r, s, "pass")
	}
}

// --- a check before each child command --------------------------------------

// wrapperCommands returns the product subcommand of each logged call, from
// lines of the form `cwd=<dir> argv=<args>`.
func wrapperCommands(t *testing.T, logPath string) []string {
	t.Helper()
	var out []string
	for _, l := range readLog(t, logPath) {
		_, argv, ok := strings.Cut(l, " argv=")
		if !ok || !strings.HasPrefix(l, "cwd=") {
			continue
		}
		cmd, _, _ := strings.Cut(argv, " ")
		out = append(out, cmd)
	}
	return out
}

func count(list []string, want string) int {
	n := 0
	for _, s := range list {
		if s == want {
			n++
		}
	}
	return n
}

// lateLink is the path the mid-run link appears at: a file in
// vscode-extension/, which every check covers.
const lateLink = "vscode-extension/src/late.test.ts"

// lateTarget returns the target of the mid-run link and the directory to
// compare after the run: outside the root, or under root/_inside.
func lateTarget(t *testing.T, root string, inside bool) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if inside {
		dir = filepath.Join(root, "_inside")
	}
	target := filepath.Join(dir, "late.txt")
	writeFile(t, target, "// late link target\n")
	return target, dir
}

// lateLinkInJest makes the fixture's jest script write its report and then
// create the link.
func lateLinkInJest(t *testing.T, root, target string) {
	t.Helper()
	path := filepath.Join(root, "vscode-extension", "run-tests.sh")
	script := readFile(t, path)
	if !strings.HasSuffix(script, "exit 0\n") {
		setupFatalf(t, "the fixture jest script does not end in exit 0:\n%s", script)
	}
	script = strings.TrimSuffix(script, "exit 0\n") + "ln -s '" + target + "' 'src/late.test.ts'\nexit 0\n"
	writeFile(t, path, script)
}

// lateLinkWrapper writes a --binary wrapper that logs each call and runs the
// real Specter binary. On its first `coverage` call it creates the link after
// the real call returns, and exits with that call's code.
func lateLinkWrapper(t *testing.T, root, target string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	bin, logPath, state := filepath.Join(dir, "specter"), filepath.Join(dir, "invocations.log"), filepath.Join(dir, "linked")
	script := "#!/bin/sh\n" +
		"printf 'cwd=%s argv=%s\\n' \"$(pwd -P)\" \"$*\" >> '" + logPath + "'\n" +
		"if [ \"$1\" = coverage ] && [ ! -e '" + state + "' ]; then\n" +
		"  : > '" + state + "'\n" +
		"  '" + specterBin + "' \"$@\"\n" +
		"  rc=$?\n" +
		"  ln -s '" + target + "' '" + filepath.Join(root, filepath.FromSlash(lateLink)) + "'\n" +
		"  exit $rc\n" +
		"fi\n" +
		"exec '" + specterBin + "' \"$@\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		setupFatal(t, err)
	}
	return bin, logPath
}

// lateRun runs the gate with the stand-ins and the given --binary.
func lateRun(t *testing.T, root, bin, binLog string) result {
	t.Helper()
	r, _ := boundaryRunBinary(t, root, bin, binLog)
	return r
}

func wantLateLinkNamed(t *testing.T, r result, root string) {
	t.Helper()
	if got := boundaryPaths(r, root); !contains(got, lateLink) {
		t.Errorf("no `boundary: %s: <cause>` line for the link made during the run (got %v):\n%s", lateLink, got, r)
	}
}

// @ac AC-20
func TestRegress_BoundaryCheckRepeatsBeforeEachChildCommand(t *testing.T) {
	// The jest script makes an outside link after writing its report. The
	// earlier commands ran and pass; ingest and both coverage calls must not
	// start.
	t.Run("spec-release-gate/AC-20/regress/recheck/link-after-jest-blocks-ingest-and-coverage", func(t *testing.T) {
		t.Parallel()
		root := completeProject().build(t)
		target, outside := lateTarget(t, root, false)
		lateLinkInJest(t, root, target)
		before := snapshotTree(t, outside)
		bin, logPath := wrapper(t, filepath.Join(t.TempDir(), "specter"))

		r := lateRun(t, root, bin, logPath)
		wantGateFailed(t, r)
		wantLateLinkNamed(t, r, root)
		for _, s := range []string{"field check", "check --concrete --strict", "go test", "jest"} {
			wantStage(t, r, s, "pass")
		}
		for _, s := range []string{"ingest", "coverage --strict"} {
			if !hasLine(r, "stage: "+s+": fail: not run: boundary") {
				t.Errorf("no `stage: %s: fail: not run: boundary` line:\n%s", s, r)
			}
		}
		if !hasLine(r, "coverage: unavailable: not run: boundary") {
			t.Errorf("no `coverage: unavailable: not run: boundary` line:\n%s", r)
		}
		cmds := wrapperCommands(t, logPath)
		if count(cmds, "check") == 0 {
			t.Errorf("the wrapper log has no `check` call; the link appears only after jest (calls %v)", cmds)
		}
		if n, m := count(cmds, "ingest"), count(cmds, "coverage"); n != 0 || m != 0 {
			t.Errorf("ingest ran %d times and coverage %d times after the link appeared (calls %v)", n, m, cmds)
		}
		wantTreeUnchanged(t, outside, before)
	})

	// The wrapper makes an outside link after the first coverage call. The
	// second coverage call must not start, so the report is unavailable.
	t.Run("spec-release-gate/AC-20/regress/recheck/link-after-first-coverage-blocks-second", func(t *testing.T) {
		t.Parallel()
		root := completeProject().build(t)
		target, outside := lateTarget(t, root, false)
		before := snapshotTree(t, outside)
		bin, logPath := lateLinkWrapper(t, root, target)

		r := lateRun(t, root, bin, logPath)
		wantGateFailed(t, r)
		wantLateLinkNamed(t, r, root)
		for _, s := range []string{"field check", "check --concrete --strict", "go test", "jest", "ingest"} {
			wantStage(t, r, s, "pass")
		}
		wantStage(t, r, "coverage --strict", "fail")
		causes := withPrefix(r, "coverage: unavailable: ")
		if len(causes) != 1 || strings.TrimSpace(causes[0]) == "" {
			t.Errorf("want one `coverage: unavailable: <cause>` line, got %v:\n%s", causes, r)
		}
		if hasLine(r, "coverage: complete") || hasLine(r, "all ACs covered") {
			t.Errorf("reported coverage although the second coverage call was blocked:\n%s", r)
		}
		for _, p := range []string{"uncovered: ", "mode: ", "permissive: "} {
			if got := withPrefix(r, p); len(got) != 0 {
				t.Errorf("printed %q lines %v with coverage unavailable:\n%s", p, got, r)
			}
		}
		cmds := wrapperCommands(t, logPath)
		if n := count(cmds, "coverage"); n != 1 {
			t.Errorf("coverage ran %d times, want exactly 1: the link appeared after the first (calls %v)", n, cmds)
		}
		if count(cmds, "ingest") == 0 {
			t.Errorf("the wrapper log has no `ingest` call (calls %v)", cmds)
		}
		wantTreeUnchanged(t, outside, before)
	})

	// Controls: the same scripts with the link inside the root. Every call
	// happens, the gate passes, and the gate makes at least two coverage
	// calls, so "exactly one" above is not the gate's normal count.
	t.Run("spec-release-gate/AC-20/regress/recheck-control/link-after-jest-inside-root-passes", func(t *testing.T) {
		t.Parallel()
		root := completeProject().build(t)
		target, _ := lateTarget(t, root, true)
		lateLinkInJest(t, root, target)
		bin, logPath := wrapper(t, filepath.Join(t.TempDir(), "specter"))

		r := lateRun(t, root, bin, logPath)
		wantPassNoBoundary(t, r)
		cmds := wrapperCommands(t, logPath)
		for _, c := range []string{"check", "ingest", "coverage"} {
			if count(cmds, c) == 0 {
				t.Errorf("the wrapper log has no %q call (calls %v)", c, cmds)
			}
		}
		if !exists(filepath.Join(root, filepath.FromSlash(lateLink))) {
			t.Errorf("the jest script did not create %s", lateLink)
		}
	})
	t.Run("spec-release-gate/AC-20/regress/recheck-control/link-after-first-coverage-inside-root-passes", func(t *testing.T) {
		t.Parallel()
		root := completeProject().build(t)
		target, _ := lateTarget(t, root, true)
		bin, logPath := lateLinkWrapper(t, root, target)

		r := lateRun(t, root, bin, logPath)
		wantPassNoBoundary(t, r)
		cmds := wrapperCommands(t, logPath)
		if n := count(cmds, "coverage"); n < 2 {
			t.Errorf("coverage ran %d times, want at least 2 (calls %v)", n, cmds)
		}
		if !exists(filepath.Join(root, filepath.FromSlash(lateLink))) {
			t.Errorf("the wrapper did not create %s", lateLink)
		}
	})
}

// --- parent manifest --------------------------------------------------------

// parentManifest differs from every project manifest below: another specs
// directory, whose one spec fails the field check, and zero-tolerance.
const parentManifest = "schema_version: 1\nsystem:\n  name: parent\nsettings:\n  specs_dir: parent-specs\n  strictness: zero-tolerance\n"

// nestedProject writes parent/specter.yaml, a failing spec under
// parent/parent-specs, and the complete project at parent/project. With own
// set, the project keeps its own manifest; otherwise it has none.
func nestedProject(t *testing.T, def projectDef, own bool) (parent, root string) {
	t.Helper()
	parent = t.TempDir()
	writeFile(t, filepath.Join(parent, "specter.yaml"), parentManifest)
	bad := specDef{id: "spec-parent", tier: 1, acs: []acDef{{id: "AC-01", inputs: "{mode: threshold}"}}}
	writeFile(t, filepath.Join(parent, "parent-specs", "spec-parent.spec.yaml"), bad.yaml())
	root = def.buildAt(t, filepath.Join(parent, "project"))
	if !own {
		if err := os.Remove(filepath.Join(root, "specter.yaml")); err != nil {
			setupFatal(t, err)
		}
	}
	return parent, root
}

// parentSnapshot snapshots the parent directory, leaving out the project.
func parentSnapshot(t *testing.T, parent string) map[string]treeEntry {
	t.Helper()
	snap := snapshotTree(t, parent)
	return withoutProject(snap)
}

func withoutProject(snap map[string]treeEntry) map[string]treeEntry {
	out := map[string]treeEntry{}
	for rel, e := range snap {
		if rel != "project" && !strings.HasPrefix(rel, "project/") {
			out[rel] = e
		}
	}
	return out
}

func wantParentUnchanged(t *testing.T, parent string, before map[string]treeEntry) {
	t.Helper()
	after, err := walkTree(parent)
	if err != nil {
		t.Errorf("reading the parent directory after the run: %v", err)
	}
	if got := withoutProject(after); !reflect.DeepEqual(got, before) {
		t.Errorf("the gate changed the parent directory of the project root")
	}
}

// noAncestorManifest fails the test through setupFatal when dir or any parent
// of it holds a specter.yaml.
func noAncestorManifest(t *testing.T, dir string) {
	t.Helper()
	for p := evalOr(dir); ; p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, "specter.yaml")); err == nil {
			setupFatalf(t, "%s holds a specter.yaml; the control needs no manifest above the project", p)
		}
		if filepath.Dir(p) == p {
			return
		}
	}
}

// @ac AC-20
func TestRegress_ParentManifestIsABoundaryFailure(t *testing.T) {
	t.Run("spec-release-gate/AC-20/regress/parent-manifest/project-without-manifest", func(t *testing.T) {
		t.Parallel()
		parent, root := nestedProject(t, completeProject(), false)
		before := parentSnapshot(t, parent)

		r, logs := boundaryRun(t, root)
		wantBoundaryFailureNaming(t, r, root, "a path ending in specter.yaml", func(p string) bool {
			return p == "specter.yaml" || strings.HasSuffix(p, "/specter.yaml")
		}, false)
		wantNoChildCommands(t, logs)
		wantParentUnchanged(t, parent, before)
	})

	// Control: the same project alone, with no manifest in any parent, is
	// valid and passes on the product defaults.
	t.Run("spec-release-gate/AC-20/regress/parent-manifest-control/standalone-without-manifest-passes", func(t *testing.T) {
		t.Parallel()
		root := completeProject().build(t)
		if err := os.Remove(filepath.Join(root, "specter.yaml")); err != nil {
			setupFatal(t, err)
		}
		noAncestorManifest(t, root)

		r, logs := boundaryRun(t, root)
		wantPassNoBoundary(t, r)
		wantChildCommandsStarted(t, r, logs)
	})

	// Control: the nested project with its own manifest passes and uses its
	// own settings. The parent's would enumerate parent-specs, fail the field
	// check, and resolve zero-tolerance with permissive false.
	t.Run("spec-release-gate/AC-20/regress/parent-manifest-control/nested-with-own-manifest-uses-it", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.manifest = defaultManifest + "  strictness: threshold\n  annotation:\n    permissive: true\n"
		parent, root := nestedProject(t, def, true)
		before := parentSnapshot(t, parent)

		r, logs := boundaryRun(t, root)
		wantPassNoBoundary(t, r)
		wantChildCommandsStarted(t, r, logs)
		if got, want := withPrefix(r, "spec: "), specFiles(def); !reflect.DeepEqual(got, want) {
			t.Errorf("enumerated %v, want the project's own %v:\n%s", got, want, r)
		}
		if !hasLine(r, "mode: threshold") || !hasLine(r, "permissive: true") {
			t.Errorf("want `mode: threshold` and `permissive: true` from the project's manifest:\n%s", r)
		}
		wantParentUnchanged(t, parent, before)
	})
}
