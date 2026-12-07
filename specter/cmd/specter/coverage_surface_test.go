// @spec spec-coverage
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const surfaceBaselineDir = "../../testdata/coverage-mode-baseline"
const parcelSpecPath = "specs/parcel.spec.yaml"
const resultsPath = ".specter-results.json"
const needResults = "strictness \"threshold\" requires .specter-results.json — run 'specter ingest' first"
const flagRemedy = needResults + ", or use --strictness annotation for structural coverage"

func surfaceRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func surfaceRemove(t *testing.T, dir, path string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, path)); err != nil {
		t.Fatal(err)
	}
}

func surfaceWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, p := range []string{"specter.yaml", parcelSpecPath, "parcel_test.go", resultsPath} {
		writeRawFile(t, dir, p, surfaceRead(t, filepath.Join(surfaceBaselineDir, "fixture", p+".in")))
	}
	return dir
}

func surfaceResults(t *testing.T, dir string, statuses ...string) {
	t.Helper()
	var rows []map[string]any
	for i, status := range statuses {
		if status != "" {
			rows = append(rows, map[string]any{"spec_id": "parcel", "ac_id": fmt.Sprintf("AC-%02d", i+1), "status": status, "passed": status == "passed"})
		}
	}
	b, err := json.Marshal(map[string]any{"results": rows})
	if err != nil {
		t.Fatal(err)
	}
	writeRawFile(t, dir, resultsPath, string(b))
}

func surfaceRun(t *testing.T, dir string, exit int, args ...string) string {
	t.Helper()
	out, err, code := runCLISplit(t, dir, args...)
	if code != exit {
		t.Errorf("%s exit %d, want %d\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), code, exit, out, err)
	}
	return out
}

func oneLine(t *testing.T, out, want string) {
	t.Helper()
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if line == want {
			count++
		}
	}
	if count != 1 {
		t.Errorf("want exactly one line %q, got %d in:\n%s", want, count, out)
	}
}

var parcelRow = regexp.MustCompile(`(?m)^  (COVERED|UNCOVERED|NO TEST|NO RESULTS) +(AC-[0-9]+) +([^\n]*)$`)
var parcelPath = regexp.MustCompile(`[[:alnum:]_./-]+_test\.go`)

func checkCard(t *testing.T, out string, statuses []string, files [][]string) {
	t.Helper()
	rows := parcelRow.FindAllStringSubmatch(out, -1)
	if len(rows) != len(statuses) {
		t.Fatalf("want %d card rows, got:\n%s", len(statuses), out)
	}
	for i, row := range rows {
		wantID := fmt.Sprintf("AC-%02d", i+1)
		if row[2] != wantID || row[1] != statuses[i] {
			t.Errorf("card row %s %s, want %s %s", row[2], row[1], wantID, statuses[i])
		}
		if files != nil {
			if got := parcelPath.FindAllString(row[3], -1); !slices.Equal(got, files[i]) {
				t.Errorf("card %s files %v, want %v", wantID, got, files[i])
			}
		}
	}
}

func checkDetailFiles(t *testing.T, out string, want []string) {
	t.Helper()
	var files []string
	for _, line := range strings.Split(out, "\n") {
		p := strings.TrimSpace(line)
		if line == "    "+p && strings.HasSuffix(p, "_test.go") {
			files = append(files, p)
		}
	}
	if !slices.Equal(files, want) {
		t.Errorf("detail files %v, want %v:\n%s", files, want, out)
	}
}

func missingManifests(t *testing.T, run func(*testing.T, string, string)) {
	t.Helper()
	for _, name := range []string{"absent", "omitted", "threshold", "block"} {
		t.Run(name, func(t *testing.T) {
			dir := surfaceWorkspace(t)
			surfaceRemove(t, dir, resultsPath)
			p := "specter.yaml"
			hint := needResults + ", or set settings.strictness: annotation in specter.yaml for structural coverage"
			switch name {
			case "absent":
				surfaceRemove(t, dir, p)
			case "omitted", "block":
				text := surfaceRead(t, filepath.Join(dir, p))
				replace := ""
				if name == "block" {
					replace = "  annotation: {permissive: true}\n"
					hint = needResults
				}
				writeRawFile(t, dir, p, strings.Replace(text, "  strictness: threshold\n", replace, 1))
			}
			run(t, dir, hint)
		})
	}
}

