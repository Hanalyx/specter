// regress_boundary_test.go holds regressions for the project-root boundary of
// `release-gate run` (C-09): a path under the root that is a symlink to a place
// outside it. The gate MUST read and write evidence only under the project
// root, so it must not remove, truncate or write a file through such a link.
//
// Each case keeps its outside files in a separate temp directory and compares
// that whole tree, entry by entry, before and after the run.
//
// @spec spec-release-gate
package main_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// gateStages is every stage name the interface fixes, in order.
var gateStages = []string{"field check", "check --concrete --strict", "go test", "jest", "ingest", "coverage --strict"}

// failedStages returns the names of the stages the run reports as failed.
func failedStages(t *testing.T, r result) []string {
	t.Helper()
	var out []string
	for _, s := range gateStages {
		if stageOutcome(t, r, s) == "fail" {
			out = append(out, s)
		}
	}
	return out
}

// treeEntry is one entry of a directory tree: its kind and its bytes (file
// content or symlink target).
type treeEntry struct {
	kind string
	data []byte
}

func walkTree(dir string) (map[string]treeEntry, error) {
	out := map[string]treeEntry{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			out[rel] = treeEntry{"symlink", []byte(target)}
		case d.IsDir():
			out[rel] = treeEntry{"dir", nil}
		default:
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out[rel] = treeEntry{"file", b}
		}
		return nil
	})
	return out, err
}

func snapshotTree(t *testing.T, dir string) map[string]treeEntry {
	t.Helper()
	snap, err := walkTree(dir)
	if err != nil {
		setupFatalf(t, "snapshot %s: %v", dir, err)
	}
	return snap
}

