// @spec spec-ingest
package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// @ac AC-48
func TestIngestStdoutWriteFailure(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the real CLI write-failure fixture uses Linux /dev/full")
	}
	full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()

	for _, input := range []struct{ name, flag, file string }{
		{"runner", "--junit", "live.xml"},
		{"merge", "--merge", "old.json"},
	} {
		for _, mode := range []string{"text", "json"} {
			t.Run("spec-ingest/AC-48/"+input.name+"/"+mode, func(t *testing.T) {
				dir := contributionWorkspace(t)
				args := []string{"ingest", input.flag, input.file}
				if mode == "json" {
					args = append(args, "--json")
				}

				_, stderr, code := runCLISplit(t, dir, append(args, "--output", "control.json")...)
				if code != 0 {
					t.Fatalf("control exited %d: %s", code, stderr)
				}
				want, err := os.ReadFile(filepath.Join(dir, "control.json"))
				if err != nil {
					t.Fatal(err)
				}
				rows := jsonObjects(t, evidenceDoc(t, string(want)), "results", 1)
				contributionFields(t, rows[0], `{"spec_id":"parcel","ac_id":"AC-01","status":"passed"}`)

				cmd := exec.Command(os.Args[0], append(args, "--output", "saved.json")...)
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "SPECTER_TEST=1")
				var diagnostics bytes.Buffer
				cmd.Stdout, cmd.Stderr = full, &diagnostics
				err = cmd.Run()
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 {
					t.Errorf("stdout write: want exit 1, got %v", err)
				}
				if !strings.Contains(diagnostics.String(), "write /dev/stdout: "+syscall.ENOSPC.Error()) {
					t.Errorf("missing stdout write error: %s", diagnostics.String())
				}
				got, err := os.ReadFile(filepath.Join(dir, "saved.json"))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("saved file differs from successful control:\n%s", got)
				}
			})
		}
	}
}
