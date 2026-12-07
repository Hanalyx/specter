// regress_boundary_test.go holds regressions for the project-root boundary of
// `release-gate run` (C-09): a report path, or a directory on the way to one,
// that links to a place outside the root. The gate MUST write evidence only
// under the project root, so it must not remove, truncate or write a file
// through such a link. Under the interface's boundary rule it fails before it
// starts any child command; the shared cases and assertions are in
// regress_reads_test.go.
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

// @ac AC-20
func TestRegress_GateWritesNothingOutsideRootThroughSymlinks(t *testing.T) {
	// The parent of the Jest report links to a directory outside the root.
	// That directory holds a junit.xml with sentinel bytes and the fixture's
	// package.json, whose test script writes a new junit.xml. Removing the old
	// report, or running npm test there, would change the outside tree.
	// The other three cases link a report path itself to an outside file
	// with sentinel bytes. Each case also runs with its link inside the root
	// as a control.
	runLinkCases(t, []linkCase{
		{name: "vscode-extension-dir-linked-outside", rel: "vscode-extension", specsIntact: true,
			prepare: func(t *testing.T, nonce, target string) {
				report := filepath.Join(target, "junit.xml")
				writeFile(t, report, outsideSentinel(nonce, jestReport))
				if err := os.Chtimes(report, oldTime, oldTime); err != nil {
					setupFatal(t, err)
				}
			}},
		{name: "go-report-linked-outside", rel: goReport, specsIntact: true},
		{name: "jest-report-linked-outside", rel: jestReport, specsIntact: true},
		{name: "results-file-linked-outside", rel: resultsFile, specsIntact: true},
	})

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
