// @spec spec-sync
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

const (
	parcelSystem       = "system:\n  name: demo\n"
	parcelSettings     = "settings:\n  specs_dir: specs\n"
	systemTier         = "  tier: 1\n"
	matchingOverride   = "  tier_overrides: {parcel: 1}\n"
	strictnessConflict = "  annotation: {permissive: true}\n  strictness: threshold\n"
	deliveryDomain     = "domains:\n  delivery: {tier: 2, specs: [parcel]}\n"

	systemWarning     = "warn: system.tier is deprecated and has no effect. Set tier: in each .spec.yaml file. It is removed at v1.0.0."
	overrideWarning   = "warn: settings.tier_overrides is deprecated and resolves no tier. Its value is still compared: one that disagrees with a spec's declared tier warns, and --strict makes that an error. Set tier: in each .spec.yaml file. It is removed at v1.0.0."
	strictnessWarning = "warn [annotation_conflict] settings.strictness: threshold is ignored because settings.annotation is declared; the annotation block takes precedence. Remove one of the two keys."
	domainWarning     = `warn [domain_tier_conflict] parcel: spec "parcel" declares tier: 1 but domain "delivery" asserts tier: 2. The declared tier governs; the domain tier is a checked assertion and is not applied.`
)

// An empty manifest requests a real init on the populated workspace.
func manifestWarningWorkspace(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	writeDefectSpec(t, dir, defectSpec{id: "parcel", tier: 1, acIDs: []string{"AC-01"}})
	// A reachable annotation isolates manifest warnings from the strict forecast.
	const source = `package parcel

import "testing"

// @spec parcel
// @ac AC-01
func TestParcel(t *testing.T) {
    t.Run("parcel/AC-01", func(t *testing.T) {})
}
`
	if err := os.WriteFile(filepath.Join(dir, "parcel_test.go"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	writeResultsJSON(t, dir, `{"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"passed","passed":true}]}`)
	if manifest == "" {
		if out, errOut, code := runCLISplit(t, dir, "init"); code != 0 {
			t.Fatalf("init exited %d: %s%s", code, out, errOut)
		}
	} else {
		writeManifestRaw(t, dir, manifest)
	}
	return dir
}

func checkSyncWarningPhase(t *testing.T, out string, jsonMode bool, count int) {
	t.Helper()
	message := fmt.Sprintf("%d warning(s), 0 info", count)
	if jsonMode {
		var doc struct {
			Phases []struct {
				Phase   string
				Passed  bool
				Message string
			}
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("sync JSON: %v\n%s", err, out)
		}
		var checks, passedCoverage int
		for _, phase := range doc.Phases {
			switch phase.Phase {
			case "check":
				checks++
				if !phase.Passed || phase.Message != message {
					t.Errorf("check phase = %+v, want pass with %q", phase, message)
				}
			case "coverage":
				if phase.Passed {
					passedCoverage++
				}
			}
		}
		if checks != 1 || passedCoverage != 1 {
			t.Errorf("want one check phase and one passing coverage phase: %s", out)
		}
		return
	}
	lines := strings.Split(out, "\n")
	if !slices.Contains(lines, "  PASS check: "+message) {
		t.Errorf("missing PASS check: %s\n%s", message, out)
	}
}

func compareManifestWarnings(t *testing.T, dir string, count int, wantLines ...string) {
	t.Helper()
	_, reference, code := runCLISplit(t, dir, "check")
	var want string
	if len(wantLines) > 0 {
		want = strings.Join(wantLines, "\n") + "\n"
	}
	if code != 0 || reference != want {
		t.Fatalf("standalone check exited %d, stderr %q, want exit 0, stderr %q", code, reference, want)
	}
	for _, command := range []string{"check", "check --json", "sync", "sync --json", "coverage", "coverage --json"} {
		t.Run(command, func(t *testing.T) {
			out, stderr, code := runCLISplit(t, dir, strings.Fields(command)...)
			if code != 0 || stderr != reference {
				t.Errorf("exit %d, stderr %q, want exit 0 and check stderr %q", code, stderr, reference)
			}
			switch command {
			case "check --json":
				var doc struct{ Summary struct{ Warnings *int } }
				if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Summary.Warnings == nil || *doc.Summary.Warnings != count {
					t.Errorf("want summary.warnings %d in check JSON: %s", count, out)
				}
			case "sync", "sync --json":
				checkSyncWarningPhase(t, out, command == "sync --json", count)
			}
		})
	}
}

// @ac AC-25
func TestSyncManifestDeprecations(t *testing.T) {
	t.Run("spec-sync/AC-25/system tier", func(t *testing.T) {
		compareManifestWarnings(t, manifestWarningWorkspace(t, parcelSystem+systemTier+parcelSettings), 0, systemWarning)
	})
	t.Run("spec-sync/AC-25/matching override", func(t *testing.T) {
		compareManifestWarnings(t, manifestWarningWorkspace(t, parcelSystem+parcelSettings+matchingOverride), 0, overrideWarning)
	})
}

// @ac AC-26
func TestSyncManifestDomainTier(t *testing.T) {
	t.Run("spec-sync/AC-26/check phase reports the domain conflict", func(t *testing.T) {
		dir := manifestWarningWorkspace(t, parcelSystem+deliveryDomain+parcelSettings)
		compareManifestWarnings(t, dir, 1)
		for _, command := range []string{"check", "check --strict", "sync", "sync --strict", "sync --strict --json", "coverage", "coverage --json"} {
			t.Run("domain/"+command, func(t *testing.T) {
				out, stderr, code := runCLISplit(t, dir, strings.Fields(command)...)
				wantCode := 0
				if strings.Contains(command, "--strict") {
					wantCode = 1
				}
				if code != wantCode || stderr != "" {
					t.Errorf("exit %d, stderr %q, want exit %d and empty stderr", code, stderr, wantCode)
				}
				switch command {
				case "check", "check --strict":
					line := domainWarning
					if command == "check --strict" {
						line = strings.Replace(line, "warn [", "error [", 1)
					}
					if !slices.Contains(strings.Split(out, "\n"), line) || strings.Count(out, "[domain_tier_conflict]") != 1 {
						t.Errorf("want one %q in %s", line, out)
					}
				case "coverage", "coverage --json":
					if strings.Contains(out, "domain_tier_conflict") {
						t.Errorf("coverage reported a check diagnostic: %s", out)
					}
				case "sync":
					checkSyncWarningPhase(t, out, false, 1)
					var lines []string
					for line := range strings.SplitSeq(out, "\n") {
						lines = append(lines, strings.TrimSpace(line))
					}
					check := slices.Index(lines, "PASS check: 1 warning(s), 0 info")
					warning := slices.Index(lines, domainWarning)
					coverage := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "PASS coverage: ") })
					if check < 0 || warning <= check || coverage <= warning || strings.Count(out, "[domain_tier_conflict]") != 1 {
						t.Errorf("want one domain warning between check and coverage:\n%s", out)
					}
				case "sync --strict":
					lines := strings.Split(out, "\n")
					check := slices.Index(lines, "  FAIL check: 1 error(s), 0 warning(s)")
					errorLine := strings.Replace(domainWarning, "warn [", "error [", 1)
					diagnostic := slices.IndexFunc(lines, func(line string) bool { return strings.TrimSpace(line) == errorLine })
					if check < 0 || diagnostic <= check || strings.Count(out, "[domain_tier_conflict]") != 1 ||
						!slices.Contains(lines, "Pipeline failed at check phase.") || strings.Contains(out, " coverage:") {
						t.Errorf("want one promoted domain error and a stop at check:\n%s", out)
					}
				case "sync --strict --json":
					var doc struct {
						Passed    *bool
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
					var phases []string
					for _, phase := range doc.Phases {
						phases = append(phases, phase.Phase)
						if phase.Phase == "check" && (phase.Passed == nil || *phase.Passed || phase.Message != "1 error(s), 0 warning(s)") {
							t.Errorf("unexpected failed check phase: %s", out)
						}
					}
					if doc.Passed == nil || *doc.Passed || doc.StoppedAt != "check" || !slices.Equal(phases, []string{"parse", "resolve", "check"}) {
						t.Errorf("want failure ending at check: %s", out)
					}
				}
			})
		}
	})
}

