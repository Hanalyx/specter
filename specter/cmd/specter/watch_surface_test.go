// @spec spec-watch
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

type surfaceWatch struct {
	t       *testing.T
	path    string
	cmd     *exec.Cmd
	stopped bool
}

func startSurfaceWatch(t *testing.T, dir string) *surfaceWatch {
	t.Helper()
	return launchSurfaceWatch(t, dir, os.Args[0], []string{"SPECTER_TEST=1"})
}

func launchSurfaceWatch(t *testing.T, dir, binary string, env []string) *surfaceWatch {
	t.Helper()
	// The observation log lives outside the watched tree.
	f, err := os.CreateTemp(t.TempDir(), "watch")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary, "watch")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = f
	cmd.Stderr = f
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w := &surfaceWatch{t: t, path: f.Name(), cmd: cmd}
	t.Cleanup(func() {
		if !w.stopped {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return w
}

// Only strip watch's clock time. Preserve every byte following the timestamp.
var surfaceCycle = regexp.MustCompile(`(?m)^\[[0-9]{2}:[0-9]{2}:[0-9]{2}\]([^\n]*)\n`)

func (w *surfaceWatch) cycles() [][]string {
	return surfaceCycle.FindAllStringSubmatch(surfaceRead(w.t, w.path), -1)
}

func (w *surfaceWatch) expect(n int, want string) {
	w.t.Helper()
	w.expectBefore(n, want, time.Now().Add(5*time.Second))
}

func (w *surfaceWatch) expectBefore(n int, want string, deadline time.Time) {
	w.t.Helper()
	for time.Now().Before(deadline) {
		rows := w.cycles()
		if len(rows) >= n {
			if len(rows) != n || rows[n-1][1] != want {
				w.t.Errorf("cycle %d got %q (count %d), want %q", n, rows[n-1][1], len(rows), want)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.t.Fatalf("deadline waiting for cycle %d:\n%s", n, surfaceRead(w.t, w.path))
}

func (w *surfaceWatch) quiet(n int) {
	w.t.Helper()
	// Two 150 ms debounce windows plus scheduling margin allow an unintended cycle to print.
	time.Sleep(400 * time.Millisecond)
	if got := len(w.cycles()); got != n {
		w.t.Fatalf("expected %d cycles before touch, got %d", n, got)
	}
}

func (w *surfaceWatch) stop() {
	w.t.Helper()
	if err := w.cmd.Process.Signal(os.Interrupt); err != nil {
		w.t.Fatal(err)
	}
	err := w.cmd.Wait()
	w.stopped = true
	if err != nil {
		w.t.Errorf("watch after SIGINT: %v", err)
	}
}

func watchFraction(verdict string, n int) string {
	pass, fail := 1, 0
	if verdict == "FAIL" {
		pass, fail = 0, 1
	}
	return fmt.Sprintf(" %s  1 spec(s)  %d/3 ACs covered  (%d passing, %d failing)", verdict, n, pass, fail)
}

func touchSurface(t *testing.T, dir, p string) {
	t.Helper()
	writeRawFile(t, dir, p, surfaceRead(t, filepath.Join(dir, p))+"\n")
}

// @ac AC-10
func TestWatchSurfaceRefresh(t *testing.T) {
	t.Run("spec-watch/AC-10", func(t *testing.T) {
		dir := surfaceWorkspace(t)
		surfaceResults(t, dir, "passed", "passed", "passed")
		w := startSurfaceWatch(t, dir)
		w.expect(1, watchFraction("PASS", 3))
		surfaceResults(t, dir, "failed", "passed", "passed")
		w.quiet(1)
		touchSurface(t, dir, parcelSpecPath)
		w.expect(2, watchFraction("FAIL", 2))
		p := "specter.yaml"
		manifest := strings.Replace(surfaceRead(t, filepath.Join(dir, p)), "tier2: 80", "tier2: 60", 1)
		writeRawFile(t, dir, p, manifest)
		w.quiet(2)
		touchSurface(t, dir, "parcel_test.go")
		w.expect(3, watchFraction("PASS", 2))
		writeRawFile(t, dir, p, strings.Replace(manifest, "strictness: threshold", "strictness: annotation", 1))
		surfaceRemove(t, dir, resultsPath)
		w.quiet(3)
		touchSurface(t, dir, parcelSpecPath)
		w.expect(4, watchFraction("PASS", 3))
		w.quiet(4)
		w.stop()
	})
}

// @ac AC-11
func TestWatchSurfaceNoResults(t *testing.T) {
	t.Run("spec-watch/AC-11", func(t *testing.T) {
		missingManifests(t, func(t *testing.T, dir, hint string) {
			w := startSurfaceWatch(t, dir)
			want := " FAIL  coverage  (" + hint + ")"
			w.expect(1, want)
			touchSurface(t, dir, parcelSpecPath)
			w.expect(2, want)
			w.quiet(2)
			w.stop()
		})
	})
}

// @ac AC-12
func TestWatchManifestTestSelection(t *testing.T) {
	covered := watchFraction("PASS", 3)
	uncovered := watchFraction("FAIL", 0)
	for _, tc := range []struct {
		name, annotated, pythonSelection, goSelection string
	}{
		{"inside glob", parcelPythonTest, covered, uncovered},
		{"outside glob", parcelGoTest, uncovered, covered},
	} {
		t.Run("spec-watch/AC-12/"+tc.name, func(t *testing.T) {
			dir := selectionWorkspace(t, tc.annotated)
			manifest := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
			w := startSurfaceWatch(t, dir)
			w.expect(1, tc.pythonSelection)

			// Keep annotations and measured results fixed. Only a spec touch starts a new cycle.
			writeRawFile(t, dir, "specter.yaml", strings.Replace(manifest, "tests/**/*.py", parcelGoTest, 1))
			w.quiet(1)
			touchSurface(t, dir, parcelSpecPath)
			w.expect(2, tc.goSelection)

			writeRawFile(t, dir, "specter.yaml", manifest)
			w.quiet(2)
			touchSurface(t, dir, parcelSpecPath)
			w.expect(3, tc.pythonSelection)
			w.stop()
		})
	}
}

// @ac AC-03
func TestWatchSelectedTestSave(t *testing.T) {
	t.Run("spec-watch/AC-03/glob and reloaded glob", func(t *testing.T) {
		dir := selectionWorkspace(t, parcelPythonTest)
		outside := "other/test_parcel.py"
		full := surfaceRead(t, filepath.Join(dir, parcelPythonTest))
		writeRawFile(t, dir, outside, full)
		w := startSurfaceWatch(t, dir)
		w.expect(1, watchFraction("PASS", 3))

		// Start the 500 ms clock at the write, including the debounce window.
		due := time.Now().Add(500 * time.Millisecond)
		writeRawFile(t, dir, parcelPythonTest, strings.Replace(full, "# @ac AC-03\n", "", 1))
		w.expectBefore(2, watchFraction("FAIL", 2), due)
		touchSurface(t, dir, outside)
		w.quiet(2)

		config := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
		writeRawFile(t, dir, "specter.yaml", strings.Replace(config, "tests/**/*.py", outside, 1))
		w.quiet(2)
		touchSurface(t, dir, parcelSpecPath)
		w.expect(3, watchFraction("PASS", 3))
		touchSurface(t, dir, parcelPythonTest)
		w.quiet(3)
		due = time.Now().Add(500 * time.Millisecond)
		touchSurface(t, dir, outside)
		w.expectBefore(4, watchFraction("PASS", 3), due)
		w.stop()
	})
}

// @ac AC-03
func TestWatchDirectoryEvents(t *testing.T) {
	const extra = "# @spec parcel\n# @ac AC-03\n"
	const empty = "def test_extra(): pass\n"

	t.Run("spec-watch/AC-03/created after startup", func(t *testing.T) {
		dir := selectionWorkspace(t, parcelPythonTest)
		original := surfaceRead(t, filepath.Join(dir, parcelPythonTest))
		w := startSurfaceWatch(t, dir)
		w.expect(1, watchFraction("PASS", 3))

		const newTest = "tests/new/test_extra.py"
		due := time.Now().Add(500 * time.Millisecond)
		writeRawFile(t, dir, newTest, extra+empty)
		writeRawFile(t, dir, parcelPythonTest, strings.Replace(original, "# @ac AC-03\n", "", 1))
		w.expectBefore(2, watchFraction("PASS", 3), due)
		due = time.Now().Add(500 * time.Millisecond)
		writeRawFile(t, dir, newTest, empty)
		w.expectBefore(3, watchFraction("FAIL", 2), due)
		w.stop()
	})

	t.Run("spec-watch/AC-03/moved subtree", func(t *testing.T) {
		dir := selectionWorkspace(t, parcelPythonTest)
		original := surfaceRead(t, filepath.Join(dir, parcelPythonTest))
		writeRawFile(t, dir, parcelPythonTest, strings.Replace(original, "# @ac AC-03\n", "", 1))
		staging := t.TempDir()
		writeRawFile(t, staging, "incoming/deep/test_extra.py", extra+empty)
		w := startSurfaceWatch(t, dir)
		w.expect(1, watchFraction("FAIL", 2))

		due := time.Now().Add(500 * time.Millisecond)
		if err := os.Rename(filepath.Join(staging, "incoming"), filepath.Join(dir, "tests", "incoming")); err != nil {
			t.Fatal(err)
		}
		w.expectBefore(2, watchFraction("PASS", 3), due)
		w.quiet(2)
		due = time.Now().Add(500 * time.Millisecond)
		writeRawFile(t, dir, "tests/incoming/deep/test_extra.py", empty)
		w.expectBefore(3, watchFraction("FAIL", 2), due)
		w.stop()
	})

	t.Run("spec-watch/AC-03/empty and excluded directories", func(t *testing.T) {
		dir := selectionWorkspace(t, parcelPythonTest)
		config := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
		writeRawFile(t, dir, "specter.yaml", strings.Replace(config, "tests/**/*.py", "tests/**/*", 1)+"  exclude: [ignored]\n")
		staging := t.TempDir()
		for _, folder := range []string{"node_modules", ".venv"} {
			writeRawFile(t, staging, "incoming/"+folder+"/candidate.py", empty)
		}
		w := startSurfaceWatch(t, dir)
		w.expect(1, watchFraction("PASS", 3))
		if err := os.Mkdir(filepath.Join(dir, "tests", "empty"), 0o755); err != nil {
			t.Fatal(err)
		}
		w.quiet(1)
		if err := os.Rename(filepath.Join(staging, "incoming"), filepath.Join(dir, "tests", "incoming")); err != nil {
			t.Fatal(err)
		}
		w.quiet(1)
		for _, folder := range []string{"node_modules", ".venv"} {
			touchSurface(t, dir, "tests/incoming/"+folder+"/candidate.py")
		}
		w.quiet(1)
		w.stop()
	})
}

// @ac AC-02
func TestWatchConfiguredSpecRoot(t *testing.T) {
	for _, tc := range []struct{ root, verdict string }{
		{"dist", watchFraction("PASS", 3)},
		{"ignored", " WARN  no spec files found"},
		{"ignored/contracts", watchFraction("PASS", 3)},
	} {
		t.Run("spec-watch/AC-02/"+tc.root, func(t *testing.T) {
			dir := selectionWorkspace(t, parcelPythonTest)
			contents := surfaceRead(t, filepath.Join(dir, parcelSpecPath))
			surfaceRemove(t, dir, parcelSpecPath)
			spec := filepath.Join(tc.root, "parcel.spec.yaml")
			writeRawFile(t, dir, spec, contents)
			config := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
			writeRawFile(t, dir, "specter.yaml", strings.Replace(config, "specs_dir: specs", "specs_dir: "+tc.root, 1)+"  exclude: [ignored]\n")
			w := startSurfaceWatch(t, dir)
			w.expect(1, tc.verdict)
			due := time.Now().Add(500 * time.Millisecond)
			touchSurface(t, dir, spec)
			w.expectBefore(2, tc.verdict, due)
			w.quiet(2)
			w.stop()
		})
	}
}

// @ac AC-03
func TestWatchReadableExcludedMatch(t *testing.T) {
	dir := selectionWorkspace(t, parcelPythonTest)
	full := surfaceRead(t, filepath.Join(dir, parcelPythonTest))
	surfaceRemove(t, dir, parcelPythonTest)
	const selected = "tests/ignored/test_parcel.py"
	writeRawFile(t, dir, selected, full)
	config := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
	writeRawFile(t, dir, "specter.yaml", config+"  exclude: [ignored]\n")
	w := startSurfaceWatch(t, dir)
	w.expect(1, watchFraction("PASS", 3))
	due := time.Now().Add(500 * time.Millisecond)
	writeRawFile(t, dir, selected, strings.Replace(full, "# @ac AC-03\n", "", 1))
	w.expectBefore(2, watchFraction("FAIL", 2), due)
	w.stop()
}

// @ac AC-03
func TestWatchDefaultExclusion(t *testing.T) {
	t.Run("spec-watch/AC-03/default discovery ignores excluded saves", func(t *testing.T) {
		dir := selectionWorkspace(t, parcelGoTest)
		config := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
		writeRawFile(t, dir, "specter.yaml", strings.Replace(config, "  tests_glob: 'tests/**/*.py'", "  exclude: [ignored]", 1))
		const ignored = "tests/ignored/ignored_test.go"
		writeRawFile(t, dir, ignored, "package parcel\n")
		w := startSurfaceWatch(t, dir)
		w.expect(1, watchFraction("PASS", 3))
		touchSurface(t, dir, ignored)
		w.quiet(1)
		w.stop()
	})
}

// @ac AC-03
func TestWatchReusedDirectory(t *testing.T) {
	for _, direct := range []bool{true, false} {
		name := "end to end"
		if direct {
			name = "delayed events"
		}
		t.Run(name, func(t *testing.T) {
			dir := selectionWorkspace(t, parcelPythonTest)
			const group = "tests/group"
			writeRawFile(t, dir, group+"/nested/test_parcel.py", surfaceRead(t, filepath.Join(dir, parcelPythonTest)))
			surfaceRemove(t, dir, parcelPythonTest)
			out := filepath.Join(t.TempDir(), "moved")
			replace := func() {
				t.Helper()
				path := filepath.Join(dir, group)
				if err := os.Rename(path, out); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if direct {
				t.Chdir(dir)
				m, _, err := loadManifest()
				if err != nil {
					t.Fatal(err)
				}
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
				tree.configure(m)
				// Both filesystem operations finish before the first event is delivered.
				replace()
				if !tree.changed(fsnotify.Event{Name: group, Op: fsnotify.Rename}) {
					t.Error("rename lost the only selected test without starting a cycle")
				}
				if tree.changed(fsnotify.Event{Name: group, Op: fsnotify.Create}) {
					t.Error("empty replacement started a second cycle")
				}
				return
			}
			w := startSurfaceWatch(t, dir)
			w.expect(1, watchFraction("PASS", 3))
			due := time.Now().Add(500 * time.Millisecond)
			replace()
			w.expectBefore(2, watchFraction("FAIL", 0), due)
			w.quiet(2)
			w.stop()
		})
	}
}

// @ac AC-03
func TestWatchMixedDefaultAndExplicitSelection(t *testing.T) {
	dir := selectionWorkspace(t, parcelGoTest)
	config := surfaceRead(t, filepath.Join(dir, "specter.yaml"))
	writeRawFile(t, dir, "specter.yaml", strings.Replace(config, "'tests/**/*.py'", "['', 'tests/**/*.py']", 1)+"  exclude: [ignored]\n")
	// Only the default walk reaches this test. Only the explicit glob walks ignored/.
	const selected = ".venv/parcel_test.go"
	writeRawFile(t, dir, selected, surfaceRead(t, filepath.Join(dir, parcelGoTest)))
	surfaceRemove(t, dir, parcelGoTest)
	const ignored = "tests/ignored/unmatched_test.go"
	writeRawFile(t, dir, ignored, "package parcel\n")
	w := startSurfaceWatch(t, dir)
	w.expect(1, watchFraction("PASS", 3))
	touchSurface(t, dir, ignored)
	w.quiet(1)
	due := time.Now().Add(500 * time.Millisecond)
	writeRawFile(t, dir, selected, "// @spec parcel\n// @ac AC-01\n// @ac AC-02\npackage parcel\n")
	w.expectBefore(2, watchFraction("FAIL", 2), due)
	w.stop()
}