// wantTreeUnchanged reports every entry of dir that was created, removed or
// changed since the snapshot.
func wantTreeUnchanged(t *testing.T, dir string, before map[string]treeEntry) {
	t.Helper()
	after, err := walkTree(dir)
	if err != nil {
		t.Errorf("reading the outside directory after the run: %v", err)
	}
	var problems []string
	for rel, b := range before {
		a, ok := after[rel]
		switch {
		case !ok:
			problems = append(problems, "removed "+rel)
		case a.kind != b.kind:
			problems = append(problems, fmt.Sprintf("%s changed from %s to %s", rel, b.kind, a.kind))
		case !bytes.Equal(a.data, b.data):
			problems = append(problems, fmt.Sprintf("%s changed: %d bytes, want %d", rel, len(a.data), len(b.data)))
		}
	}
	for rel := range after {
		if _, ok := before[rel]; !ok {
			problems = append(problems, "created "+rel)
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Errorf("the gate changed a path outside the project root: %s", p)
	}
}

// outsideSentinel returns bytes that identify one outside file.
func outsideSentinel(nonce, rel string) string {
	return "outside-sentinel " + nonce + " " + rel + "\n"
}

// linkOutside moves root/rel to a new directory outside the root, or creates
// it there with sentinel bytes when it does not exist, and makes root/rel a
// symlink to it. It returns the outside directory.
func linkOutside(t *testing.T, root, rel, nonce string) string {
	t.Helper()
	outside := t.TempDir()
	inside := filepath.Join(root, filepath.FromSlash(rel))
	target := filepath.Join(outside, filepath.Base(inside))
	if _, err := os.Lstat(inside); err == nil {
		if err := os.Rename(inside, target); err != nil {
			setupFatal(t, err)
		}
	} else {
		writeFile(t, target, outsideSentinel(nonce, rel))
		if err := os.Chtimes(target, oldTime, oldTime); err != nil {
			setupFatal(t, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		setupFatal(t, err)
	}
	if err := os.Symlink(target, inside); err != nil {
		setupFatal(t, err)
	}
	if !isUnder(inside, outside) {
		setupFatalf(t, "%s does not resolve into %s", inside, outside)
	}
	return outside
}

// @ac AC-20
func TestRegress_GateWritesNothingOutsideRootThroughSymlinks(t *testing.T) {
	// Negative: the parent of the Jest report is a symlink to a directory
	// outside the root. That directory holds a junit.xml with sentinel bytes
	// and a package.json whose test script writes a new junit.xml. Removing
	// the old report, or running npm test there, changes the outside tree.
	t.Run("spec-release-gate/AC-20/regress/symlinked-vscode-extension-dir", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.nonce = newNonce(t)
		root := def.build(t)
		outside := linkOutside(t, root, "vscode-extension", def.nonce)
		report := filepath.Join(outside, "vscode-extension", "junit.xml")
		writeFile(t, report, outsideSentinel(def.nonce, jestReport))
		if err := os.Chtimes(report, oldTime, oldTime); err != nil {
			setupFatal(t, err)
		}
		if !exists(filepath.Join(root, jestReport)) {
			setupFatalf(t, "%s does not reach the outside report through the link", jestReport)
		}
		before := snapshotTree(t, outside)

		r := runGate(t, root, gateOpts{})
		wantGateFailed(t, r)
		if len(failedStages(t, r)) == 0 {
			t.Errorf("no `stage: <name>: fail` line, although the extension directory is outside the root:\n%s", r)
		}
		wantTreeUnchanged(t, outside, before)
		if got := readFile(t, report); got != outsideSentinel(def.nonce, jestReport) {
			t.Errorf("outside junit.xml is %q, want the sentinel bytes", got)
		}
	})

	// Negative: the specs directory is a symlink to a directory outside the
	// root. C-09 allows reading specs only under the root.
	t.Run("spec-release-gate/AC-20/regress/symlinked-specs-dir", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.nonce = newNonce(t)
		root := def.build(t)
		outside := linkOutside(t, root, "specs", def.nonce)
		before := snapshotTree(t, outside)

		r := runGate(t, root, gateOpts{})
		wantGateFailed(t, r)
		if len(failedStages(t, r)) == 0 {
			t.Errorf("no `stage: <name>: fail` line, although the specs directory is outside the root:\n%s", r)
		}
		wantTreeUnchanged(t, outside, before)
	})

	// A report path that is itself a symlink to an outside file. The gate may
	// refuse it and fail, or remove the link and write a new file under the
	// root and pass. Either way the outside file keeps its sentinel bytes.
	for _, rel := range []string{goReport, jestReport, resultsFile} {
		t.Run("spec-release-gate/AC-20/regress/symlinked-leaf/"+filepath.Base(rel), func(t *testing.T) {
			t.Parallel()
			def := completeProject()
			def.nonce = newNonce(t)
			root := def.build(t)
			outside := linkOutside(t, root, rel, def.nonce)
			target := filepath.Join(outside, filepath.Base(rel))
			before := snapshotTree(t, outside)

			r := runGate(t, root, gateOpts{})
			switch {
			case r.code == 0 && lastLine(r) == "release-gate: PASS":
				info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
				if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
					t.Errorf("the gate passed, but %s is not a new non-empty regular file under the root (%v, %v)", rel, info, err)
				}
			case r.code == 1 && lastLine(r) == "release-gate: FAIL":
				if len(failedStages(t, r)) == 0 {
					t.Errorf("the gate failed with no `stage: <name>: fail` line:\n%s", r)
				}
			default:
				t.Errorf("want exit 0 with `release-gate: PASS` or exit 1 with `release-gate: FAIL`:\n%s", r)
			}
			wantTreeUnchanged(t, outside, before)
			if got := readFile(t, target); got != outsideSentinel(def.nonce, rel) {
				t.Errorf("outside %s is %q, want the sentinel bytes", filepath.Base(rel), got)
			}
		})
	}

	// Control: the same fixture with no symlinks, and the same outside files
	// in a directory the root does not link to, passes as AC-22 expects and
	// leaves the outside directory alone.
	t.Run("spec-release-gate/AC-20/regress/control-no-symlinks-passes", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.nonce = newNonce(t)
		root := def.build(t)
		outside := t.TempDir()
		for _, rel := range []string{goReport, jestReport, resultsFile} {
			writeFile(t, filepath.Join(outside, filepath.FromSlash(rel)), outsideSentinel(def.nonce, rel))
		}
		before := snapshotTree(t, outside)

		r := runGate(t, root, gateOpts{})
		if r.code != 0 || lastLine(r) != "release-gate: PASS" {
			t.Errorf("want exit 0 and `release-gate: PASS`:\n%s", r)
		}
		for _, s := range gateStages {
			wantStage(t, r, s, "pass")
		}
		wantTreeUnchanged(t, outside, before)
	})

	// Control: a project root given as a path through a symlink is still the
	// project root. Everything the gate touches resolves under it, so a gate
	// that rejects any symlink in a path, rather than one that leaves the
	// root, fails here. On macOS the temp directory itself is such a path.
	t.Run("spec-release-gate/AC-20/regress/control-root-through-symlink-passes", func(t *testing.T) {
		t.Parallel()
		target := completeProject().build(t)
		link := filepath.Join(t.TempDir(), "project-link")
		if err := os.Symlink(target, link); err != nil {
			setupFatal(t, err)
		}
		r := runGate(t, link, gateOpts{})
		if r.code != 0 || lastLine(r) != "release-gate: PASS" {
			t.Errorf("want exit 0 and `release-gate: PASS` for a root reached through a symlink:\n%s", r)
		}
		for _, s := range gateStages {
			wantStage(t, r, s, "pass")
		}
	})
}