// @ac AC-27
func TestSyncManifestStrictnessConflict(t *testing.T) {
	t.Run("spec-sync/AC-27/strictness conflict once", func(t *testing.T) {
		compareManifestWarnings(t, manifestWarningWorkspace(t, parcelSystem+parcelSettings+strictnessConflict), 0, strictnessWarning)
	})
}

// @ac AC-28
func TestSyncManifestLegacyOrder(t *testing.T) {
	t.Run("spec-sync/AC-28/init", func(t *testing.T) { compareManifestWarnings(t, manifestWarningWorkspace(t, ""), 0) })
	t.Run("spec-sync/AC-28/clean", func(t *testing.T) {
		compareManifestWarnings(t, manifestWarningWorkspace(t, parcelSystem+parcelSettings), 0)
	})
	t.Run("spec-sync/AC-28/legacy", func(t *testing.T) {
		dir := manifestWarningWorkspace(t, parcelSystem+systemTier+deliveryDomain+parcelSettings+matchingOverride+strictnessConflict)
		compareManifestWarnings(t, dir, 1, strictnessWarning, systemWarning, overrideWarning)
	})
}

// @ac AC-29
func TestSyncManifestWarningExits(t *testing.T) {
	t.Run("spec-sync/AC-29/warning fixtures preserve the verdict", func(t *testing.T) {
		for _, tc := range []struct{ name, manifest string }{
			{"system", parcelSystem + systemTier + parcelSettings},
			{"override", parcelSystem + parcelSettings + matchingOverride},
			{"domain", parcelSystem + deliveryDomain + parcelSettings},
			{"strictness", parcelSystem + parcelSettings + strictnessConflict},
			{"missing-results", parcelSystem + systemTier + parcelSettings},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := manifestWarningWorkspace(t, tc.manifest)
				missing := tc.name == "missing-results"
				wantExit := 0
				var reference string
				if missing {
					wantExit = 1
					if err := os.Remove(filepath.Join(dir, ".specter-results.json")); err != nil {
						t.Fatal(err)
					}
					_, lines, code := runCLISplit(t, dir, "check")
					if code != 0 || lines != systemWarning+"\n" {
						t.Fatalf("reference check exited %d, stderr %q", code, lines)
					}
					reference = lines
				}
				for _, command := range []string{
					"sync", "sync --json", "sync --strict", "sync --strict --json",
					"coverage", "coverage --json", "coverage --strict", "coverage --strict --json",
				} {
					t.Run(command, func(t *testing.T) {
						out, stderr, code := runCLISplit(t, dir, strings.Fields(command)...)
						t.Run("verdict", func(t *testing.T) {
							expectedExit := wantExit
							if tc.name == "domain" && strings.HasPrefix(command, "sync --strict") {
								expectedExit = 1
							}
							if code != expectedExit {
								t.Errorf("exit %d, want %d\n%s%s", code, expectedExit, out, stderr)
							}
							if missing {
								checkMissingResultsFailure(t, command, out, stderr)
							}
						})
						if missing {
							t.Run("deprecation", func(t *testing.T) {
								var warnings strings.Builder
								for line := range strings.SplitAfterSeq(stderr, "\n") {
									if strings.HasPrefix(line, "warn") {
										warnings.WriteString(line)
									}
								}
								if warnings.String() != reference {
									t.Errorf("warning lines %q, want check stderr %q", warnings.String(), reference)
								}
							})
						}
					})
				}
			})
		}
	})
}

