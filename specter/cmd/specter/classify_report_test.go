// @spec spec-classify
package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/manifest"
)

var classifyBucketNames = []string{"test", "spec", "doc", "implementation", "other"}

type classifyBucket struct {
	Count *int     `json:"count"`
	Files []string `json:"files"`
}

type classifyFailure struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type classifyReport struct {
	Buckets    map[string]classifyBucket `json:"buckets"`
	Formatting []string                  `json:"formatting_only"`
	Forbidden  []string                  `json:"forbidden_buckets"`
	Failures   []classifyFailure         `json:"compare_failures"`
}

// Bucket headings carry a count. Keep each path line whole, including spaces.
var classifyBucketHeading = regexp.MustCompile(`(?i)^(test|spec|doc|implementation|other)\b[\s:=(\[]*([0-9]+)[\s:)\]]*$`)

// Separate the label from the items without depending on its case or punctuation.
var classifyListHeading = regexp.MustCompile(`(?i)^(formatting[-_ ]only|forbidden[-_ ]buckets|compare[-_ ]failures)\b[\s:=]*(.*)$`)
var classifyListCount = regexp.MustCompile(`^[(\[]?[0-9]+[)\]]?:?$`)

func decodeClassifyText(t *testing.T, stdout string) classifyReport {
	t.Helper()
	r := classifyReport{Buckets: make(map[string]classifyBucket)}
	var section string
	var order []string
	for raw := range strings.SplitSeq(stdout, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if m := classifyBucketHeading.FindStringSubmatch(line); m != nil {
			section = strings.ToLower(m[1])
			count, err := strconv.Atoi(m[2])
			if err != nil {
				t.Fatal(err)
			}
			order = append(order, section)
			r.Buckets[section] = classifyBucket{Count: &count, Files: []string{}}
			continue
		}
		if m := classifyListHeading.FindStringSubmatch(line); m != nil {
			section = strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(m[1]))
			if section == "formatting_only" && r.Formatting == nil {
				r.Formatting = []string{}
			}
			line = strings.TrimSpace(m[2])
			if line == "" || line == "[]" || classifyListCount.MatchString(line) {
				continue
			}
		}
		item := strings.TrimPrefix(line, "- ")
		switch section {
		case "formatting_only":
			r.Formatting = append(r.Formatting, item)
		case "forbidden_buckets":
			names := strings.Fields(strings.ReplaceAll(item, ",", " "))
			r.Forbidden = append(r.Forbidden, names...)
		case "compare_failures":
			path, reason, ok := strings.Cut(item, ":")
			if !ok {
				path, reason, _ = strings.Cut(item, " ")
			}
			path = strings.TrimSpace(path)
			r.Failures = append(r.Failures, classifyFailure{path, strings.TrimSpace(reason)})
		default:
			row, ok := r.Buckets[section]
			if !ok {
				t.Fatalf("unexpected text outside a section: %q", line)
			}
			row.Files = append(row.Files, item)
			r.Buckets[section] = row
		}
	}
	if !slices.Equal(order, classifyBucketNames) {
		t.Fatalf("text bucket order = %v, want %v\n%s", order, classifyBucketNames, stdout)
	}
	return r
}

func readClassifyReport(t *testing.T, dir, rev, selector, format string, wantCode int) (classifyReport, string) {
	t.Helper()
	args := []string{"classify", rev}
	if selector != "" {
		args = append(args, "--forbid", selector)
	}
	if format == "json" {
		args = append(args, "--json")
	}
	stdout, stderr, code := runCLISplit(t, dir, args...)
	if code != wantCode {
		t.Fatalf("%v exit = %d, want %d\n%s%s", args, code, wantCode, stdout, stderr)
	}
	if format == "text" {
		return decodeClassifyText(t, stdout), stdout
	}
	var r classifyReport
	if err := json.Unmarshal([]byte(stdout), &r); err != nil {
		t.Fatalf("classify JSON: %v\n%s", err, stdout)
	}
	if r.Forbidden == nil || r.Failures == nil {
		t.Fatalf("missing or null forbidden_buckets or compare_failures: %s", stdout)
	}
	return r, stdout
}

