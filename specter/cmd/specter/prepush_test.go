// CLI integration tests for `specter pre-push-check`.
//
// @spec spec-manifest
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeFileAt(dir, name, content string) error {
	return os.WriteFile(filepath.Join(dir, name), []byte(content), 0644)
}

// runGitInDir runs a git command in dir and returns stdout. Fatals on error.
func runGitInDir(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

// setupGitRepo creates a fresh git repo in t.TempDir(), seeds it with one
// commit, and returns the repo path.
func setupBareGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	runGitInDir(t, dir, "init", "--initial-branch=main")
	runGitInDir(t, dir, "config", "user.email", "test@example.com")
	runGitInDir(t, dir, "config", "user.name", "Test User")
	runGitInDir(t, dir, "config", "commit.gpgsign", "false")

	// Initial commit so HEAD is valid.
	if err := writeFileAt(dir, "README.md", "# initial\n"); err != nil {
		t.Fatal(err)
	}
	runGitInDir(t, dir, "add", "README.md")
	runGitInDir(t, dir, "commit", "-m", "initial")

	return dir
}

// runCLIWithStdin runs the specter CLI with the given stdin and args from
// the given dir. Uses the self-invocation pattern (see cli_test.go's runCLI):
// re-invokes the test binary with SPECTER_TEST=1 so the test process acts
// as the CLI. This avoids needing a pre-built ./bin/specter at test time —
// CI runs `go test` before `go build`, so a hardcoded path to the built
// binary fails with "no such file or directory".
func runCLIWithStdin(t *testing.T, dir, stdin string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "SPECTER_TEST=1")
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("unexpected exec error: %v", err)
	}
	return string(out), code
}

// @ac AC-28
func TestPrePushCheck_ImplOnlyDiff_Blocks(t *testing.T) {
	t.Run("spec-manifest/AC-28/pre-push-check blocks push with impl-only diff", func(t *testing.T) {
		dir := setupBareGitRepo(t)
		baseSha := runGitInDir(t, dir, "rev-parse", "HEAD")

		// Add an impl change with no @spec/@ac annotation.
		if err := writeFileAt(dir, "foo.go", "package main\nfunc bar() {}\n"); err != nil {
			t.Fatal(err)
		}
		runGitInDir(t, dir, "add", "foo.go")
		runGitInDir(t, dir, "commit", "-m", "add foo")
		headSha := runGitInDir(t, dir, "rev-parse", "HEAD")

		stdin := fmt.Sprintf("refs/heads/main %s refs/heads/main %s\n", headSha, baseSha)
		out, code := runCLIWithStdin(t, dir, stdin, "pre-push-check")

		if code == 0 {
			t.Fatalf("expected nonzero exit for impl-only diff, got 0; output:\n%s", out)
		}
		if !strings.Contains(out, "push blocked") && !strings.Contains(out, "annotation") {
			t.Errorf("expected blocked-push diagnostic in output, got:\n%s", out)
		}
	})
}

// @ac AC-28
func TestPrePushCheck_AnnotationDelta_Allows(t *testing.T) {
	t.Run("spec-manifest/AC-28/pre-push-check allows push when annotation delta present", func(t *testing.T) {
		dir := setupBareGitRepo(t)
		baseSha := runGitInDir(t, dir, "rev-parse", "HEAD")

		if err := writeFileAt(dir, "foo.go", "package main\nfunc bar() {}\n"); err != nil {
			t.Fatal(err)
		}
		if err := writeFileAt(dir, "foo_test.go", "package main\n\n// @spec spec-foo\n// @ac AC-01\nfunc TestBar(t *testing.T) {}\n"); err != nil {
			t.Fatal(err)
		}
		runGitInDir(t, dir, "add", ".")
		runGitInDir(t, dir, "commit", "-m", "add foo + test")
		headSha := runGitInDir(t, dir, "rev-parse", "HEAD")

		stdin := fmt.Sprintf("refs/heads/main %s refs/heads/main %s\n", headSha, baseSha)
		out, code := runCLIWithStdin(t, dir, stdin, "pre-push-check")

		if code != 0 {
			t.Fatalf("expected exit 0 for impl + annotation delta, got %d; output:\n%s", code, out)
		}
	})
}

// @ac AC-28
func TestPrePushCheck_DocsOnly_Allows(t *testing.T) {
	t.Run("spec-manifest/AC-28/pre-push-check allows docs-only diff", func(t *testing.T) {
		dir := setupBareGitRepo(t)
		baseSha := runGitInDir(t, dir, "rev-parse", "HEAD")

		if err := writeFileAt(dir, "NOTES.md", "# notes\n"); err != nil {
			t.Fatal(err)
		}
		runGitInDir(t, dir, "add", "NOTES.md")
		runGitInDir(t, dir, "commit", "-m", "add notes")
		headSha := runGitInDir(t, dir, "rev-parse", "HEAD")

		stdin := fmt.Sprintf("refs/heads/main %s refs/heads/main %s\n", headSha, baseSha)
		_, code := runCLIWithStdin(t, dir, stdin, "pre-push-check")

		if code != 0 {
			t.Errorf("expected exit 0 for docs-only diff, got %d", code)
		}
	})
}

