// @spec spec-classify
package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Fresh fixture repos keep their objects loose. Removing just the named
// object leaves both commits resolvable.
func removeClassifyObject(t *testing.T, dir, revision string) {
	t.Helper()
	id := runGitInDir(t, dir, "rev-parse", revision)
	if err := os.Remove(filepath.Join(dir, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
}

const classifyBrokenGo = "package p\nfunc (\n"

// @ac AC-05
func TestClassifyCompareFailures(t *testing.T) {
	t.Run("spec-classify/AC-05", func(t *testing.T) {
		buckets := map[string][]string{"doc": {"note.md"}, "implementation": {"impl.go"}}
		for _, tc := range []struct {
			name, headGo, reason string
		}{
			{"unreadable base", c37ExecChange, "read"},
			{"unparseable head", classifyBrokenGo, "parse"},
			{"readable control", c37ExecChange, ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir, base := setupC37Repo(t)
				head := commitC37(t, dir, "change code and add note", map[string]string{"impl.go": tc.headGo, "note.md": "note\n"})
				rev := base + ".." + head
				if tc.reason == "" {
					assertClassifyReport(t, dir, rev, "doc", 11, buckets, nil, []string{"doc"}, nil)
					return
				}
				if tc.name == "unreadable base" {
					removeClassifyObject(t, dir, base+":impl.go")
				}
				failures := map[string]string{"impl.go": tc.reason}
				t.Run("no selector", func(t *testing.T) {
					assertClassifyReport(t, dir, rev, "", 12, buckets, nil, nil, failures)
				})
				t.Run("forbid doc", func(t *testing.T) {
					assertClassifyReport(t, dir, rev, "doc", 12, buckets, nil, []string{"doc"}, failures)
				})
			})
		}
	})
}

// An unknown selector and a Cobra dispatch error can both say "unknown" and exit 1.
func classifyDispatchError(output string) bool {
	return strings.Contains(output, `unknown command "classify"`) || strings.Contains(output, "unknown flag:")
}

func assertClassifyRefusal(t *testing.T, dir, kind, cause string, args ...string) {
	t.Helper()
	checkClassifyRefusal(t, dir, kind, []string{cause}, args...)
}

func checkClassifyRefusal(t *testing.T, dir, kind string, causes []string, args ...string) {
	t.Helper()
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			flags := append([]string{"classify"}, args...)
			if format == "json" {
				flags = append(flags, "--json")
			}
			out, stderr, code := runCLISplit(t, dir, flags...)
			if code != 1 || classifyDispatchError(stderr) {
				t.Fatalf("want classify refusal at exit 1, got %d: %s", code, stderr)
			}
			for _, cause := range causes {
				if !strings.Contains(stderr, cause) {
					t.Errorf("stderr = %q, want cause %q", stderr, cause)
				}
			}
			if format == "text" {
				suffixEqual(t, "text stdout", out, "")
				return
			}
			assertClassifyStop(t, out, kind, causes...)
		})
	}
}

func assertClassifyStop(t *testing.T, out, kind string, causes ...string) {
	t.Helper()
	doc := evidenceDoc(t, out)
	contributionFields(t, doc, `{"entries":[],"summary":{"total_specs":0,"fully_covered":0,"partially_covered":0,"uncovered":0,"passing":0,"failing":0},"spec_candidates_count":0}`)
	reason := contributionObject(t, doc, "stop_reason")
	rowFields(t, reason, map[string]any{"kind": kind})
	message, _ := reason["message"].(string)
	for _, cause := range causes {
		if !strings.Contains(message, cause) {
			t.Errorf("stop_reason.message = %q, want cause %q", message, cause)
		}
	}
	for _, key := range []string{"buckets", "formatting_only", "forbidden_buckets", "compare_failures"} {
		if _, present := doc[key]; present {
			t.Errorf("refusal contains report field %s", key)
		}
	}
}

func rawPathRange(t *testing.T) (dir, base, head string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("this fixture creates Linux filenames with raw FE and FF bytes")
	}
	dir = setupBareGitRepo(t)
	base = runGitInDir(t, dir, "rev-parse", "HEAD")
	head = commitC37(t, dir, "two raw paths", map[string]string{"item-\xfe.bin": "one", "item-\xff.bin": "two"})
	return dir, base, head
}

