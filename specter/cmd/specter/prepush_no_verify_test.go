// End-to-end test of the installed pre-push hook against a real remote.
//
// @spec spec-manifest
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `git push --no-verify` pushes a commit the installed hook rejects. The
// fixture is a work repository with a local bare repository as its remote,
// and the hook is the one `specter init --install-hook` writes. The plain
// push comes first and must be refused: without it, a hook that never blocks
// would make the bypass push pass for the wrong reason.
//
// The hook finds `specter` through a shim directory placed first on a PATH
// that otherwise holds only git and sh. The shim records each invocation and
// then runs this test binary as the CLI, so the test can tell a hook that
// ran from a hook that was skipped.
//
// @ac AC-29
func TestPrePushHook_NoVerifyBypassesInstalledHook(t *testing.T) {
	t.Run("spec-manifest/AC-29/push --no-verify bypasses the installed hook", func(t *testing.T) {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		shim := t.TempDir()
		callLog := filepath.Join(t.TempDir(), "specter-calls.log")
		script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\nexec '%s' \"$@\"\n", callLog, self)
		if err := os.WriteFile(filepath.Join(shim, "specter"), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
		env := hermeticGitEnv(t, shim)
		hookCalls := func() []string {
			data, err := os.ReadFile(callLog)
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				if strings.HasPrefix(line, "pre-push-check") {
					calls = append(calls, line)
				}
			}
			return calls
		}

		remote := filepath.Join(t.TempDir(), "remote.git")
		mustGit(t, t.TempDir(), env, "init", "--quiet", "--bare", "--initial-branch=main", remote)
		work := t.TempDir()
		mustGit(t, work, env, "init", "--quiet", "--initial-branch=main")
		mustGit(t, work, env, "remote", "add", "origin", remote)
		remoteMain := func() string {
			return mustGit(t, remote, env, "rev-parse", "refs/heads/main")
		}

		// The remote branch must exist before the hook is asked about a
		// range: on a first push of a new branch the hook has no base and
		// lets the push through.
		if err := writeFileAt(work, "README.md", "# fixture\n"); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, env, "add", "README.md")
		mustGit(t, work, env, "commit", "--quiet", "-m", "initial")
		mustGit(t, work, env, "push", "--quiet", "origin", "main")
		base := mustGit(t, work, env, "rev-parse", "HEAD")
		if got := remoteMain(); got != base {
			t.Fatalf("fixture: remote main = %s after the first push, want %s", got, base)
		}

		// The product writes the hook.
		if out, code := runIn(t, work, env, self, "init", "--install-hook"); code != 0 {
			t.Fatalf("init --install-hook exit %d:\n%s", code, out)
		}
		hookPath := filepath.Join(work, ".git", "hooks", "pre-push")
		hook, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatalf("no installed hook: %v", err)
		}
		if !strings.Contains(string(hook), "specter pre-push-check") {
			t.Fatalf("the installed hook does not call pre-push-check:\n%s", hook)
		}
		if n := len(hookCalls()); n != 0 {
			t.Fatalf("fixture: %d pre-push-check call(s) before any push through the hook", n)
		}

		// AC input: an implementation change with no annotation delta.
		if err := writeFileAt(work, "foo.go", "package main\n\nfunc bar() {}\n"); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, env, "add", "foo.go")
		mustGit(t, work, env, "commit", "--quiet", "-m", "add foo")
		head := mustGit(t, work, env, "rev-parse", "HEAD")
		if head == base {
			t.Fatal("fixture: the implementation commit did not move HEAD")
		}

		// Control: the hook refuses this push and the remote does not move.
		out, code := runIn(t, work, env, "git", "push", "origin", "main")
		if code == 0 {
			t.Fatalf("control: plain `git push` exit 0, want a refusal. The hook does not reject this diff, so the bypass below would prove nothing. output:\n%s", out)
		}
		if !strings.Contains(out, "push blocked") {
			t.Fatalf("control: the push failed without the hook's refusal message, so something else stopped it:\n%s", out)
		}
		if got := remoteMain(); got != base {
			t.Fatalf("control: remote main = %s after a refused push, want %s", got, base)
		}
		if n := len(hookCalls()); n != 1 {
			t.Fatalf("control: the hook called pre-push-check %d time(s), want 1", n)
		}

		// The hook is still installed, unchanged, when the bypass runs.
		again, err := os.ReadFile(hookPath)
		if err != nil || string(again) != string(hook) {
			t.Fatalf("the installed hook changed between the two pushes (read error: %v)", err)
		}
		if info, err := os.Stat(hookPath); err != nil || info.Mode()&0111 == 0 {
			t.Fatalf("the installed hook is not executable before the bypass push: %v", err)
		}

		// AC-29: same commit, same hook, --no-verify.
		out, code = runIn(t, work, env, "git", "push", "--no-verify", "origin", "main")
		if code != 0 {
			t.Errorf("`git push --no-verify` exit %d, want 0. output:\n%s", code, out)
		}
		if got := remoteMain(); got != head {
			t.Errorf("remote main = %s after `git push --no-verify`, want the pushed commit %s", got, head)
		}
		if n := len(hookCalls()); n != 1 {
			t.Errorf("pre-push-check ran %d time(s) in total, want 1: the hook ran during the --no-verify push", n)
		}
		if strings.Contains(out, "push blocked") || strings.Contains(out, "specter pre-push") {
			t.Errorf("the --no-verify push printed hook output:\n%s", out)
		}
	})
}
