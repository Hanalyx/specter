// The installed pre-push hook fails closed when specter is not on the PATH
// git runs it with.
//
// @spec spec-manifest
package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// oldHookBody is the fenced body that earlier releases installed. On the
// missing-binary branch it prints a line ending in "skipping check" and
// exits 0.
const oldHookBody = `# Specter pre-push hook (v0.11+).
#
# Blocks pushes that change implementation files without adding or removing
# a Source-recognized @spec / @ac record in any file category. Empty or invalid
# payloads count. Bypass with: git push --no-verify
#
# Reads git's standard pre-push stdin format and delegates to
# 'specter pre-push-check' for the diff analysis.

if ! command -v specter >/dev/null 2>&1; then
  echo "specter pre-push hook: 'specter' binary not found on PATH; skipping check" >&2
  exit 0
fi

specter pre-push-check "$@"
`

// missingBinaryStderr is the exact stderr the hook writes when specter is
// not on PATH.
var missingBinaryStderr = []string{
	"specter pre-push hook: 'specter' was not found on PATH; push blocked.",
	"  Install Specter, or add the directory that holds it to the PATH that git uses, then push again.",
	"  To skip this check on purpose, run: git push --no-verify",
}

const (
	hookBegin = "# specter:begin v1"
	hookEnd   = "# specter:end"
)

// linkTools returns a new directory holding symbolic links named after each
// entry of tools, pointing at the given targets.
func linkTools(t *testing.T, tools map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, target := range tools {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatalf("link %s: %v", name, err)
		}
	}
	return dir
}

