// @spec spec-manifest
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func allMarkdownWrite(t *testing.T, root, path, body string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func allMarkdownGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	} else {
		return strings.TrimSpace(string(out))
	}
	return ""
}

func allMarkdownRoot(t *testing.T, checkout bool) string {
	t.Helper()
	root := t.TempDir()
	if checkout {
		allMarkdownGit(t, root, "init", "-q")
	}
	return root
}

func allMarkdownCall(name string) string {
	return "t.Run \n (\n" + strconv.Quote(name) + ", func(t *testing.T) {})\n"
}

func allMarkdownAssert(t *testing.T, root string, want map[string]string) {
	t.Helper()
	found, err := discoverInstructions(root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var wantViolations []string
	for path, name := range want {
		got[path] = ""
		if strings.Contains(name, " brief") {
			wantViolations = append(wantViolations, fmt.Sprintf("%s: %q", path, name))
		}
	}
	for _, example := range found {
		if got[example.path] != "" {
			t.Errorf("duplicate name at %q: %v", example.path, found)
		}
		got[example.path] = example.name
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("discovered names: got %#v, want %#v", got, want)
	}
	violations := instructionViolations(found)
	if len(violations) != len(wantViolations) {
		t.Errorf("violations: got %q, want %q", violations, wantViolations)
	}
	for _, expected := range wantViolations {
		matches := 0
		for _, actual := range violations {
			if actual == expected {
				matches++
			}
		}
		if matches != 1 {
			t.Errorf("want exactly one violation %q, got %q", expected, violations)
		}
	}
}

// @ac AC-82
func TestGoInstructionAllMarkdown(t *testing.T) {
	for _, checkout := range []bool{false, true} {
		route := "archive"
		if checkout {
			route = "git"
		}
		t.Run("spec-manifest/AC-82/"+route+" included paths and names", func(t *testing.T) {
			root := allMarkdownRoot(t, checkout)
			paths := []string{"vscode-extension/README.md", "new-guides/nested/guide.md", ".github/new-guide.md", "new-guides/space name.md", "new-guides/line\nbreak.md"}
			for _, pair := range []string{"guard-spec/AC-01", "spec-id/AC-NN"} {
				for _, separator := range []string{" ", "/"} {
					want := map[string]string{}
					for _, path := range paths {
						name := pair + separator + "brief description"
						allMarkdownWrite(t, root, path, allMarkdownCall(name))
						want[path] = name
					}
					// Both tracked and untracked candidates must be selected.
					if checkout {
						allMarkdownGit(t, root, "add", "--", paths[0], paths[3], paths[4])
					}
					allMarkdownAssert(t, root, want)
				}
			}
		})
		t.Run("spec-manifest/AC-82/"+route+" explicit exclusions and root boundaries", func(t *testing.T) {
			root := allMarkdownRoot(t, checkout)
			bad := "guard-spec/AC-01 brief description"
			dirs := []string{".git", ".workflow", ".claude", ".codex", ".agents", ".aws", ".idea", ".vscode", "node_modules", "vendor", "bin", "dist", "out", "research", "testdata", "fixtures"}
			for _, dir := range dirs {
				for _, prefix := range []string{"", "nested/"} {
					// A root .git directory changes an archive into checkout metadata.
					if !checkout && dir == ".git" && prefix == "" {
						continue
					}
					allMarkdownWrite(t, root, prefix+dir+"/guide.md", allMarkdownCall(bad))
				}
			}
			for _, dir := range []string{"specs", "docs/archive", "docs/context", "docs/design", "docs/reviewer", "docs/roadmap"} {
				allMarkdownWrite(t, root, dir+"/guide.md", allMarkdownCall(bad))
			}
			for _, path := range []string{"AGENTS.md", "CLAUDE.md", "BACKLOG.md", "docs/DOC_STYLE_GUIDE.md", "CHANGELOG.md", "nested/CHANGELOG.md"} {
				allMarkdownWrite(t, root, path, allMarkdownCall(bad))
			}
			want := map[string]string{"README.md": "guard-spec/AC-01/control"}
			allMarkdownWrite(t, root, "README.md", allMarkdownCall(want["README.md"]))
			// Root-relative exclusions must not suppress similarly named nested content.
			for _, path := range []string{"nested/specs/guide.md", "nested/docs/archive/guide.md", "nested/docs/context/guide.md", "nested/docs/design/guide.md", "nested/docs/reviewer/guide.md", "nested/docs/roadmap/guide.md", "nested/AGENTS.md", "nested/CLAUDE.md", "nested/BACKLOG.md", "nested/docs/DOC_STYLE_GUIDE.md"} {
				allMarkdownWrite(t, root, path, allMarkdownCall(bad))
				want[path] = bad
			}
			if checkout {
				allMarkdownGit(t, root, "add", "-f", "--", ".", ":!.git")
			}
			allMarkdownAssert(t, root, want)
		})
	}
}

// @ac AC-82
func TestGoInstructionAllMarkdownGitBoundaries(t *testing.T) {
	t.Run("spec-manifest/AC-82/ignored untracked then force added", func(t *testing.T) {
		root := allMarkdownRoot(t, true)
		allMarkdownWrite(t, root, ".gitignore", "custom-local/\n")
		allMarkdownWrite(t, root, "README.md", allMarkdownCall("guard-spec/AC-01/control"))
		allMarkdownWrite(t, root, "custom-local/guide.md", allMarkdownCall("guard-spec/AC-01 brief description"))
		want := map[string]string{"README.md": "guard-spec/AC-01/control"}
		allMarkdownAssert(t, root, want)
		allMarkdownGit(t, root, "add", "-f", "--", "custom-local/guide.md")
		want["custom-local/guide.md"] = "guard-spec/AC-01 brief description"
		allMarkdownAssert(t, root, want)
	})
	for _, worktree := range []bool{false, true} {
		t.Run(fmt.Sprintf("spec-manifest/AC-82/enclosing checkout worktree=%t", worktree), func(t *testing.T) {
			enclosing := allMarkdownRoot(t, true)
			allMarkdownWrite(t, enclosing, "sibling/guide.md", allMarkdownCall("guard-spec/AC-01 outside project"))
			allMarkdownWrite(t, enclosing, "project/README.md", allMarkdownCall("guard-spec/AC-01/control"))
			allMarkdownGit(t, enclosing, "add", ".")
			if worktree {
				allMarkdownGit(t, enclosing, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "fixture")
				linked := filepath.Join(t.TempDir(), "linked")
				allMarkdownGit(t, enclosing, "worktree", "add", "--detach", "-q", linked)
				enclosing = linked
				info, err := os.Stat(filepath.Join(enclosing, ".git"))
				if err != nil || info.IsDir() {
					t.Fatalf("expected real worktree .git file: %v", err)
				}
			}
			root := filepath.Join(enclosing, "project")
			allMarkdownWrite(t, root, ".gitignore", "local/\n")
			allMarkdownWrite(t, root, "local/guide.md", allMarkdownCall("guard-spec/AC-01 ignored"))
			allMarkdownAssert(t, root, map[string]string{"README.md": "guard-spec/AC-01/control"})
			t.Setenv("PATH", t.TempDir())
			if _, err := discoverInstructions(root); err == nil {
				t.Error("missing Git in enclosing checkout must return an error")
			}
		})
	}
}

// @ac AC-82
func TestGoInstructionAllMarkdownFailures(t *testing.T) {
	t.Run("spec-manifest/AC-82/archive without Git", func(t *testing.T) {
		root := allMarkdownRoot(t, false)
		allMarkdownWrite(t, root, "README.md", allMarkdownCall("guard-spec/AC-01/control"))
		t.Setenv("PATH", t.TempDir())
		allMarkdownAssert(t, root, map[string]string{"README.md": "guard-spec/AC-01/control"})
	})
	t.Run("spec-manifest/AC-82/failed Git inventory", func(t *testing.T) {
		root := allMarkdownRoot(t, true)
		allMarkdownWrite(t, root, "README.md", allMarkdownCall("guard-spec/AC-01/control"))
		git, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		wrapper := t.TempDir()
		// Permit checkout detection, fail every inventory command deterministically.
		script := "#!/bin/sh\nfor arg do\n if [ \"$arg\" = rev-parse ]; then exec " + strconv.Quote(git) + " \"$@\"; fi\ndone\nexit 73\n"
		if err := os.WriteFile(filepath.Join(wrapper, "git"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", wrapper)
		if _, err := discoverInstructions(root); err == nil {
			t.Error("failed Git inventory must return an error")
		}
	})
	for _, checkout := range []bool{false, true} {
		t.Run(fmt.Sprintf("spec-manifest/AC-82/candidate read failure git=%t", checkout), func(t *testing.T) {
			root := allMarkdownRoot(t, checkout)
			allMarkdownWrite(t, root, "README.md", allMarkdownCall("guard-spec/AC-01/control"))
			if err := os.Symlink(filepath.Join(root, "missing-target"), filepath.Join(root, "unreadable.md")); err != nil {
				t.Fatal(err)
			}
			if checkout {
				allMarkdownGit(t, root, "add", "--", "unreadable.md")
			}
			if _, err := discoverInstructions(root); err == nil {
				t.Error("candidate read failure must return an error")
			}
		})
	}
}