func (r classifyReport) check(t *testing.T, buckets map[string][]string, formatting, forbidden []string, failures map[string]string) {
	t.Helper()
	if len(r.Buckets) != len(classifyBucketNames) {
		t.Errorf("got %d buckets, want %d", len(r.Buckets), len(classifyBucketNames))
	}
	for _, name := range classifyBucketNames {
		row := r.Buckets[name]
		if row.Count == nil || row.Files == nil {
			t.Errorf("%s: missing count or files", name)
			continue
		}
		if *row.Count != len(row.Files) || !slices.Equal(row.Files, buckets[name]) {
			t.Errorf("%s: count %d, files %q, want %d, %q", name, *row.Count, row.Files, len(buckets[name]), buckets[name])
		}
	}
	if r.Formatting == nil || !slices.Equal(r.Formatting, formatting) {
		t.Errorf("formatting_only = %#v, want list %q", r.Formatting, formatting)
	}
	if !slices.Equal(r.Forbidden, forbidden) {
		t.Errorf("forbidden_buckets = %q, want %q", r.Forbidden, forbidden)
	}
	if len(r.Failures) != len(failures) {
		t.Errorf("compare_failures = %v, want %v", r.Failures, failures)
	}
	for i, f := range r.Failures {
		reason, ok := failures[f.Path]
		if !ok || strings.TrimSpace(f.Reason) == "" || !strings.Contains(f.Reason, reason) {
			t.Errorf("unexpected failure for %q: %q (want %v)", f.Path, f.Reason, failures)
		}
		if i > 0 && r.Failures[i-1].Path >= f.Path {
			t.Errorf("failure paths repeat or are out of order: %v", r.Failures)
		}
	}
}

func assertClassifyReport(t *testing.T, dir, rev, selector string, wantCode int, buckets map[string][]string, formatting, forbidden []string, failures map[string]string) {
	t.Helper()
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			r, _ := readClassifyReport(t, dir, rev, selector, format, wantCode)
			r.check(t, buckets, formatting, forbidden, failures)
		})
	}
}

func classifyMixed(t *testing.T, dir string) (base, head string) {
	t.Helper()
	env := hermeticGitEnv(t)
	mustGit(t, dir, env, "init", "-q")
	writeRawFile(t, dir, "fmt.go", "package p\nvar X=1\n")
	mustGit(t, dir, env, "add", "--", "fmt.go")
	mustGit(t, dir, env, "commit", "-qm", "base")
	base = mustGit(t, dir, env, "rev-parse", "HEAD")
	for name, body := range map[string]string{
		"fmt.go": "package p\nvar X = 1\n", "z.go": "package p\n", "a.go": "package p\n",
		"test data_test.go": "package p\n", "README.md": "doc\n", "p.spec.yaml": "spec: {}\n", "other.bin": "\x00",
	} {
		writeRawFile(t, dir, name, body)
		mustGit(t, dir, env, "add", "--", name)
	}
	mustGit(t, dir, env, "commit", "-qm", "mixed changes")
	return base, mustGit(t, dir, env, "rev-parse", "HEAD")
}

func classifyDiverged(t *testing.T, dir string) (left, right string) {
	t.Helper()
	env := hermeticGitEnv(t)
	mustGit(t, dir, env, "init", "-q")
	writeRawFile(t, dir, "k.go", "package p\n")
	writeRawFile(t, dir, "flag.go", "package p\nvar Flag bool\n")
	mustGit(t, dir, env, "add", "k.go", "flag.go")
	mustGit(t, dir, env, "commit", "-qm", "ancestor")
	writeRawFile(t, dir, "left.md", "left\n")
	mustGit(t, dir, env, "add", "left.md")
	mustGit(t, dir, env, "commit", "-qm", "left")
	left = mustGit(t, dir, env, "rev-parse", "HEAD")
	mustGit(t, dir, env, "checkout", "-q", "--detach", "HEAD^")
	mustGit(t, dir, env, "mv", "k.go", "k_test.go")
	mustGit(t, dir, env, "rm", "flag.go")
	writeRawFile(t, dir, "right.md", "right\n")
	mustGit(t, dir, env, "add", "right.md")
	mustGit(t, dir, env, "commit", "-qm", "right")
	right = mustGit(t, dir, env, "rev-parse", "HEAD")
	writeRawFile(t, dir, "staged.md", "staged\n")
	mustGit(t, dir, env, "add", "staged.md")
	writeRawFile(t, dir, "k_test.go", "package p\nvar Dirty = true\n")
	return left, right
}

