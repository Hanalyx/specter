// @spec spec-manifest
package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/coverage"
)

type walkFixture struct {
	dir, path, cause string
}

// Each command runs against the same spec, annotation and permission fixtures.
func newWalkFixture(t *testing.T, scenario string, manifestGlob bool) walkFixture {
	t.Helper()
	f := walkFixture{dir: t.TempDir()}
	settings := "system:\n  name: sample\nsettings:\n  specs_dir: specs\n  strictness: annotation\n"
	if strings.Contains(scenario, "excluded") {
		settings += "  exclude: [private]\n"
	}
	if manifestGlob {
		settings += "  tests_glob: ['**/*_test.go']\n"
	}
	writeManifest(t, f.dir, settings)
	spec := func(id string) string {
		return strings.Replace(minimalValidSpec(id, 2, "AC-01"), "status: draft", "status: approved", 1)
	}
	const sampleTest = "// @spec sample\npackage sample\nimport \"testing\"\n// @ac AC-01\nfunc TestSample(t *testing.T) {}\n"
	if scenario == "missing" {
		return f
	}
	if scenario != "empty" && scenario != "root" {
		writeSpec(t, f.dir, "a.spec.yaml", spec("sample"))
		writeRawFile(t, f.dir, "sample_test.go", sampleTest)
	}
	switch scenario {
	case "empty":
		if err := os.Mkdir(filepath.Join(f.dir, "specs"), 0755); err != nil {
			t.Fatal(err)
		}
		return f
	case "root":
		writeSpec(t, f.dir, "hidden.spec.yaml", spec("hidden"))
		f.path = "specs"
	case "child", "spec-excluded":
		writeRawFile(t, f.dir, "specs/private/hidden.spec.yaml", spec("hidden"))
		f.path = filepath.Join("specs", "private")
	case "test-child", "test-excluded", "readable-excluded":
		writeRawFile(t, f.dir, "tests/private/hidden_test.go", sampleTest)
		if scenario == "readable-excluded" {
			return f
		}
		f.path = filepath.Join("tests", "private")
	default:
		t.Fatalf("unknown discovery fixture %q", scenario)
	}
	dir := filepath.Join(f.dir, f.path)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, info.Mode().Perm()); err != nil {
			t.Errorf("restore %s: %v", dir, err)
		}
	})
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	_, err = os.ReadDir(dir)
	if err == nil {
		t.Skipf("%s remains readable after chmod 000", dir)
	}
	var pathErr *fs.PathError
	if !errors.Is(err, fs.ErrPermission) || !errors.As(err, &pathErr) {
		t.Fatalf("permission probe for %s: %v", dir, err)
	}
	f.cause = pathErr.Err.Error()
	return f
}

func (f walkFixture) requireDiagnostic(t *testing.T, message string) {
	t.Helper()
	if !strings.Contains(filepath.ToSlash(message), filepath.ToSlash(f.path)) ||
		!strings.Contains(strings.ToLower(message), strings.ToLower(f.cause)) {
		t.Errorf("want %q and OS error %q in %q", f.path, f.cause, message)
	}
}

type walkOutput struct {
	stdout, stderr string
	json           bool
}

func (f walkFixture) runFormats(t *testing.T, wantExit int, args []string, verify func(*testing.T, walkOutput)) {
	t.Helper()
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			command := slices.Clone(args)
			if format == "json" {
				command = append(command, "--json")
			}
			stdout, stderr, code := runCLISplit(t, f.dir, command...)
			if code != wantExit {
				t.Errorf("%v exit %d, want %d; stdout %q, stderr %q", command, code, wantExit, stdout, stderr)
			}
			if wantExit == 78 {
				f.requireDiagnostic(t, stderr)
			}
			verify(t, walkOutput{stdout: stdout, stderr: stderr, json: format == "json"})
		})
	}
}

func readWalkDocument[T any](t *testing.T, stdout string) T {
	t.Helper()
	var result T
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON document: %v\n%s", err, stdout)
	}
	return result
}

// Manifest discovery is observable through the spec IDs and source files carried
// by coverage. This exercises the settings through the same loader as the CLI.
// @ac AC-84
func TestDiscoveryManifestSpecs(t *testing.T) {
	t.Run("spec-manifest/AC-84/spec set", func(t *testing.T) {
		for _, scenario := range []string{"root", "child", "empty", "missing", "spec-excluded"} {
			t.Run(scenario, func(t *testing.T) {
				f := newWalkFixture(t, scenario, false)
				stdout, stderr, code := runCLISplit(t, f.dir, "coverage", "--json")
				report := readWalkDocument[coverage.CoverageReport](t, stdout)
				if scenario == "root" || scenario == "child" {
					f.requireDiagnostic(t, stderr)
					if code != 78 || len(report.Entries) != 0 {
						t.Fatalf("incomplete walk: exit %d, entries %+v", code, report.Entries)
					}
					return
				}
				if code != 0 || report.StopReason != nil {
					t.Fatalf("completed walk: exit %d, stop reason %+v", code, report.StopReason)
				}
				var ids []string
				for _, entry := range report.Entries {
					ids = append(ids, entry.SpecID)
				}
				var want []string
				if scenario == "spec-excluded" {
					want = []string{"sample"}
				}
				if !slices.Equal(ids, want) {
					t.Errorf("spec IDs %v, want %v", ids, want)
				}
			})
		}
	})
}

// @ac AC-85
func TestDiscoveryManifestTests(t *testing.T) {
	t.Run("spec-manifest/AC-85/test file matches", func(t *testing.T) {
		for _, mode := range []string{"default", "glob"} {
			for _, scenario := range []string{"test-child", "test-excluded", "readable-excluded"} {
				t.Run(mode+"/"+scenario, func(t *testing.T) {
					f := newWalkFixture(t, scenario, mode == "glob")
					stdout, stderr, code := runCLISplit(t, f.dir, "coverage", "--json")
					report := readWalkDocument[coverage.CoverageReport](t, stdout)
					if scenario == "test-child" {
						f.requireDiagnostic(t, stderr)
						if code != 78 || len(report.Entries) != 0 {
							t.Fatalf("incomplete test walk: exit %d, entries %+v", code, report.Entries)
						}
						return
					}
					if code != 0 || len(report.Entries) != 1 || report.Entries[0].SpecID != "sample" {
						t.Fatalf("completed test walk: exit %d, entries %+v", code, report.Entries)
					}
					want := []string{"sample_test.go"}
					if mode == "glob" && scenario == "readable-excluded" {
						want = append(want, "tests/private/hidden_test.go")
					}
					var files []string
					for _, file := range report.Entries[0].TestFiles {
						files = append(files, filepath.ToSlash(file))
					}
					slices.Sort(files)
					if !slices.Equal(files, want) {
						t.Errorf("matched files %v, want %v", files, want)
					}
				})
			}
		}
	})
}
