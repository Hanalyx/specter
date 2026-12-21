// @spec spec-watch
package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/fsnotify/fsnotify"
)

type watchEntry string

const (
	missingEntry watchEntry = "absent"
	plainEntry   watchEntry = "plain-file"
	testEntry    watchEntry = "selected-file"
	emptyTree    watchEntry = "empty-directory"
	testTree     watchEntry = "populated-directory"
)

// Return the selected paths supplied by this fixture, independently of the watcher.
func (entry watchEntry) install(t *testing.T, generation string) map[string]bool {
	t.Helper()
	selected := map[string]bool{}
	switch entry {
	case plainEntry, testEntry:
		writeRawFile(t, ".", "entry", generation)
		if entry == testEntry {
			selected["entry"] = true
		}
	case emptyTree:
		if err := os.Mkdir("entry", 0o755); err != nil {
			t.Fatal(err)
		}
	case testTree:
		child := filepath.Join("entry", generation+"_test.py")
		writeRawFile(t, ".", child, generation)
		selected[child] = true
	}
	return selected
}

// @ac AC-03
func TestWatchPathTransitions(t *testing.T) {
	states := []watchEntry{missingEntry, plainEntry, testEntry, emptyTree, testTree}
	for _, before := range states {
		for _, after := range states {
			for _, schedule := range []string{"normal", "late-rename", "late-create"} {
				t.Run(string(before)+"/"+string(after)+"/"+schedule, func(t *testing.T) {
					testWatchTransition(t, before, after, schedule)
				})
			}
		}
	}
}

func testWatchTransition(t *testing.T, before, after watchEntry, schedule string) {
	t.Helper()
	t.Chdir(t.TempDir())
	old := before.install(t, "old")
	w, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	tree := watchTree{watcher: w}
	m := &manifest.Manifest{}
	m.Settings.TestsGlob = []string{"entry/*_test.py"}
	if before == testEntry || (after == testEntry && before != plainEntry) {
		m.Settings.TestsGlob = append(m.Settings.TestsGlob, "entry")
	}
	tree.configure(m)
	if !maps.Equal(tree.files, old) {
		t.Fatalf("initial files %v, want %v", tree.files, old)
	}

	// File selection depends on its name. For the two file-to-file rows that
	// change selection at the same name, keep the observed old file cache and
	// install the new glob for classification. All other rows use one manifest.
	if (before == plainEntry && after == testEntry) || (before == testEntry && after == plainEntry) {
		cached := tree.files
		m.Settings.TestsGlob = []string{"entry/*_test.py"}
		if after == testEntry {
			m.Settings.TestsGlob = append(m.Settings.TestsGlob, "entry")
		}
		tree.configure(m)
		tree.files = cached
	}
	observe := func(op fsnotify.Op, want bool) {
		t.Helper()
		if got := tree.changed(fsnotify.Event{Name: "entry", Op: op}); got != want {
			t.Errorf("%s requested cycle %t, want %t", op, got, want)
		}
	}
	if before != missingEntry {
		if err := os.Rename("entry", filepath.Join(t.TempDir(), "moved")); err != nil {
			t.Fatal(err)
		}
	}
	if schedule == "normal" {
		observe(fsnotify.Rename, len(old) > 0)
	}
	current := after.install(t, "new")
	switch schedule {
	case "late-rename":
		observe(fsnotify.Rename, len(old) > 0 || len(current) > 0)
		observe(fsnotify.Create, len(current) > 0)
	case "late-create":
		// A create can be the first notification about the replacement.
		observe(fsnotify.Create, len(old) > 0 || len(current) > 0)
	default:
		observe(fsnotify.Create, len(current) > 0)
	}
	if !maps.Equal(tree.files, current) {
		t.Errorf("current files %v, want %v", tree.files, current)
	}
	_, registered := tree.dirs["entry"]
	if want := after == testTree || after == emptyTree; registered != want {
		t.Errorf("directory registered %t, want %t", registered, want)
	}
	if after == plainEntry || after == testEntry {
		writeRawFile(t, ".", "entry", "saved")
		observe(fsnotify.Write, after == testEntry)
	}
}

// @ac AC-03
func TestWatchFolderReplacedByFile(t *testing.T) {
	t.Run("spec-watch/AC-03/selected directory replaced by a file", func(t *testing.T) {
		dir := selectionWorkspace(t, parcelPythonTest)
		const group = "tests/group"
		writeRawFile(t, dir, group+"/test_parcel.py", surfaceRead(t, filepath.Join(dir, parcelPythonTest)))
		surfaceRemove(t, dir, parcelPythonTest)
		out := filepath.Join(t.TempDir(), "moved")
		w := startSurfaceWatch(t, dir)
		w.expect(1, watchFraction("PASS", 3))
		due := time.Now().Add(500 * time.Millisecond)
		if err := os.Rename(filepath.Join(dir, group), out); err != nil {
			t.Fatal(err)
		}
		writeRawFile(t, dir, group, "placeholder")
		w.expectBefore(2, watchFraction("FAIL", 0), due)
		w.quiet(2)
		w.stop()
	})
}

// @ac AC-03
func TestWatchExcludedWorkspaceRoot(t *testing.T) {
	for _, mode := range []string{"default", "explicit"} {
		t.Run(mode, func(t *testing.T) {
			dir := selectionWorkspace(t, parcelPythonTest)
			const rootTest = "root_test.py"
			body := surfaceRead(t, filepath.Join(dir, parcelPythonTest))
			surfaceRemove(t, dir, parcelPythonTest)
			writeRawFile(t, dir, rootTest, body)
			config := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
			settings := "  exclude: ['.']"
			if mode == "explicit" {
				settings += "\n  tests_glob: root_test.py"
			}
			writeRawFile(t, dir, "specter.yaml", strings.Replace(config, "  tests_glob: 'tests/**/*.py'", settings, 1))
			w := startSurfaceWatch(t, dir)
			if mode == "explicit" {
				w.expect(1, watchFraction("PASS", 3))
			} else {
				w.expect(1, watchFraction("FAIL", 0))
			}
			due := time.Now().Add(500 * time.Millisecond)
			writeRawFile(t, dir, rootTest, strings.Replace(body, "# @ac AC-03\n", "", 1))
			if mode == "explicit" {
				w.expectBefore(2, watchFraction("FAIL", 2), due)
			} else {
				w.quiet(1)
				// A spec event in the root still triggers a cycle. Discovery stays rooted in specs/.
				due = time.Now().Add(500 * time.Millisecond)
				writeRawFile(t, dir, "signal.spec.yaml", surfaceRead(t, filepath.Join(dir, parcelSpecPath)))
				w.expectBefore(2, watchFraction("FAIL", 0), due)
			}
			w.stop()
		})
	}
}