// envWithPath returns the hermetic git environment with PATH set to exactly
// path, so no directory of the host machine can supply specter.
func envWithPath(t *testing.T, path string) []string {
	t.Helper()
	var env []string
	for _, kv := range hermeticGitEnv(t) {
		if strings.HasPrefix(kv, "PATH=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "PATH="+path)
}

// fencedBody returns the lines strictly between the begin and end markers.
func fencedBody(t *testing.T, hook string) []string {
	t.Helper()
	lines := strings.Split(hook, "\n")
	begin, end := -1, -1
	for i, line := range lines {
		switch line {
		case hookBegin:
			begin = i
		case hookEnd:
			end = i
		}
	}
	if begin < 0 || end < begin {
		t.Fatalf("hook has no fenced region:\n%s", hook)
	}
	return lines[begin+1 : end]
}

// withOldBody rewrites an installed hook to carry the old fenced body, plus
// one user line right after the shebang and one after the end marker.
func withOldBody(t *testing.T, hook string) string {
	t.Helper()
	start := strings.Index(hook, hookBegin+"\n")
	stop := strings.Index(hook, hookEnd+"\n")
	if !strings.HasPrefix(hook, "#!/bin/sh\n") || start < 0 || stop < start {
		t.Fatalf("installed hook has an unexpected shape:\n%s", hook)
	}
	var b strings.Builder
	b.WriteString("#!/bin/sh\necho user-before\n")
	b.WriteString(hook[len("#!/bin/sh\n"):start])
	b.WriteString(hookBegin + "\n" + oldHookBody + hookEnd + "\n")
	b.WriteString("echo user-after\n")
	b.WriteString(hook[stop+len(hookEnd+"\n"):])
	return b.String()
}

// runHookDirect runs the hook under sh with empty stdin and returns stdout,
// stderr and the exit code.
func runHookDirect(t *testing.T, shPath, hookPath, dir string, env []string, remote string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(shPath, hookPath, "origin", remote)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = bytes.NewReader(nil)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run hook: %v", err)
		}
		code = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

var evalWord = regexp.MustCompile(`\beval\b`)

// @ac AC-94
func TestPrePushHookFailsClosedWithoutSpecter(t *testing.T) {
	t.Run("spec-manifest/AC-94/hook blocks the push when specter is not on PATH", func(t *testing.T) {
		gitPath, gitErr := exec.LookPath("git")
		shPath, shErr := exec.LookPath("sh")
		if gitErr != nil || shErr != nil {
			t.Skipf("this test drives a real git push through a shell hook and needs git and sh on PATH (git: %v, sh: %v)", gitErr, shErr)
		}
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}

		// Two PATH directories: one with only git and sh, one that adds a
		// link named specter to this test binary, which acts as the CLI
		// because the environment sets SPECTER_TEST=1.
		noSpecter := linkTools(t, map[string]string{"git": gitPath, "sh": shPath})
		withSpecter := linkTools(t, map[string]string{"git": gitPath, "sh": shPath, "specter": self})
		envNo := envWithPath(t, noSpecter)
		envWith := envWithPath(t, withSpecter)
		linkedSh := filepath.Join(noSpecter, "sh")

		remote := filepath.Join(t.TempDir(), "remote.git")
		mustGit(t, t.TempDir(), envWith, "init", "--quiet", "--bare", "--initial-branch=main", remote)
		work := t.TempDir()
		mustGit(t, work, envWith, "init", "--quiet", "--initial-branch=main")
		mustGit(t, work, envWith, "remote", "add", "origin", remote)
		remoteMain := func() string {
			return mustGit(t, remote, envWith, "rev-parse", "refs/heads/main")
		}

		if err := writeFileAt(work, "x.go", "package main\n\nfunc x() {}\n"); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, envWith, "add", "x.go")
		mustGit(t, work, envWith, "commit", "--quiet", "-m", "add x")
		mustGit(t, work, envWith, "push", "--quiet", "origin", "main")
		base := mustGit(t, work, envWith, "rev-parse", "HEAD")
		if got := remoteMain(); got != base {
			t.Fatalf("fixture: remote main = %s after the first push, want %s", got, base)
		}

		if out, code := runIn(t, work, envWith, self, "init", "--install-hook"); code != 0 {
			t.Fatalf("init --install-hook exit %d:\n%s", code, out)
		}
		hookPath := filepath.Join(work, ".git", "hooks", "pre-push")
		installed, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatalf("no installed hook: %v", err)
		}

		t.Run("direct run fails closed with the fix and bypass message", func(t *testing.T) {
			stdout, stderr, code := runHookDirect(t, linkedSh, hookPath, work, envNo, remote)
			if code != 1 {
				t.Errorf("direct hook run exit %d, want 1\nstderr:\n%s", code, stderr)
			}
			if stdout != "" {
				t.Errorf("direct hook run stdout = %q, want empty", stdout)
			}
			if got := outputLines(stderr); !slices.Equal(got, missingBinaryStderr) {
				t.Errorf("direct hook run stderr lines =\n%q\nwant\n%q", got, missingBinaryStderr)
			}
		})

		// Reinstall over a hook that carries the old body and user lines.
		if err := os.WriteFile(hookPath, []byte(withOldBody(t, string(installed))), 0o755); err != nil {
			t.Fatal(err)
		}
		if out, code := runIn(t, work, envWith, self, "init", "--install-hook"); code != 0 {
			t.Fatalf("second init --install-hook exit %d:\n%s", code, out)
		}
		data, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatal(err)
		}
		hook := string(data)

		t.Run("reinstall replaces the old body and keeps user lines", func(t *testing.T) {
			if strings.Contains(hook, "skipping check") {
				t.Errorf("hook after reinstall still contains the old skipping check branch:\n%s", hook)
			}
			lines := strings.Split(hook, "\n")
			for _, want := range []string{"echo user-before", "echo user-after"} {
				found := false
				for _, line := range lines {
					if line == want {
						found = true
					}
				}
				if !found {
					t.Errorf("hook after reinstall lost the user line %q:\n%s", want, hook)
				}
			}
			info, err := os.Stat(hookPath)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o755 {
				t.Errorf("hook mode = %o, want 755", info.Mode().Perm())
			}
			if out, code := runIn(t, work, envNo, linkedSh, "-n", hookPath); code != 0 {
				t.Errorf("sh -n on the hook exit %d:\n%s", code, out)
			}
			for _, line := range fencedBody(t, hook) {
				code := strings.TrimSpace(line)
				if code == "" || strings.HasPrefix(code, "#") {
					continue
				}
				if evalWord.MatchString(code) {
					t.Errorf("fenced body line uses eval: %q", line)
				}
				if strings.Contains(code, "`") {
					t.Errorf("fenced body line has a backquote: %q", line)
				}
				if strings.Contains(strings.ReplaceAll(code, `"$@"`, ""), "$") {
					t.Errorf("fenced body line has a parameter expansion other than \"$@\": %q", line)
				}
			}
		})

		// The reinstalled hook also fails closed. Its only stdout is the
		// user line placed before the fenced region.
		t.Run("reinstalled hook fails closed on a direct run", func(t *testing.T) {
			stdout, stderr, code := runHookDirect(t, linkedSh, hookPath, work, envNo, remote)
			if code != 1 {
				t.Errorf("direct run of the reinstalled hook exit %d, want 1\nstderr:\n%s", code, stderr)
			}
			if stdout != "user-before\n" {
				t.Errorf("direct run of the reinstalled hook stdout = %q, want only the user line", stdout)
			}
			if got := outputLines(stderr); !slices.Equal(got, missingBinaryStderr) {
				t.Errorf("direct run of the reinstalled hook stderr lines =\n%q\nwant\n%q", got, missingBinaryStderr)
			}
		})

		// A change to x.go with no annotation delta.
		if err := writeFileAt(work, "x.go", "package main\n\nfunc x() {}\n\nfunc y() {}\n"); err != nil {
			t.Fatal(err)
		}
		mustGit(t, work, envWith, "commit", "--quiet", "-am", "change x")
		head := mustGit(t, work, envWith, "rev-parse", "HEAD")

		t.Run("control push with specter on PATH is blocked", func(t *testing.T) {
			out, code := runIn(t, work, envWith, "git", "push", "origin", "main")
			if code == 0 {
				t.Errorf("push with specter on PATH exit 0, want non-zero:\n%s", out)
			}
			if !strings.Contains(out, "push blocked") {
				t.Errorf("push with specter on PATH failed without the hook's refusal:\n%s", out)
			}
			if got := remoteMain(); got != base {
				t.Errorf("remote main = %s after a blocked push, want %s", got, base)
			}
		})

		t.Run("push without specter on PATH is blocked", func(t *testing.T) {
			out, code := runIn(t, work, envNo, "git", "push", "origin", "main")
			if code == 0 {
				t.Errorf("push without specter on PATH exit 0, want non-zero:\n%s", out)
			}
			if got := remoteMain(); got != base {
				t.Errorf("remote main = %s after the push without specter, want it unchanged at %s", got, base)
			}
		})

		t.Run("push --no-verify without specter on PATH goes through", func(t *testing.T) {
			out, code := runIn(t, work, envNo, "git", "push", "--no-verify", "origin", "main")
			if code != 0 {
				t.Errorf("push --no-verify exit %d, want 0:\n%s", code, out)
			}
			if got := remoteMain(); got != head {
				t.Errorf("remote main = %s after push --no-verify, want local HEAD %s", got, head)
			}
		})
	})
}