func checkSyncPhase(t *testing.T, out string, pass bool, message string) {
	t.Helper()
	var doc struct {
		StoppedAt string `json:"stopped_at"`
		Phases    []struct {
			Phase   string
			Passed  *bool
			Message string
		}
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	stop := "coverage"
	if pass {
		stop = ""
	}
	if doc.StoppedAt != stop || len(doc.Phases) == 0 {
		t.Fatalf("unexpected sync phases:\n%s", out)
	}
	last := doc.Phases[len(doc.Phases)-1]
	if last.Phase != "coverage" || last.Passed == nil || *last.Passed != pass || last.Message != message {
		t.Errorf("unexpected coverage phase:\n%s", out)
	}
}

// @ac AC-95
func TestCoverageSurfaceAgreement(t *testing.T) {
	t.Run("spec-coverage/AC-95", func(t *testing.T) {
		for _, tc := range []struct {
			name, baseline string
			failed         int
		}{
			{"first-failed", "failed", 1}, {"second-failed", "failed", 2}, {"all-passed", "all-passed", 0}, {"annotation", "no-results-annotation", 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := surfaceWorkspace(t)
				labels := []string{"COVERED", "COVERED", "COVERED"}
				statuses := []string{"passed", "passed", "passed"}
				var uncovered []string
				exit, count, pct, number, verdict := 0, 3, "100%", 100.0, "PASS"
				msg := "1 spec(s) meet coverage thresholds"
				if tc.failed > 0 {
					labels[tc.failed-1] = "UNCOVERED"
					statuses[tc.failed-1] = "failed"
					uncovered = []string{fmt.Sprintf("AC-%02d", tc.failed)}
					exit, count, pct, number, verdict = 1, 2, "66%", 66.7, "FAIL"
					msg = "1 spec(s) below coverage threshold"
				}
				if tc.name == "annotation" {
					surfaceRemove(t, dir, resultsPath)
					p := "specter.yaml"
					writeRawFile(t, dir, p, strings.Replace(surfaceRead(t, filepath.Join(dir, p)), "strictness: threshold", "strictness: annotation", 1))
				} else {
					surfaceResults(t, dir, statuses...)
				}
				fraction := fmt.Sprintf("%d/3", count)
				t.Run("coverage", func(t *testing.T) {
					out := surfaceRun(t, dir, exit, "coverage")
					expected := surfaceRead(t, filepath.Join(surfaceBaselineDir, tc.baseline, "coverage.stdout"))
					if tc.failed == 2 {
						expected = strings.Replace(expected, "uncovered: AC-01", "uncovered: AC-02", 1)
					}
					if out != expected {
						t.Errorf("coverage stdout:\n%s\nwant:\n%s", out, expected)
					}
					out = surfaceRun(t, dir, exit, "coverage", "--json")
					var doc struct {
						Entries []struct {
							Pct       float64  `json:"coverage_pct"`
							Uncovered []string `json:"uncovered_acs"`
						}
					}
					if err := json.Unmarshal([]byte(out), &doc); err != nil {
						t.Fatal(err)
					}
					if len(doc.Entries) != 1 || doc.Entries[0].Pct != number || !slices.Equal(doc.Entries[0].Uncovered, uncovered) {
						t.Errorf("coverage JSON:\n%s", out)
					}
				})
				t.Run("sync", func(t *testing.T) {
					out := surfaceRun(t, dir, exit, "sync")
					if want := surfaceRead(t, filepath.Join(surfaceBaselineDir, tc.baseline, "sync.stdout")); out != want {
						t.Errorf("sync bytes %q, want %q", out, want)
					}
					checkSyncPhase(t, surfaceRun(t, dir, exit, "sync", "--json"), exit == 0, msg)
				})
				t.Run("explain", func(t *testing.T) {
					out := surfaceRun(t, dir, 0, "explain", "parcel")
					checkCard(t, out, labels, nil)
					oneLine(t, out, "  Tier: 2    Coverage: "+pct+" ("+fraction+" ACs)")
				})
				t.Run("doctor", func(t *testing.T) {
					out := surfaceRun(t, dir, exit, "doctor")
					// Only the absolute manifest location varies across workspaces.
					out = strings.Replace(out, "specter.yaml found at "+filepath.Join(dir, "specter.yaml"), "specter.yaml found at <manifest>", 1)
					oneLine(t, out, "  manifest     [PASS]  specter.yaml found at <manifest>")
					for _, line := range strings.Split(out, "\n") {
						if strings.HasPrefix(line, "  coverage ") {
							if !strings.Contains(line, "["+verdict+"]") || !strings.Contains(line, "("+fraction+" ACs covered)") {
								t.Errorf("doctor coverage line %q, want %s and %s", line, verdict, fraction)
							}
							return
						}
					}
					t.Fatal("missing doctor coverage line")
				})
				t.Run("watch", func(t *testing.T) {
					w := startSurfaceWatch(t, dir)
					w.expect(1, watchFraction(verdict, count))
					w.stop()
				})
			})
		}
	})
}

