// @spec spec-manifest
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @ac AC-99
func TestHookPathPolicy(t *testing.T) {
	t.Run("spec-manifest/AC-99/refuse linked paths", func(t *testing.T) {
		for _, name := range []string{"hooks directory", "hook file", "dangling hook", "loop"} {
			t.Run(name, func(t *testing.T) {
				dir := setupHookDir(t)
				hooks := filepath.Join(dir, ".git", "hooks")
				path := filepath.Join(hooks, "pre-push")
				target := "fixture"
				switch name {
				case "loop":
					target = filepath.Base(path)
				case "hooks directory":
					path = hooks
					if err := os.Rename(hooks, filepath.Join(filepath.Dir(hooks), target)); err != nil {
						t.Fatal(err)
					}
				case "hook file":
					if err := os.WriteFile(filepath.Join(hooks, target), []byte("fixture\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
				out, errOut, code := runCLISplit(t, dir, "init", "--install-hook")
				if code != 1 || out != "" || !strings.Contains(errOut, "symlink") || !strings.Contains(errOut, filepath.Base(path)) {
					t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
				}
				if got, err := os.Readlink(path); err != nil || got != target {
					t.Fatalf("link = %q, error = %v", got, err)
				}
				dst := filepath.Join(filepath.Dir(path), target)
				switch name {
				case "hooks directory":
					entries, err := os.ReadDir(dst)
					if err != nil || len(entries) != 0 {
						t.Errorf("directory entries = %v, error = %v", entries, err)
					}
				case "hook file":
					data, err := os.ReadFile(dst)
					if err != nil || string(data) != "fixture\n" {
						t.Errorf("contents = %q, error = %v", data, err)
					}
					info, err := os.Stat(dst)
					if err != nil || info.Mode().Perm() != 0600 {
						t.Errorf("file mode changed or stat failed: %v, %v", info, err)
					}
				case "dangling hook":
					if _, err := os.Lstat(dst); !os.IsNotExist(err) {
						t.Errorf("expected absent fixture, got %v", err)
					}
				}
			})
		}
	})
	t.Run("spec-manifest/AC-99/install over a regular file", func(t *testing.T) {
		dir := setupHookDir(t)
		path := filepath.Join(dir, ".git", "hooks", "pre-push")
		const userLine = "# my local hook\n"
		if err := os.WriteFile(path, []byte(userLine), 0600); err != nil {
			t.Fatal(err)
		}
		if out, code := runCLI(t, dir, "init", "--install-hook"); code != 0 {
			t.Fatalf("exit = %d: %s", code, out)
		}
		got, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(got), userLine) || !strings.Contains(string(got), "# specter:begin v1\n") {
			t.Errorf("hook = %q, error = %v", got, err)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0755 {
			t.Errorf("expected executable hook, got %v, %v", info, err)
		}
	})
}
