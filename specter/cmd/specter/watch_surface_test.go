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
	deadline := time.Now().Add(5 * time.Second)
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