var classifyDivergedBuckets = map[string][]string{
	"test": {"k_test.go"}, "doc": {"left.md", "right.md"}, "implementation": {"flag.go", "k.go"},
}

var classifyMixedBuckets = map[string][]string{
	"test": {"test data_test.go"}, "spec": {"p.spec.yaml"}, "doc": {"README.md"},
	"implementation": {"a.go", "z.go"}, "other": {"other.bin"},
}

// @ac AC-01
func TestClassifyCommittedTrees(t *testing.T) {
	t.Run("spec-classify/AC-01", func(t *testing.T) {
		dir := t.TempDir()
		left, right := classifyDiverged(t, dir)
		t.Run("diverged", func(t *testing.T) {
			assertClassifyReport(t, dir, left+".."+right, "", 0, classifyDivergedBuckets, nil, nil, nil)
		})
		t.Run("empty", func(t *testing.T) {
			assertClassifyReport(t, dir, right+".."+right, "", 0, nil, nil, nil, nil)
		})
	})
}

// @ac AC-03
func TestClassifyMixedReports(t *testing.T) {
	t.Run("spec-classify/AC-03", func(t *testing.T) {
		dir := t.TempDir()
		base, head := classifyMixed(t, dir)
		writeRawFile(t, dir, ".git/order", "z.go\na.go\n")
		runGitInDir(t, dir, "config", "diff.orderFile", ".git/order")
		for _, tc := range []struct {
			name, selector string
			code           int
			forbidden      []string
		}{
			{"omitted", "", 0, nil},
			{"repeated", "implementation,test,implementation", 11, []string{"test", "implementation"}},
			{"other", "other", 11, []string{"other"}},
		} {
			for _, format := range []string{"text", "json"} {
				t.Run(tc.name+"/"+format, func(t *testing.T) {
					var first string
					for i := range 20 {
						r, stdout := readClassifyReport(t, dir, base+".."+head, tc.selector, format, tc.code)
						if i == 0 {
							r.check(t, classifyMixedBuckets, []string{"fmt.go"}, tc.forbidden, nil)
							first = stdout
						} else if stdout != first {
							t.Fatalf("run %d stdout differs from run 1:\n%q\nwant %q", i+1, stdout, first)
						}
					}
				})
			}
		}
	})
}

// Discover each new list by what the shared classifier put in it. The
// contract specifies which files it holds, independent of its Go field name.
func classifySummaryFields(t *testing.T) (other, formatting int) {
	t.Helper()
	probe := manifest.SummarizePushDiff([]manifest.FileChange{
		{Path: "sentinel.bin", Status: 'A'},
		{Path: "sentinel.go", Status: 'M', Base: []byte("package p\nvar X=1\n"), Head: []byte("package p\nvar X = 1\n")},
	}, "")
	v := reflect.ValueOf(probe)
	find := func(path string) int {
		t.Helper()
		var matches []int
		for i := 0; i < v.NumField(); i++ {
			if !v.Type().Field(i).IsExported() {
				continue
			}
			files, ok := v.Field(i).Interface().([]string)
			if ok && slices.Equal(files, []string{path}) {
				matches = append(matches, i)
			}
		}
		if len(matches) != 1 {
			t.Errorf("SummarizePushDiff: got %d lists containing exactly %q, want one", len(matches), path)
			return -1
		}
		return matches[0]
	}
	return find("sentinel.bin"), find("sentinel.go")
}

