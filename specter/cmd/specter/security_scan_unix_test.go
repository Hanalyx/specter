//go:build unix

// @spec spec-security
package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// FIFO and character-device fixtures require Unix file types and open flags.
// @ac AC-01
func TestSecuritySpecialFiles(t *testing.T) {
	t.Run("spec-security/AC-01", func(t *testing.T) {
		for _, path := range []string{"pipe_test.go", "device_test.go"} {
			t.Run(path, func(t *testing.T) {
				s := newScanFixture(t, "80")
				s.file(t, "control_test.go", "AC-01", 128)
				if path == "pipe_test.go" {
					// Verify the open mode on an ordinary file before creating a
					// writerless FIFO in the same coverage scan directory.
					control := s.run(t, 2*time.Second, "coverage", "--strictness", "annotation", "--json")
					coveredExactly(t, control, "AC-01")
					events := s.events(t, "control_test.go")
					if len(events) == 0 {
						t.Fatal("no open recorded on control file before FIFO scan")
					}
					if events[0].Op != "open" || events[0].N&unix.O_NONBLOCK == 0 {
						t.Fatalf("nonblocking coverage open required before FIFO scan; first control event: %v", events[0])
					}
					if err := unix.Mkfifo(filepath.Join(s.dir, path), 0600); err != nil {
						t.Fatal(err)
					}
				} else if err := os.Symlink(os.DevNull, filepath.Join(s.dir, path)); err != nil {
					t.Fatal(err)
				}
				out := s.run(t, 2*time.Second, "coverage", "--strictness", "annotation", "--json")
				t.Run("control", func(t *testing.T) { coveredExactly(t, out, "AC-01") })
				t.Run("warning", func(t *testing.T) {
					if skipWarnings(out.stderr, path, false) != 1 {
						t.Errorf("missing nonregular-file warning for %s: %s", path, out.stderr)
					}
				})
				t.Run("access", func(t *testing.T) {
					v := s.visits(t, path)
					if len(v) != 1 || len(v[0]) == 0 || v[0][0].Op != "stat" {
						t.Fatalf("missing handle stat on %s: %v", path, v)
					}
					for _, e := range v[0] {
						if e.Op == "read" {
							t.Fatalf("nonregular read attempted: %v", e)
						}
					}
				})
			})
		}
	})
}
