// @spec spec-system
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

const panicProbeEnv = "SPECTER_TEST_PANIC_PROBE"

// Cobra runs its initializers on the command goroutine after main installs
// its recovery defer. Only the child test binary registers a probe.
func init() {
	if os.Getenv("SPECTER_TEST") != "1" {
		return
	}
	switch os.Getenv(panicProbeEnv) {
	case "main":
		cobra.OnInitialize(func() { panic("main-probe") })
	case "worker":
		cobra.OnInitialize(func() {
			go func() { panic("worker-probe") }()
			select {} // Wait for the runtime to terminate the child.
		})
	}
}

func runPanicProbe(t *testing.T, probe, arg string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], arg)
	cmd.Dir = t.TempDir()
	cmd.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
		key, _, _ := strings.Cut(variable, "=")
		return strings.EqualFold(key, "GOTRACEBACK") || strings.EqualFold(key, panicProbeEnv) || strings.EqualFold(key, "SPECTER_TEST")
	})
	cmd.Env = append(cmd.Env, "SPECTER_TEST=1")
	if probe != "" {
		cmd.Env = append(cmd.Env, panicProbeEnv+"="+probe)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("panic probe %q: %v", probe, ctx.Err())
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("running child: %v", err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

// @ac AC-08
func TestSystemPanicExit(t *testing.T) {
	const reportLink = "https://github.com/Hanalyx/specter/issues/new?"
	t.Run("spec-system/AC-08/recovered main panic", func(t *testing.T) {
		code, _, stderr := runPanicProbe(t, "main", "check")
		if code != 70 {
			t.Errorf("recovered main panic exited %d, want 70", code)
		}
		if !slices.Contains(strings.Split(stderr, "\n"), "Unexpected error: main-probe") || !strings.Contains(stderr, reportLink) {
			t.Errorf("missing main panic diagnostic or bug report URL: %s", stderr)
		}
	})
	t.Run("spec-system/AC-08/unrecovered worker panic", func(t *testing.T) {
		code, _, stderr := runPanicProbe(t, "worker", "check")
		if code != 2 || !slices.Contains(strings.Split(stderr, "\n"), "panic: worker-probe") {
			t.Errorf("runtime exit %d, want 2 with worker panic: %s", code, stderr)
		}
		if strings.Contains(stderr, "Unexpected error:") || strings.Contains(stderr, reportLink) {
			t.Errorf("worker panic reached the CLI recovery handler: %s", stderr)
		}
	})
	t.Run("spec-system/AC-08/ordinary version", func(t *testing.T) {
		code, stdout, stderr := runPanicProbe(t, "", "--version")
		if code != 0 || strings.TrimSpace(stdout) != "specter version "+version || stderr != "" {
			t.Errorf("version exited %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
}

// @ac AC-09
func TestSystemZeroToleranceExit(t *testing.T) {
	t.Run("spec-system/AC-09/annotated gate exit across commands and formats", func(t *testing.T) {
		dir := t.TempDir()
		writeManifestRaw(t, dir, "system: {name: demo}\nsettings: {specs_dir: specs}\n")
		writeDefectSpec(t, dir, defectSpec{id: "parcel", tier: 3, threshold: "0", acIDs: []string{"AC-01"}})
		writeAnnotatedTestFile(t, dir, "parcel_test.go", "parcel", []string{"AC-01"})
		for _, tc := range []struct {
			status string
			entry  string
			code   int
			stderr string
		}{
			{"failed", `{"spec_id":"parcel","ac_id":"AC-01","status":"failed","passed":false}`, 2, "error: zero-tolerance strictness — 1 annotated AC(s) did not pass\n"},
			{"passed", `{"spec_id":"parcel","ac_id":"AC-01","status":"passed","passed":true}`, 0, ""},
		} {
			t.Run(tc.status, func(t *testing.T) {
				writeResultsJSON(t, dir, `{"results":[`+tc.entry+`]}`)
				for _, command := range []string{"coverage", "sync"} {
					for _, format := range []string{"text", "json"} {
						t.Run(command+"/"+format, func(t *testing.T) {
							args := []string{command, "--strictness", "zero-tolerance"}
							if format == "json" {
								args = append(args, "--json")
							}
							stdout, stderr, code := runCLISplit(t, dir, args...)
							if code != tc.code || stderr != tc.stderr {
								t.Errorf("exit %d, stderr %q; want exit %d, stderr %q", code, stderr, tc.code, tc.stderr)
							}
							if format == "json" && !json.Valid([]byte(stdout)) {
								t.Errorf("invalid JSON on stdout: %q", stdout)
							}
						})
					}
				}
			})
		}
	})
}