// @ac AC-28
func TestPrePushCheck_DeletedBranch_Allows(t *testing.T) {
	t.Run("spec-manifest/AC-28/pre-push-check skips deleted-branch refs", func(t *testing.T) {
		dir := setupBareGitRepo(t)
		// Deleted branch: local sha = ZeroSha. Nothing to inspect.
		stdin := "refs/heads/gone 0000000000000000000000000000000000000000 refs/heads/gone aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"
		_, code := runCLIWithStdin(t, dir, stdin, "pre-push-check")

		if code != 0 {
			t.Errorf("expected exit 0 for deleted-branch ref, got %d", code)
		}
	})
}

// @ac AC-86
func TestPrePushDisplaySettings(t *testing.T) {
	t.Run("spec-manifest/AC-86", func(t *testing.T) {
		dir := setupBareGitRepo(t)
		writeRawFile(t, dir, "src/impl.go", "package p\nconst X = 1\n")
		runGitInDir(t, dir, "add", "src")
		runGitInDir(t, dir, "commit", "-qm", "baseline")
		base := runGitInDir(t, dir, "rev-parse", "HEAD")
		head := commitC37(t, dir, "annotated code change", map[string]string{"src/impl.go": "package p\nconst X = 2\n", "sample_test.go": "package p\n// @ac AC-02\n"})
		for _, tc := range []struct{ name, color, relative, subdir string }{
			{"defaults", "false", "false", "."}, {"color", "always", "false", "."}, {"relative", "false", "true", "src"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				runGitInDir(t, dir, "config", "color.diff", tc.color)
				runGitInDir(t, dir, "config", "diff.relative", tc.relative)
				out, code := runCLIWithStdin(t, filepath.Join(dir, tc.subdir), pushLine(head, base), "pre-push-check")
				if code != 0 {
					t.Fatalf("annotated change: exit %d, want 0: %s", code, out)
				}
			})
		}
	})
}

// @ac AC-87
func TestPrePushHookEscapesFileNames(t *testing.T) {
	t.Run("spec-manifest/AC-87/installed hook names both paths on single lines", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("fixture requires Unix filenames")
		}
		const newline = "two\nlines.go"
		const literal = `two\nlines.go`
		dir := setupBareGitRepo(t)
		base := commitC37(t, dir, "base", map[string]string{newline: "package p\n"})
		head := commitC37(t, dir, "head", map[string]string{newline: "package p\nvar =\n", literal: "package p\n"})

		if out, code := runCLI(t, dir, "init", "--install-hook"); code != 0 {
			t.Fatalf("install hook: %s", out)
		}
		shim := t.TempDir()
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(self, filepath.Join(shim, "specter")); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(filepath.Join(dir, ".git", "hooks", "pre-push"), "origin", "unused")
		cmd.Dir = dir
		cmd.Env = hermeticGitEnv(t, shim)
		cmd.Stdin = strings.NewReader(pushLine(head, base))
		_, err = cmd.Output()
		exit, ok := err.(*exec.ExitError)
		if !ok || exit.ExitCode() != 1 {
			t.Fatalf("expected the hook to block with exit 1, got %v", err)
		}
		message := string(exit.Stderr)
		for _, row := range []string{
			"specter pre-push: push blocked\n",
			"\n    - " + `two\nlines.go` + "\n",
			"\n    - " + `two\\nlines.go` + "\n",
			"\n    could not compare " + `two\nlines.go: head does not parse`,
		} {
			if !strings.Contains(message, row) {
				t.Errorf("missing %q in hook stderr: %q", row, message)
			}
		}
		if strings.Contains(message, newline) {
			t.Errorf("hook stderr contains the raw newline filename: %q", message)
		}
	})
}

// @ac AC-88
func TestPrePushTextAnnotationDelta(t *testing.T) {
	for _, state := range []string{"clean", "working", "staged", "committed", "threshold", "unannotated"} {
		t.Run("spec-manifest/AC-88/"+state, func(t *testing.T) {
			dir := setupBareGitRepo(t)
			if out, code := runCLI(t, dir, "init", "--install-hook"); code != 0 {
				t.Fatalf("install hook: %s", out)
			}
			const attributes = "qa/* -diff\n"
			if state == "committed" {
				writeRawFile(t, dir, ".gitattributes", attributes)
			}
			writeRawFile(t, dir, "qa/parcel_test.go", "package qa\n")
			base := commitC37(t, dir, "base", map[string]string{"parcel.go": "package parcel\nconst Size = 1\n"})
			changes := map[string]string{"parcel.go": "package parcel\nconst Size = 2\n"}
			if state != "unannotated" {
				changes["qa/parcel_test.go"] = "package qa\n// @ac AC-02\n"
			}
			head := commitC37(t, dir, "change", changes)
			if state == "working" || state == "staged" {
				writeRawFile(t, dir, ".gitattributes", attributes)
			}
			if state == "staged" {
				runGitInDir(t, dir, "add", ".gitattributes")
			}
			if state == "threshold" {
				runGitInDir(t, dir, "config", "core.bigFileThreshold", "1")
			}
			shim := t.TempDir()
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(self, filepath.Join(shim, "specter")); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", filepath.Join(dir, ".git", "hooks", "pre-push"), "origin", "unused")
			cmd.Dir = dir
			cmd.Env = hermeticGitEnv(t, shim)
			cmd.Stdin = strings.NewReader(pushLine(head, base))
			output, err := cmd.CombinedOutput()
			if state == "unannotated" {
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 || !strings.Contains(string(output), "push blocked") {
					t.Fatalf("want blocked, exit 1; got %v: %s", err, output)
				}
			} else if err != nil {
				t.Fatalf("annotated range: %v: %s", err, output)
			}
		})
	}
}