// @ac AC-96
func TestCoverageSurfaceAnnotationFiles(t *testing.T) {
	t.Run("spec-coverage/AC-96", func(t *testing.T) {
		dir := surfaceWorkspace(t)
		spec := surfaceRead(t, filepath.Join(dir, parcelSpecPath))
		before, _, ok := strings.Cut(spec, "    - id: AC-03")
		if !ok {
			t.Fatal("invalid fixture")
		}
		writeRawFile(t, dir, parcelSpecPath, before)
		surfaceRemove(t, dir, "parcel_test.go")
		writeAnnotatedTestFile(t, dir, "z_test.go", "parcel", []string{"AC-01", "AC-02"})
		writeAnnotatedTestFile(t, dir, "a_test.go", "parcel", []string{"AC-01", "AC-01"})
		surfaceResults(t, dir, "failed", "passed")
		files := [][]string{{"a_test.go", "z_test.go"}, {"z_test.go"}}
		checkCard(t, surfaceRun(t, dir, 0, "explain", "parcel"), []string{"UNCOVERED", "COVERED"}, files)
		for i, want := range files {
			detail := surfaceRun(t, dir, 0, "explain", fmt.Sprintf("parcel:AC-%02d", i+1))
			oneLine(t, detail, "  Status: "+[]string{"UNCOVERED", "COVERED"}[i])
			checkDetailFiles(t, detail, want)
		}
	})
}

// @ac AC-97
func TestCoverageSurfaceMissingResults(t *testing.T) {
	t.Run("spec-coverage/AC-97", func(t *testing.T) {
		missingManifests(t, func(t *testing.T, dir, hint string) {
			t.Run("coverage", func(t *testing.T) {
				for _, args := range [][]string{{"coverage"}, {"coverage", "--json"}} {
					out, stderr, code := runCLISplit(t, dir, args...)
					oneLine(t, stderr, "error: "+flagRemedy)
					if code != 1 {
						t.Errorf("coverage exit %d", code)
					}
					if len(args) == 1 {
						if out != "" {
							t.Errorf("unexpected stdout %q", out)
						}
						continue
					}
					var doc struct {
						Stop struct{ Kind, Message string } `json:"stop_reason"`
					}
					if err := json.Unmarshal([]byte(out), &doc); err != nil {
						t.Fatal(err)
					}
					if doc.Stop.Kind != "unmet_precondition" || doc.Stop.Message != flagRemedy {
						t.Errorf("coverage stop reason %+v", doc.Stop)
					}
				}
			})
			t.Run("sync", func(t *testing.T) {
				oneLine(t, surfaceRun(t, dir, 1, "sync"), "  FAIL coverage: "+flagRemedy)
				checkSyncPhase(t, surfaceRun(t, dir, 1, "sync", "--json"), false, flagRemedy)
			})
			t.Run("explain", func(t *testing.T) {
				out := surfaceRun(t, dir, 0, "explain", "parcel")
				oneLine(t, out, hint)
				p := []string{"parcel_test.go"}
				checkCard(t, out, []string{"NO RESULTS", "NO RESULTS", "NO RESULTS"}, [][]string{p, p, p})
			})
			t.Run("doctor", func(t *testing.T) { oneLine(t, surfaceRun(t, dir, 1, "doctor"), "  coverage     [FAIL]  "+hint) })
			t.Run("watch", func(t *testing.T) {
				w := startSurfaceWatch(t, dir)
				w.expect(1, " FAIL  coverage  ("+hint+")")
				w.stop()
			})
		})
	})
}