// @ac AC-07
func TestClassifyPathAccounting(t *testing.T) {
	t.Run("spec-classify/AC-07", func(t *testing.T) {
		dir, mixed := t.TempDir(), t.TempDir()
		left, right := classifyDiverged(t, dir)
		base, head := classifyMixed(t, mixed)
		otherField, formattingField := classifySummaryFields(t)
		for _, tc := range []struct {
			name, dir, base, head string
			count                 int
			buckets               map[string][]string
			formatting            []string
		}{
			{"diverged", dir, left, right, 5, classifyDivergedBuckets, nil},
			{"empty", dir, right, right, 0, nil, nil},
			{"mixed", mixed, base, head, 7, classifyMixedBuckets, []string{"fmt.go"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out := independentRangePaths(t, tc.dir, tc.base, tc.head)
				var oracle []string
				if out != "" {
					oracle = strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
				}
				if len(oracle) != tc.count {
					t.Fatalf("git listed %d paths, want %d: %q", len(oracle), tc.count, oracle)
				}
				slices.Sort(oracle)
				checkPaths := func(t *testing.T, paths []string) {
					t.Helper()
					slices.Sort(paths)
					if !slices.Equal(paths, oracle) {
						t.Errorf("paths = %q, git listed %q", paths, oracle)
					}
				}
				t.Run("summary", func(t *testing.T) {
					t.Chdir(tc.dir)
					changes, err := gitDiffChanges(tc.base, tc.head)
					if err != nil {
						t.Fatal(err)
					}
					s := manifest.SummarizePushDiff(changes, "")
					// A missing probe field contributes no paths on the pre-feature base.
					list := func(index int) []string {
						if index < 0 {
							return nil
						}
						return reflect.ValueOf(s).Field(index).Interface().([]string)
					}
					rows := map[string][]string{
						"test": s.TestFilesChanged, "spec": s.SpecFilesChanged, "doc": s.DocFilesChanged,
						"implementation": s.ImplFilesChanged, "other": list(otherField),
					}
					formatting := list(formattingField)
					if !slices.Equal(formatting, tc.formatting) {
						t.Errorf("summary formatting_only = %q, want %q", formatting, tc.formatting)
					}
					paths := slices.Clone(formatting)
					for name, files := range rows {
						slices.Sort(files)
						if !slices.Equal(files, tc.buckets[name]) {
							t.Errorf("summary %s = %q, want %q", name, files, tc.buckets[name])
						}
						paths = append(paths, files...)
					}
					checkPaths(t, paths)
				})
				for _, format := range []string{"text", "json"} {
					t.Run(format, func(t *testing.T) {
						r, _ := readClassifyReport(t, tc.dir, tc.base+".."+tc.head, "", format, 0)
						r.check(t, tc.buckets, tc.formatting, nil, nil)
						paths := slices.Clone(r.Formatting)
						for _, row := range r.Buckets {
							paths = append(paths, row.Files...)
						}
						checkPaths(t, paths)
					})
				}
			})
		}
	})
}

func independentRangePaths(t *testing.T, dir, base, head string) string {
	t.Helper()
	return mustGit(t, dir, hermeticGitEnv(t), "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--no-relative", "--ignore-submodules=none", "--no-renames", "--name-only", "-z", base, head, "--")
}

// @ac AC-07
func TestClassifyCommittedSubmodule(t *testing.T) {
	t.Run("spec-classify/AC-07", func(t *testing.T) {
		source := setupBareGitRepo(t)
		first := runGitInDir(t, source, "rev-parse", "HEAD")
		second := commitC37(t, source, "change component", map[string]string{"README.md": "new component version"})
		dir := setupBareGitRepo(t)
		runGitInDir(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", source, "component")
		component := filepath.Join(dir, "component")
		runGitInDir(t, component, "checkout", "-q", first)
		runGitInDir(t, dir, "add", "component")
		runGitInDir(t, dir, "commit", "-qm", "first pointer")
		base := runGitInDir(t, dir, "rev-parse", "HEAD")
		runGitInDir(t, component, "checkout", "-q", second)
		runGitInDir(t, dir, "add", "component")
		runGitInDir(t, dir, "commit", "-qm", "second pointer")
		head := runGitInDir(t, dir, "rev-parse", "HEAD")
		if status := runGitInDir(t, dir, "status", "--porcelain"); status != "" {
			t.Fatalf("expected clean checkout, got %q", status)
		}
		for _, stage := range []string{"clean", "working", "staged"} {
			t.Run(stage, func(t *testing.T) {
				if stage != "clean" {
					runGitInDir(t, dir, "config", "--file", ".gitmodules", "submodule.component.ignore", "all")
				}
				if stage == "staged" {
					runGitInDir(t, dir, "add", ".gitmodules")
				}
				if got := independentRangePaths(t, dir, base, head); got != "component\x00" {
					t.Fatalf("independent Git listing = %q", got)
				}
				assertClassifyReport(t, dir, base+".."+head, "other", 11, map[string][]string{"other": {"component"}}, nil, []string{"other"}, nil)
			})
		}
	})
}
