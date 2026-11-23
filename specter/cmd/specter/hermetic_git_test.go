// Shared fixture helpers for CLI tests that drive a real git repository.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// hermeticGitEnv returns an environment for git and for the CLI that reads
// nothing from the machine it runs on: no global or system git config, no
// inherited GIT_* variable (a test started from inside a hook inherits
// GIT_DIR), and a PATH holding only the directories given plus the ones git
// and sh live in. extraPath entries come first.
func hermeticGitEnv(t *testing.T, extraPath ...string) []string {
	t.Helper()
	dirs := append([]string{}, extraPath...)
	for _, tool := range []string{"git", "sh"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatalf("%s is required for this test: %v", tool, err)
		}
		dirs = append(dirs, filepath.Dir(p))
	}
	path := ""
	for i, d := range dirs {
		if i > 0 {
			path += string(os.PathListSeparator)
		}
		path += d
	}
	return []string{
		"PATH=" + path,
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
		"LC_ALL=C",
		"SPECTER_TEST=1",
	}
}

// runIn runs name with args in dir under env and returns the combined output
// and the exit code. A command that cannot start is fatal.
func runIn(t *testing.T, dir string, env []string, name string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return string(out), exitErr.ExitCode()
	}
	t.Fatalf("%s %v in %s could not run: %v", name, args, dir, err)
	return "", -1
}

// mustGit runs git and fails the test on a non-zero exit. It returns the
// output without the trailing newline.
func mustGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	out, code := runIn(t, dir, env, "git", args...)
	if code != 0 {
		t.Fatalf("git %v in %s exited %d:\n%s", args, dir, code, out)
	}
	for len(out) > 0 && (out[len(out)-1] == '\n' || out[len(out)-1] == '\r') {
		out = out[:len(out)-1]
	}
	return out
}