func checkMissingResultsFailure(t *testing.T, command, out, stderr string) {
	t.Helper()
	if !strings.Contains(out+stderr, ".specter-results.json") {
		t.Errorf("failure did not name results file: %s%s", out, stderr)
	}
	if !strings.HasPrefix(command, "sync") {
		return
	}
	if strings.HasSuffix(command, "--json") {
		var doc struct {
			StoppedAt string `json:"stopped_at"`
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.StoppedAt != "coverage" {
			t.Errorf("want stopped_at coverage: %s", out)
		}
	} else if !strings.Contains(out, "FAIL coverage:") {
		t.Errorf("sync did not fail in coverage: %s", out)
	}
}

// @ac AC-30
func TestSyncManifestEarlyStops(t *testing.T) {
	t.Run("spec-sync/AC-30/notices on early exits", func(t *testing.T) {
		data, err := os.ReadFile("testdata/sync-manifest-warnings/early-stops.json")
		if err != nil {
			t.Fatal(err)
		}
		var baseline map[string]map[string]struct {
			Exit   int
			Stdout string
		}
		if err := json.Unmarshal(data, &baseline); err != nil {
			t.Fatal(err)
		}
		for _, fixture := range []string{"malformed", "empty", "root-file", "rejected"} {
			t.Run(fixture, func(t *testing.T) {
				dir := t.TempDir()
				manifest := parcelSystem + systemTier + parcelSettings + matchingOverride + strictnessConflict
				switch fixture {
				case "malformed":
					writeSpec(t, dir, "parcel.spec.yaml", "spec: [\n")
				case "empty":
					if err := os.Mkdir(filepath.Join(dir, "specs"), 0755); err != nil {
						t.Fatal(err)
					}
				case "root-file":
					writeRawFile(t, dir, "specs", "regular file\n")
				case "rejected":
					manifest = strings.Replace(manifest, systemTier, "  tier: 4\n", 1)
					writeDefectSpec(t, dir, defectSpec{id: "parcel", tier: 1, acIDs: []string{"AC-01"}})
				}
				writeManifestRaw(t, dir, manifest)
				writeResultsJSON(t, dir, `{"results":[]}`)
				for _, command := range []string{"check", "check --json", "sync", "sync --json", "coverage", "coverage --json"} {
					t.Run(command, func(t *testing.T) {
						out, stderr, code := runCLISplit(t, dir, strings.Fields(command)...)
						t.Run("base stdout and exit", func(t *testing.T) {
							want, ok := baseline[fixture][command]
							if !ok {
								t.Fatalf("missing base capture for %s %s", fixture, command)
							}
							wantOut := want.Stdout
							// JSON diagnostics embed the native file path or OS error.
							if strings.HasSuffix(command, "--json") {
								for _, pair := range [][2]string{
									{"<workspace>/specter.yaml", filepath.Join(dir, "specter.yaml")},
									{"specs/parcel.spec.yaml", filepath.Join("specs", "parcel.spec.yaml")},
									{"not a directory", syscall.ENOTDIR.Error()},
								} {
									encoded, err := json.Marshal(pair[1])
									if err != nil {
										t.Fatal(err)
									}
									wantOut = strings.ReplaceAll(wantOut, pair[0], string(encoded[1:len(encoded)-1]))
								}
							}
							if code != want.Exit || out != wantOut {
								t.Errorf("exit %d, stdout %q; want exit %d, stdout %q", code, out, want.Exit, wantOut)
							}
						})
						t.Run("manifest notices", func(t *testing.T) {
							var notices []string
							for line := range strings.SplitSeq(stderr, "\n") {
								if strings.HasPrefix(line, "warn [annotation_conflict]") || strings.HasPrefix(line, "warn: system.tier") || strings.HasPrefix(line, "warn: settings.tier_overrides") {
									notices = append(notices, line)
								}
							}
							var want []string
							if fixture != "rejected" {
								want = []string{strictnessWarning, systemWarning, overrideWarning}
							}
							if !slices.Equal(notices, want) || (len(want) > 0 && !strings.HasPrefix(stderr, strings.Join(want, "\n")+"\n")) {
								t.Errorf("want initial manifest notices %q, got stderr %q", want, stderr)
							}
						})
					})
				}
			})
		}
	})
}
