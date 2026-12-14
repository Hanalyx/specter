// The installed pre-push hook checks a push to a remote whose name looks
// like a flag.
//
// @spec spec-manifest
package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runSplitIn runs name with args in dir under env and stdin, and returns
// stdout, stderr and the exit code. A command that cannot start is fatal.
func runSplitIn(t *testing.T, dir string, env []string, stdin string, name string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return stdout.String(), stderr.String(), exitErr.ExitCode()
	}
	t.Fatalf("%s %v could not run: %v", name, args, err)
	return "", "", -1
}

// @ac AC-96
func TestPrePushHookChecksFlagLikeRemote(t *testing.T) {
	t.Run("spec-manifest/AC-96/push to a remote named --help is checked", func(t *testing.T) {
		gitPath, gitErr := exec.LookPath("git")
		shPath, shErr := exec.LookPath("sh")
		if gitErr != nil || shErr != nil {
			t.Skipf("this test drives a real git push through a shell hook and needs git and sh on PATH (git: %v, sh: %v)", gitErr, shErr)
		}
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		// PATH is one directory of links: git, sh, and specter pointing at
		// this test binary, which acts as the CLI because SPECTER_TEST=1.
		env := envWithPath(t, linkTools(t, map[string]string{"git": gitPath, "sh": shPath, "specter": self}))

		remote := filepath.Join(t.TempDir(), "remote.git")
		mustGit(t, t.TempDir(), env, "init", "--quiet", "--bare", "--initial-branch=main", remote)
		work := t.TempDir()
		mustGit(t, work, env, "init", "--quiet", "--initial-branch=main")
		mustGit(t, work, env, "remote", "add", "origin", remote)
		mustGit(t, work, env, "remote", "add", "--", "--help", remote)
		remoteMain := func() string {
			return mustGit(t, remote, env, "rev-parse", "refs/heads/main")
		}

		if err := writeFileAt(work, "x.go", "package main\n\nfunc x() {}\n"); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, env, "add", "x.go")
		mustGit(t, work, env, "commit", "--quiet", "-m", "add x")
		mustGit(t, work, env, "push", "--quiet", "origin", "main")
		base := mustGit(t, work, env, "rev-parse", "HEAD")

		if out, code := runIn(t, work, env, self, "init", "--install-hook"); code != 0 {
			t.Fatalf("init --install-hook exit %d:\n%s", code, out)
		}
		hook, err := os.ReadFile(filepath.Join(work, ".git", "hooks", "pre-push"))
		if err != nil {
			t.Fatalf("no installed hook: %v", err)
		}

		if err := writeFileAt(work, "x.go", "package main\n\nfunc x() {}\n\nfunc y() {}\n"); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, env, "commit", "--quiet", "-am", "change x")
		head := mustGit(t, work, env, "rev-parse", "HEAD")

		t.Run("hook passes -- before the arguments", func(t *testing.T) {
			found := false
			for _, line := range strings.Split(string(hook), "\n") {
				if strings.HasPrefix(line, `specter pre-push-check -- "$@"`) {
					found = true
				}
			}
			if !found {
				t.Errorf("no hook line starts with %q:\n%s", `specter pre-push-check -- "$@"`, hook)
			}
		})

		for _, tc := range []struct{ name, remoteArg string }{
			{"control push to origin is blocked", "origin"},
			{"push to --help is blocked", "--help"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				args := []string{"push", "origin", "main"}
				if tc.remoteArg != "origin" {
					args = []string{"push", "--", tc.remoteArg, "main"}
				}
				_, stderr, code := runSplitIn(t, work, env, "", "git", args...)
				if code == 0 {
					t.Errorf("git %v exit 0, want non-zero\nstderr:\n%s", args, stderr)
				}
				if first := strings.SplitN(stderr, "\n", 2)[0]; first != "specter pre-push: push blocked" {
					t.Errorf("git %v stderr first line = %q, want %q\nstderr:\n%s", args, first, "specter pre-push: push blocked", stderr)
				}
				if got := remoteMain(); got != base {
					t.Errorf("remote main = %s after git %v, want it unchanged at %s", got, args, base)
				}
			})
		}

		// Guard: the check accepts -- before its operands. This already
		// exits 1 on the current release.
		t.Run("direct run with -- before a flag-like remote blocks", func(t *testing.T) {
			stdin := "refs/heads/main " + head + " refs/heads/main " + base + "\n"
			_, stderr, code := runSplitIn(t, work, env, stdin, self, "pre-push-check", "--", "--help", remote)
			if code != 1 {
				t.Errorf("pre-push-check -- --help exit %d, want 1\nstderr:\n%s", code, stderr)
			}
		})
	})
}