// @ac AC-06
func TestClassifyFlagParseErrors(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name  string
		flags []string
		json  bool
	}{
		{"JSON first", []string{"--json", "--bad-option"}, true},
		{"JSON last", []string{"--bad-option", "--json"}, true},
		{"text", []string{"--bad-option"}, false},
		{"after terminator", []string{"--bad-option", "--", "--json"}, false},
		{"forbid value", []string{"--bad-option", "--forbid", "--json"}, false},
		{"terminator as forbid value", []string{"--bad-option", "--forbid", "--", "--json"}, true},
		{"explicit false", []string{"--json", "--bad-option", "--json=false"}, false},
	} {
		t.Run("spec-classify/AC-06/flag parse/"+tc.name, func(t *testing.T) {
			args := append([]string{"classify", "A..B"}, tc.flags...)
			out, stderr, code := runCLISplit(t, dir, args...)
			if code != 1 || !strings.Contains(stderr, "--bad-option") {
				t.Fatalf("exit %d, stderr %q; want exit 1 naming --bad-option", code, stderr)
			}
			if tc.json {
				assertClassifyStop(t, out, "invalid_flag", "--bad-option")
			} else if out != "" {
				t.Errorf("text stdout = %q, want empty", out)
			}
		})
	}
}

// @ac AC-06
func TestClassifyRefusals(t *testing.T) {
	t.Run("spec-classify/AC-06", func(t *testing.T) {
		dir, base := setupC37Repo(t)
		head := commitC37(t, dir, "change code", map[string]string{"impl.go": c37ExecChange})
		runGitInDir(t, dir, "tag", "A", base)
		runGitInDir(t, dir, "tag", "B", head)
		runGitInDir(t, dir, "tag", "C", head)
		for _, tc := range []struct {
			name, cause string
			args        []string
		}{
			{"no range", "range", nil},
			{"two ranges", "range", []string{"A..B", "B..C"}},
			{"three dots", "A...B", []string{"A...B"}},
			{"omitted base", "..B", []string{"..B"}},
			{"omitted head", "A..", []string{"A.."}},
			{"three endpoints", "A..B..C", []string{"A..B..C"}},
			{"unknown selector", "unknown", []string{"A..B", "--forbid", "unknown"}},
			{"report-only selector", "formatting_only", []string{"A..B", "--forbid", "formatting_only"}},
			{"empty selector in list", "test,,doc", []string{"A..B", "--forbid", "test,,doc"}},
			{"empty forbid", "forbid", []string{"A..B", "--forbid="}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				assertClassifyRefusal(t, dir, "invalid_flag", tc.cause, tc.args...)
			})
		}
		t.Run("missing base", func(t *testing.T) {
			assertClassifyRefusal(t, dir, "unmet_precondition", "missing-base", "missing-base..B")
		})
		t.Run("missing head", func(t *testing.T) {
			assertClassifyRefusal(t, dir, "unmet_precondition", "missing-head", "A..missing-head")
		})
		t.Run("empty range control", func(t *testing.T) {
			assertClassifyReport(t, dir, "A..A", "implementation", 0, nil, nil, nil, nil)
		})
		for _, format := range []string{"text", "json"} {
			t.Run("subject endpoints/"+format, func(t *testing.T) {
				report, byID := readClassifyReport(t, dir, base+".."+head, "", format, 0)
				report.check(t, map[string][]string{"implementation": {"impl.go"}}, nil, nil, nil)
				_, bySubject := readClassifyReport(t, dir, ":/base..:/change code", "", format, 0)
				if bySubject != byID {
					t.Errorf("subject report = %q, full ID report = %q", bySubject, byID)
				}
			})
		}
		t.Run("non-UTF-8 paths", func(t *testing.T) {
			dir, base, head := rawPathRange(t)
			if out, code := runCLIWithStdin(t, dir, pushLine(head, base), "pre-push-check"); code != 0 {
				t.Fatalf("hook blocked an other-only change: %d: %s", code, out)
			}
			checkClassifyRefusal(t, dir, "unmet_precondition", []string{`item-\xfe.bin`, `item-\xff.bin`}, base+".."+head, "--forbid", "other")
		})
		t.Run("cannot list changed files", func(t *testing.T) {
			removeClassifyObject(t, dir, base+"^{tree}")
			assertClassifyRefusal(t, dir, "unmet_precondition", base+".."+head, base+".."+head)
		})
	})
}
