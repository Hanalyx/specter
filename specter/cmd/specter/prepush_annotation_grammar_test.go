// @spec spec-manifest
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const grammarBaseImpl = "package fixture\n\nfunc Value() int { return 1 }\n"
const grammarSemanticImpl = "package fixture\n\nfunc Value() int { return 2 }\n"

type pushGrammarFixture struct {
	name, line    string
	removal, docs bool
	impl          string
	exit          int
}

func pushGrammarFixtures() []pushGrammarFixture {
	var cases []pushGrammarFixture
	for i, line := range []string{"// @ac AC-01\n", "// @ac \n", "// @ac AC-1\n", "// @spec a\n", "// @ac \r\n"} {
		for _, removal := range []bool{false, true} {
			direction := "added"
			if removal {
				direction = "removed"
			}
			cases = append(cases, pushGrammarFixture{name: direction + "-" + string(rune('a'+i)), line: line, removal: removal, impl: grammarSemanticImpl})
		}
	}
	for i, line := range []string{"prefix // @ac AC-01\n", "//\f@ac AC-01\n", "// @ac\fAC-01\n", "// @ac\r\n", "a/AC-01\n"} {
		cases = append(cases, pushGrammarFixture{name: "rejected-" + string(rune('a'+i)), line: line, impl: grammarSemanticImpl, exit: 1})
	}
	cases = append(cases, pushGrammarFixture{name: "documentation", line: "// @ac AC-1\n", docs: true, impl: grammarSemanticImpl}, pushGrammarFixture{name: "semantic-no-delta", impl: grammarSemanticImpl, exit: 1}, pushGrammarFixture{name: "test-only", impl: grammarBaseImpl}, pushGrammarFixture{name: "formatting-plus-test", impl: "package fixture\n\nfunc Value() int {return 1}\n"})
	return cases
}

func (tc pushGrammarFixture) commits(t *testing.T) (dir, base, head, path string) {
	t.Helper()
	const ordinary = "package fixture\n\n// ordinary test text\n"
	dir = setupBareGitRepo(t)
	runGitInDir(t, dir, "config", "core.autocrlf", "false")
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0755); err != nil {
		t.Fatal(err)
	}
	before := ordinary
	after := ordinary + tc.line
	if tc.line == "" {
		after = ordinary + "// changed ordinary text\n"
	}
	if tc.removal {
		before, after = after, before
	}
	path = "evidence_test.go"
	if tc.docs {
		path = "docs/notes.md"
	}
	base = commitC37(t, dir, "base", map[string]string{"impl.go": grammarBaseImpl, path: before})
	head = commitC37(t, dir, "head", map[string]string{"impl.go": tc.impl, path: after})
	// Read committed bytes back, independently checking that Git retained CRLF,
	// form feeds, and trailing annotation spaces exactly as supplied.
	for _, v := range []struct{ sha, body string }{{base, before}, {head, after}} {
		cmd := exec.Command("git", "show", v.sha+":"+path)
		cmd.Dir = dir
		got, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != v.body {
			t.Fatalf("committed bytes = %q, want %q", got, v.body)
		}
	}
	return dir, base, head, path
}

// @ac AC-79
func TestPrePushAnnotationGrammarCommittedRanges(t *testing.T) {
	for _, tc := range pushGrammarFixtures() {
		t.Run("spec-manifest/AC-79/"+tc.name, func(t *testing.T) {
			dir, base, head, _ := tc.commits(t)
			stdin := pushLine(head, base)
			check := func(t *testing.T, out string, code int) {
				t.Helper()
				if code != tc.exit {
					t.Errorf("exit = %d, want %d; output: %s", code, tc.exit, out)
				}
				if tc.exit == 1 && (!strings.Contains(out, "push blocked") || !strings.Contains(out, "impl.go")) {
					t.Errorf("missing blocked diagnostic: %s", out)
				}
			}
			t.Run("hidden-command", func(t *testing.T) { out, code := runCLIWithStdin(t, dir, stdin, "pre-push-check"); check(t, out, code) })
			out, code := runCLIWithStdin(t, dir, "", "init", "--install-hook")
			if code != 0 {
				t.Fatalf("install hook exit %d: %s", code, out)
			}
			shim := t.TempDir()
			binary, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(binary, filepath.Join(shim, "specter")); err != nil {
				t.Fatal(err)
			}
			t.Run("installed-hook", func(t *testing.T) {
				cmd := exec.Command("sh", filepath.Join(dir, ".git", "hooks", "pre-push"), "origin", "unused")
				cmd.Dir = dir
				cmd.Stdin = strings.NewReader(stdin)
				cmd.Env = append(os.Environ(), "SPECTER_TEST=1", "PATH="+shim+string(os.PathListSeparator)+os.Getenv("PATH"))
				output, err := cmd.CombinedOutput()
				exit := 0
				if e, ok := err.(*exec.ExitError); ok {
					exit = e.ExitCode()
				} else if err != nil {
					t.Fatal(err)
				}
				check(t, string(output), exit)
			})
		})
	}
}
