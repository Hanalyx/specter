// CLI integration tests for `specter init --install-hook`.
//
// @spec spec-manifest
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// setupHookDir creates a temp dir with a .git/hooks/ subdirectory so the hook
// installer has a target to write to. Mirrors the structure of a real git repo
// without spinning one up — sufficient for AC-27 file-level checks.
func setupHookDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git", "hooks"), 0755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// @ac AC-27
func TestInitInstallHook_WritesExecutableFile(t *testing.T) {
	t.Run("spec-manifest/AC-27/init --install-hook writes executable .git/hooks/pre-push", func(t *testing.T) {
		dir := setupHookDir(t)

		_, code := runCLI(t, dir, "init", "--install-hook")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d", code)
		}

		hookPath := filepath.Join(dir, ".git", "hooks", "pre-push")
		info, err := os.Stat(hookPath)
		if err != nil {
			t.Fatalf("expected hook at %s, stat err: %v", hookPath, err)
		}
		if info.Mode()&0111 == 0 {
			t.Errorf("expected hook to be executable (mode 0755), got mode %v", info.Mode())
		}
	})
}

// @ac AC-27
func TestInitInstallHook_HookParsesAsValidShell(t *testing.T) {
	t.Run("spec-manifest/AC-27/installed hook parses cleanly under sh -n", func(t *testing.T) {
		dir := setupHookDir(t)

		_, code := runCLI(t, dir, "init", "--install-hook")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d", code)
		}

		hookPath := filepath.Join(dir, ".git", "hooks", "pre-push")
		// Run `sh -n <hook>` to verify shell parses without executing.
		// This regression-guards against the v0.11 blocker where HTML-comment
		// markers (`<!--`) were used in the hook script body, parsing as a
		// `<` redirection and breaking every push with a syntax error.
		cmd := exec.Command("sh", "-n", hookPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("hook is not valid shell — sh -n failed: %v\noutput: %s", err, string(out))
		}
	})
}

// @ac AC-27
func TestInitInstallHook_FencedMarkersPresent(t *testing.T) {
	t.Run("spec-manifest/AC-27/hook content wrapped in shell-comment markers", func(t *testing.T) {
		dir := setupHookDir(t)

		_, code := runCLI(t, dir, "init", "--install-hook")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d", code)
		}

		hookPath := filepath.Join(dir, ".git", "hooks", "pre-push")
		data, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatal(err)
		}
		body := string(data)
		if !strings.Contains(body, "# specter:begin v1") {
			t.Errorf("expected shell-comment begin marker, got:\n%s", body)
		}
		if !strings.Contains(body, "# specter:end") {
			t.Errorf("expected shell-comment end marker, got:\n%s", body)
		}
		// HTML-comment markers must NOT be present — invalid shell syntax.
		if strings.Contains(body, "<!--") {
			t.Errorf("hook must not contain HTML-comment markers (invalid in sh), got:\n%s", body)
		}
	})
}

// @ac AC-27
func TestInitInstallHook_IdempotentReRun_PreservesOutOfFence(t *testing.T) {
	t.Run("spec-manifest/AC-27/re-running --install-hook preserves user content outside fence", func(t *testing.T) {
		dir := setupHookDir(t)

		_, code := runCLI(t, dir, "init", "--install-hook")
		if code != 0 {
			t.Fatalf("first run expected exit 0, got %d", code)
		}
		hookPath := filepath.Join(dir, ".git", "hooks", "pre-push")

		// Append user-authored content after the fence.
		original, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatal(err)
		}
		userMarker := "\n# user-authored hook content\nrunning_extra_check"
		if err := os.WriteFile(hookPath, append(original, []byte(userMarker)...), 0755); err != nil {
			t.Fatal(err)
		}

		// Re-run.
		_, code = runCLI(t, dir, "init", "--install-hook")
		if code != 0 {
			t.Fatalf("re-run expected exit 0, got %d", code)
		}

		final, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(final), userMarker) {
			t.Errorf("expected user-authored content preserved across re-run, got:\n%s", string(final))
		}
	})
}

// @ac AC-100
func TestHookReinstallUsesWholeMarkerLines(t *testing.T) {
	for _, tc := range []struct{ name, eol string }{{"LF", "\n"}, {"CRLF", "\r\n"}} {
		t.Run("spec-manifest/AC-100/"+tc.name, func(t *testing.T) {
			dir := setupHookDir(t)
			path := filepath.Join(dir, ".git", "hooks", "pre-push")
			const begin, end = "# specter:begin v1", "# specter:end"
			prefix := strings.Join([]string{
				"#!/bin/sh", "# user comment mentions " + begin,
				"# preserve this comment", end + " is mentioned here", "",
			}, tc.eol)
			suffix := tc.eol + "# user's footer"
			old := prefix + begin + tc.eol + "# old managed body" + tc.eol + end + suffix
			if err := os.WriteFile(path, []byte(old), 0755); err != nil {
				t.Fatal(err)
			}
			if out, code := runCLI(t, dir, "init", "--install-hook"); code != 0 {
				t.Fatalf("exit = %d: %s", code, out)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got := string(data)
			if !strings.HasPrefix(got, prefix+begin) || !strings.HasSuffix(got, end+suffix) || strings.Contains(got, "# old managed body") {
				t.Fatalf("hook did not preserve user content and replace the old body:\n%s", got)
			}
			if n := strings.Count(got, "specter pre-push-check --"); n != 1 {
				t.Errorf("new managed commands = %d, want 1", n)
			}
		})
	}
}
