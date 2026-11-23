// run_stages_test.go covers the product check (C-03), fresh runner evidence
// (C-04), the single verdict (C-05), the coverage report (C-06) and the
// project-root boundary (C-09) of `release-gate run`, on fixture roots only.
//
// Product failures come from real fixtures, not stubs: an orphan constraint
// makes `check --concrete --strict` exit 1 (AC-08), a malformed JUnit report
// makes ingest exit 1 (AC-13, AC-21), and an AC with no test makes
// `coverage --strict` exit 1 (AC-14). The binary passed with --binary is the
// real Specter binary, or a logging wrapper that execs it (AC-11, AC-13,
// AC-20, AC-21). AC-16 has one case with a stand-in `go` on PATH.
//
// @spec spec-release-gate
package main_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	goReport    = ".specter-go-results.json"
	jestReport  = "vscode-extension/junit.xml"
	resultsFile = ".specter-results.json"
)

func wantNoStaleSeen(t *testing.T, logPath string) {
	t.Helper()
	for _, l := range readLog(t, logPath) {
		if strings.HasPrefix(l, "stale-seen=") {
			t.Errorf("a product command read evidence from before this run: %s", l)
		}
	}
}

func wantNoStaleResults(t *testing.T, root string) {
	t.Helper()
	if _, raw, ok := readResults(t, root); ok && strings.Contains(raw, staleMarker) {
		t.Errorf("results file still holds the seeded entry from an earlier run:\n%s", raw)
	}
}

func wantResult(t *testing.T, root, key, status string) {
	t.Helper()
	got, raw, ok := readResults(t, root)
	if !ok {
		t.Errorf("no results file after the run; want %s recorded as %s", key, status)
		return
	}
	e, found := got[key]
	if !found {
		t.Errorf("results file has no entry for %s:\n%s", key, raw)
		return
	}
	if e.Status != status || e.Passed != (status == "passed") {
		t.Errorf("results entry %s = {status %q, passed %v}, want status %q:\n%s", key, e.Status, e.Passed, status, raw)
	}
}

// @ac AC-08
func TestGate_ProductConcreteCheckFailureFailsGate(t *testing.T) {
	t.Run("spec-release-gate/AC-08/check-concrete-strict-exit-1", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.specs[0].orphan = true
		root := def.build(t)
		if p := execute(t, root, nil, specterBin, "check", "--concrete", "--strict"); p.code == 0 {
			setupFatalf(t, "fixture precondition: specter check --concrete --strict exit 0, want non-zero\n%s", p)
		}
		r := runGate(t, root, gateOpts{})

		wantGateFailed(t, r)
		wantStage(t, r, "check --concrete --strict", "fail")
		wantStage(t, r, "field check", "pass")
		wantStage(t, r, "go test", "pass")
		wantStage(t, r, "jest", "pass")
	})
}

// @ac AC-09
func TestGate_GoTestFailureIsRecordedAndFailsGate(t *testing.T) {
	t.Run("spec-release-gate/AC-09/go-test-fails", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.goTests[1].fail = true // spec-t1/AC-02
		root := def.build(t)
		seedStaleEvidence(t, root, resultsFile)
		r := runGate(t, root, gateOpts{})

		wantGateFailed(t, r)
		wantStage(t, r, "go test", "fail")
		// The recorded line is owed here because ingest succeeds and this run's
		// results file holds a failed entry from the Go report (checked below).
		wantStage(t, r, "ingest", "pass")
		if got := pathsIn(r, root, "runner failure recorded: "); !contains(got, goReport) {
			t.Errorf("no `runner failure recorded: %s` line (got %v):\n%s", goReport, got, r)
		}
		wantResult(t, root, "spec-t1/AC-02", "failed")
		wantResult(t, root, "spec-t1/AC-01", "passed")
		wantNoStaleResults(t, root)
	})
}

// @ac AC-10
func TestGate_JestFailureIsRecordedAndFailsGate(t *testing.T) {
	t.Run("spec-release-gate/AC-10/jest-fails", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.jestTests[1].fail = true // spec-t3/AC-02
		def.jestExit = 1
		root := def.build(t)
		seedStaleEvidence(t, root, resultsFile)
		r := runGate(t, root, gateOpts{})

		wantGateFailed(t, r)
		wantStage(t, r, "jest", "fail")
		wantStage(t, r, "ingest", "pass")
		if got := pathsIn(r, root, "runner failure recorded: "); !contains(got, jestReport) {
			t.Errorf("no `runner failure recorded: %s` line (got %v):\n%s", jestReport, got, r)
		}
		wantResult(t, root, "spec-t3/AC-02", "failed")
		wantResult(t, root, "spec-t3/AC-01", "passed")
		wantNoStaleResults(t, root)
	})
}

// @ac AC-11
func TestGate_JestWithoutNewReportFailsAndOldReportIsNotIngested(t *testing.T) {
	t.Run("spec-release-gate/AC-11/no-new-junit-report", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.jestMode = jestNone
		def.jestExit = 0
		root := def.build(t)
		seedStaleEvidence(t, root, resultsFile, jestReport)
		bin, logPath := wrapper(t, filepath.Join(t.TempDir(), "specter"))
		r := runGate(t, root, gateOpts{binary: bin})

		wantGateFailed(t, r)
		wantStage(t, r, "jest", "fail")
		if got := pathsIn(r, root, "missing report: "); !contains(got, jestReport) {
			t.Errorf("no `missing report: %s` line (got %v):\n%s", jestReport, got, r)
		}
		if got := pathsIn(r, root, "runner failure recorded: "); contains(got, jestReport) {
			t.Errorf("claims a jest failure was recorded although jest wrote no report:\n%s", r)
		}
		if exists(filepath.Join(root, jestReport)) {
			t.Errorf("the seeded JUnit report from an earlier run is still in place; it must be removed before any runner starts")
		}
		wantNoStaleResults(t, root)
		wantNoStaleSeen(t, logPath)
	})
}

// @ac AC-12
func TestGate_GoTestsRunAgainInsteadOfReplayingCache(t *testing.T) {
	t.Run("spec-release-gate/AC-12/unchanged-source-reruns", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.marker = true
		root := def.build(t)
		marker := filepath.Join(root, "marker.txt")

		var argv []string
		for run := 1; run <= 2; run++ {
			r := runGate(t, root, gateOpts{})
			argv = goRunArgv(r)
			if argv == nil {
				t.Fatalf("gate run %d printed no `run: go test ...` line:\n%s", run, r)
			}
			for _, flag := range []string{"-count=1", "-json", "./..."} {
				if !contains(argv, flag) {
					t.Errorf("gate run %d Go command %q lacks %s", run, strings.Join(argv, " "), flag)
				}
			}
			if got := markerLines(t, marker); got != run {
				t.Fatalf("after gate run %d the marker has %d lines, want %d: the fixture test did not execute\n%s", run, got, run, r)
			}
			if rep := filepath.Join(root, goReport); exists(rep) && strings.Contains(readFile(t, rep), "(cached)") {
				t.Errorf("gate run %d Go report shows a cached result", run)
			}
		}

		// Mutation control: the same sequence with -count=1 removed must replay
		// from the cache. A fixture that cannot show a replay proves nothing.
		var mutated []string
		for _, a := range argv {
			if a != "-count=1" {
				mutated = append(mutated, a)
			}
		}
		control := completeProject()
		control.marker = true
		croot := control.build(t)
		cmarker := filepath.Join(croot, "marker.txt")
		var second result
		for run := 1; run <= 2; run++ {
			second = execute(t, croot, controlEnv(), mutated[0], mutated[1:]...)
			if second.code != 0 {
				t.Fatalf("control run %d of %q exit %d:\n%s", run, strings.Join(mutated, " "), second.code, second)
			}
		}
		if got := markerLines(t, cmarker); got != 1 {
			t.Fatalf("control: after two runs without -count=1 the marker has %d lines, want 1; the fixture cannot detect a cached replay", got)
		}
		if !reportsCached(second.stdout) {
			t.Fatalf("control: the second run's event stream does not report the package as cached; the fixture cannot detect a cached replay\n%s", second.stdout)
		}
	})
}

// controlEnv removes any -count flag an outer GOFLAGS carries, so the control
// run really has no -count=1.
func controlEnv() []string {
	var flags []string
	for _, f := range strings.Fields(os.Getenv("GOFLAGS")) {
		if !strings.HasPrefix(f, "-count") && !strings.HasPrefix(f, "--count") {
			flags = append(flags, f)
		}
	}
	return append(os.Environ(), "GOFLAGS="+strings.Join(flags, " "))
}

func markerLines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		setupFatal(t, err)
	}
	return len(splitLines(string(b)))
}

func reportsCached(stream string) bool {
	for _, l := range splitLines(stream) {
		var ev struct{ Action, Output string }
		if json.Unmarshal([]byte(l), &ev) == nil && ev.Action == "output" && strings.Contains(ev.Output, "(cached)") {
			return true
		}
	}
	return false
}

// @ac AC-13
func TestGate_IngestFailureFailsGateAndCoverageReadsNoOldResults(t *testing.T) {
	t.Run("spec-release-gate/AC-13/malformed-report-ingest-exit-1", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.jestMode = jestMalformed
		root := def.build(t)
		seedStaleEvidence(t, root, resultsFile)
		bin, logPath := wrapper(t, filepath.Join(t.TempDir(), "specter"))
		r := runGate(t, root, gateOpts{binary: bin})

		wantGateFailed(t, r)
		wantStage(t, r, "ingest", "fail")
		wantStage(t, r, "go test", "pass")
		wantStage(t, r, "jest", "pass")
		if hasLine(r, "coverage: complete") {
			t.Errorf("coverage reported complete although ingest wrote no results file:\n%s", r)
		}
		wantNoStaleResults(t, root)
		wantNoStaleSeen(t, logPath)
	})
}

// @ac AC-14
func TestGate_StrictCoverageFailureFailsGate(t *testing.T) {
	t.Run("spec-release-gate/AC-14/coverage-strict-exit-1", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.specs[0].acs = append(def.specs[0].acs, okAC("AC-03")) // concrete, no test
		root := def.build(t)
		r := runGate(t, root, gateOpts{})

		wantGateFailed(t, r)
		wantStage(t, r, "coverage --strict", "fail")
		for _, s := range []string{"field check", "check --concrete --strict", "go test", "jest", "ingest"} {
			wantStage(t, r, s, "pass")
		}
	})
}

// @ac AC-15
func TestGate_FieldCheckFailureIsNotMaskedByLaterSuccess(t *testing.T) {
	t.Run("spec-release-gate/AC-15/field-check-fails-later-stages-pass", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.specs[0].acs[1].expected = "" // inputs present, so the product check passes
		root := def.build(t)
		r := runGate(t, root, gateOpts{})

		wantGateFailed(t, r)
		wantStage(t, r, "field check", "fail")
		wantFieldFailures(t, r, root, []fieldFailure{
			{"specs/spec-t1.spec.yaml", "spec-t1/AC-02", "expected_output", "absent"},
		})
		for _, s := range []string{"check --concrete --strict", "go test", "jest", "ingest", "coverage --strict"} {
			wantStage(t, r, s, "pass")
		}
	})
}

// @ac AC-16
func TestGate_GoRunnerCrashBeforeOutputNamesMissingReport(t *testing.T) {
	check := func(t *testing.T, root string, r result) {
		t.Helper()
		wantGateFailed(t, r)
		wantStage(t, r, "go test", "fail")
		if got := pathsIn(r, root, "missing report: "); !contains(got, goReport) {
			t.Errorf("no `missing report: %s` line (got %v):\n%s", goReport, got, r)
		}
		if got := pathsIn(r, root, "runner failure recorded: "); contains(got, goReport) {
			t.Errorf("claims a Go failure was recorded although the runner wrote no event:\n%s", r)
		}
	}
	t.Run("spec-release-gate/AC-16/invalid-go-mod", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.goMod = "module example.com/rgbroken\n\ngo 1.21\nthis is not a directive\n"
		root := def.build(t)
		check(t, root, runGate(t, root, gateOpts{}))
	})
	// Simulated: real go exits 1 on the cases above, so a stand-in go found
	// first on PATH (the interface finds go through PATH) exits 2 before
	// writing any event.
	t.Run("spec-release-gate/AC-16/simulated-go-exits-2-before-output", func(t *testing.T) {
		t.Parallel()
		root := completeProject().build(t)
		fake := t.TempDir()
		writeFile(t, filepath.Join(fake, "go"), "#!/bin/sh\necho 'fixture go: crashed before any event' >&2\nexit 2\n")
		if err := os.Chmod(filepath.Join(fake, "go"), 0o755); err != nil {
			setupFatal(t, err)
		}
		r := runGate(t, root, gateOpts{extraEnv: []string{"PATH=" + fake + string(os.PathListSeparator) + os.Getenv("PATH")}})
		check(t, root, r)
	})
}

// @ac AC-17
func TestGate_CompleteCoverageReportListsUncoveredACs(t *testing.T) {
	cases := []struct {
		name, settings, mode, permissive string
	}{
		// The criterion's manifest.
		{"threshold-permissive", "  strictness: threshold\n  annotation:\n    permissive: true\n", "threshold", "true"},
		// Product contract, specter/internal/manifest/annotation_conflict.go: a
		// declared settings.annotation block takes precedence over
		// settings.strictness. The test does not resolve the mode itself; it
		// expects the value Specter's own manifest loading governs.
		{"annotation-block-overrides-strictness", "  strictness: zero-tolerance\n  annotation:\n    permissive: true\n", "threshold", "true"},
		{"zero-tolerance-not-permissive", "  strictness: zero-tolerance\n", "zero-tolerance", "false"},
	}
	t.Run("spec-release-gate/AC-17/two-uncovered-acs", func(t *testing.T) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				def := projectDef{
					manifest: defaultManifest + c.settings,
					specs: []specDef{
						{file: "specs/spec-x.spec.yaml", id: "spec-x", tier: 1, acs: []acDef{okAC("AC-01"), okAC("AC-02")}},
						{file: "specs/spec-y.spec.yaml", id: "spec-y", tier: 1, acs: []acDef{okAC("AC-01"), okAC("AC-02")}},
					},
					goTests:   []binding{{spec: "spec-x", ac: "AC-02"}},
					jestTests: []binding{{spec: "spec-y", ac: "AC-01"}},
				}
				root := def.build(t)
				r := runGate(t, root, gateOpts{})

				if !hasLine(r, "coverage: complete") {
					t.Errorf("no `coverage: complete` line:\n%s", r)
				}
				if !hasLine(r, "mode: "+c.mode) {
					t.Errorf("no `mode: %s` line (got %v):\n%s", c.mode, withPrefix(r, "mode: "), r)
				}
				if !hasLine(r, "permissive: "+c.permissive) {
					t.Errorf("no `permissive: %s` line (got %v):\n%s", c.permissive, withPrefix(r, "permissive: "), r)
				}
				got := withPrefix(r, "uncovered: ")
				sort.Strings(got)
				if want := []string{"spec-x/AC-01", "spec-y/AC-02"}; !reflect.DeepEqual(got, want) {
					t.Errorf("uncovered %v, want %v:\n%s", got, want, r)
				}
				if hasLine(r, "all ACs covered") {
					t.Errorf("printed the all-covered line with two uncovered ACs:\n%s", r)
				}
			})
		}
	})
}

// @ac AC-20
func TestGate_StaysInsideTheFixtureProjectRoot(t *testing.T) {
	// Two specs with unique ids, so a run cannot be confused with another.
	twoSpecs := func(nonce string) projectDef {
		a, b := "spec-n"+nonce+"-a", "spec-n"+nonce+"-b"
		return projectDef{
			nonce: nonce,
			specs: []specDef{
				{file: "specs/" + a + ".spec.yaml", id: a, tier: 1, acs: []acDef{okAC("AC-01")}},
				{file: "specs/" + b + ".spec.yaml", id: b, tier: 1, acs: []acDef{okAC("AC-01")}},
			},
			goTests:   []binding{{spec: a, ac: "AC-01"}},
			jestTests: []binding{{spec: b, ac: "AC-01"}},
		}
	}

	// The gate runs with a sentinel project as its working directory and the
	// fixture as --project-root. Every file of the sentinel must be byte-
	// identical afterwards, and no file may appear in it.
	t.Run("spec-release-gate/AC-20/fixture-root-only", func(t *testing.T) {
		t.Parallel()
		def := twoSpecs(newNonce(t))
		root := def.build(t)
		sentinel, want := sentinelProject(t)
		bin, logPath := wrapper(t, filepath.Join(t.TempDir(), "specter"))
		r := runGate(t, root, gateOpts{binary: bin, dir: sentinel})

		if got, want := withPrefix(r, "spec: "), specFiles(def); !reflect.DeepEqual(got, want) {
			t.Errorf("enumerated %v, want exactly the fixture's %v:\n%s", got, want, r)
		}
		for _, rel := range []string{goReport, jestReport, resultsFile} {
			info, err := os.Stat(filepath.Join(root, rel))
			if err != nil || info.Size() == 0 {
				t.Errorf("%s was not written under the fixture root (%v):\n%s", rel, err, r)
			}
		}
		problems, err := diffTree(want, sentinel)
		if err != nil {
			t.Errorf("reading the sentinel project after the run: %v", err)
		}
		for _, p := range problems {
			t.Errorf("the gate touched its working directory, not only the project root: %s", p)
		}
		invocations := 0
		for _, l := range readLog(t, logPath) {
			if !strings.HasPrefix(l, "cwd=") {
				continue
			}
			invocations++
			dir, _, _ := strings.Cut(strings.TrimPrefix(l, "cwd="), " argv=")
			if !sameDir(dir, root) && !isUnder(dir, root) {
				t.Errorf("product command ran outside the fixture root: %s", l)
			}
		}
		if invocations == 0 {
			t.Errorf("the gate never ran the --binary it was given:\n%s", r)
		}
	})

	// Self-test of the comparison: a controlled writer changes the sentinel,
	// and diffTree must report it. Without this, an empty problem list could
	// mean the comparison sees nothing.
	t.Run("spec-release-gate/AC-20/sentinel-comparison-self-test", func(t *testing.T) {
		t.Parallel()
		sentinel, want := sentinelProject(t)
		if problems, err := diffTree(want, sentinel); err != nil || len(problems) != 0 {
			setupFatalf(t, "untouched sentinel reported %v, %v", problems, err)
		}
		f, err := os.OpenFile(filepath.Join(sentinel, goReport), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			setupFatal(t, err)
		}
		if _, err := f.WriteString("{\"Action\":\"output\",\"Output\":\"unowned appended bytes\\n\"}\n"); err != nil {
			setupFatal(t, err)
		}
		if err := f.Close(); err != nil {
			setupFatal(t, err)
		}
		problems, err := diffTree(want, sentinel)
		if err != nil || len(problems) != 1 || !strings.Contains(problems[0], goReport) {
			t.Errorf("an append to %s was reported as %v, %v; want one problem naming it", goReport, problems, err)
		}
		writeFile(t, filepath.Join(sentinel, "stray.json"), "{}\n")
		if problems, _ := diffTree(want, sentinel); len(problems) != 2 {
			t.Errorf("a new file was not reported: %v", problems)
		}
		if os.Geteuid() != 0 {
			unreadable := filepath.Join(sentinel, resultsFile)
			if err := os.Chmod(unreadable, 0); err != nil {
				setupFatal(t, err)
			}
			defer func() { _ = os.Chmod(unreadable, 0o644) }()
			if _, err := diffTree(want, sentinel); err == nil {
				t.Errorf("an unreadable sentinel file was not reported as an error")
			}
		}
	})

	// Interface: the default project root is the working directory, and the
	// default binary is bin/specter under the project root.
	t.Run("spec-release-gate/AC-20/defaults-working-directory-and-bin-specter", func(t *testing.T) {
		t.Parallel()
		def := twoSpecs(newNonce(t))
		root := def.build(t)
		_, logPath := wrapper(t, filepath.Join(root, "bin", "specter"))
		r := runGate(t, root, gateOpts{omit: true, omitRoot: true})
		if got, want := withPrefix(r, "spec: "), specFiles(def); !reflect.DeepEqual(got, want) {
			t.Errorf("without --project-root the gate enumerated %v, want the working directory's %v:\n%s", got, want, r)
		}
		if len(readLog(t, logPath)) == 0 {
			t.Errorf("without --binary the gate did not run bin/specter under the project root:\n%s", r)
		}
	})

	// The working directory is a sentinel with no tools/ directory, so only a
	// path resolved against the project root finds the binary.
	t.Run("spec-release-gate/AC-20/relative-binary-resolves-against-project-root", func(t *testing.T) {
		t.Parallel()
		root := twoSpecs(newNonce(t)).build(t)
		sentinel, _ := sentinelProject(t)
		_, logPath := wrapper(t, filepath.Join(root, "tools", "specter-candidate"))
		r := runGate(t, root, gateOpts{binary: filepath.Join("tools", "specter-candidate"), dir: sentinel})
		if len(readLog(t, logPath)) == 0 {
			t.Errorf("--binary tools/specter-candidate did not resolve against the project root:\n%s", r)
		}
	})

	t.Run("spec-release-gate/AC-20/no-test-runs-gate-on-real-project", func(t *testing.T) {
		t.Parallel()
		if err := refuseRealProject(realProjectRoot); err == nil {
			t.Fatal("the gate entry point of this suite accepts the real Specter project root")
		}
		if err := refuseRealProject(filepath.Join(realProjectRoot, "cmd", "..")); err == nil {
			t.Fatal("the gate entry point accepts an unclean path to the real project root")
		}
		if err := refuseRealProject(filepath.Join(realProjectRoot, "cmd")); err == nil {
			t.Fatal("the gate entry point accepts a directory inside the real project")
		}
	})
}

func isUnder(dir, root string) bool {
	d, err1 := filepath.EvalSymlinks(dir)
	r, err2 := filepath.EvalSymlinks(root)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(r, d)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// sentinelProject writes a project with a manifest, a spec and sentinel
// bytes at the three report paths, and returns its root and exact contents.
func sentinelProject(t *testing.T) (string, map[string][]byte) {
	t.Helper()
	root := t.TempDir()
	want := map[string][]byte{
		"specter.yaml":                  []byte(defaultManifest),
		"specs/spec-sentinel.spec.yaml": []byte(specDef{id: "spec-sentinel", tier: 1, acs: []acDef{okAC("AC-01")}}.yaml()),
		goReport:                        []byte("{\"Action\":\"pass\",\"Package\":\"sentinel\"}\n"),
		jestReport:                      []byte("<testsuites name=\"sentinel\"></testsuites>\n"),
		resultsFile:                     []byte("{\"results\": []}\n"),
	}
	for rel, b := range want {
		writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), string(b))
	}
	return root, want
}

// diffTree compares every regular file under root with want, byte for byte.
// It reports changed, missing and new files, and returns any read error.
func diffTree(want map[string][]byte, root string) ([]string, error) {
	var problems []string
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		w, expected := want[rel]
		if !expected {
			problems = append(problems, "new file "+rel)
			return nil
		}
		got, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, w) {
			problems = append(problems, fmt.Sprintf("%s changed: %d bytes, want %d", rel, len(got), len(w)))
		}
		return nil
	})
	for rel := range want {
		if !seen[rel] {
			problems = append(problems, "missing file "+rel)
		}
	}
	sort.Strings(problems)
	return problems, err
}

// @ac AC-21
func TestGate_CoverageUnavailableWhenIngestWritesNoResults(t *testing.T) {
	t.Run("spec-release-gate/AC-21/ingest-fails-coverage-unavailable", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.jestMode = jestMalformed
		root := def.build(t)
		// An old passing results file: reading it would show nothing uncovered.
		seedStaleEvidence(t, root, resultsFile)
		bin, logPath := wrapper(t, filepath.Join(t.TempDir(), "specter"))
		r := runGate(t, root, gateOpts{binary: bin})

		wantGateFailed(t, r)
		causes := withPrefix(r, "coverage: unavailable: ")
		if len(causes) != 1 || strings.TrimSpace(causes[0]) == "" {
			t.Errorf("want one `coverage: unavailable: <cause>` line with a cause, got %v:\n%s", causes, r)
		}
		if hasLine(r, "coverage: complete") {
			t.Errorf("printed `coverage: complete` without a results file from this run:\n%s", r)
		}
		for _, p := range []string{"uncovered: ", "mode: ", "permissive: "} {
			if got := withPrefix(r, p); len(got) != 0 {
				t.Errorf("printed %q lines %v with coverage unavailable:\n%s", p, got, r)
			}
		}
		if hasLine(r, "all ACs covered") {
			t.Errorf("printed the all-covered line with coverage unavailable:\n%s", r)
		}
		if exists(filepath.Join(root, resultsFile)) {
			t.Errorf("a results file exists after ingest failed: %s", readFile(t, filepath.Join(root, resultsFile)))
		}
		wantNoStaleSeen(t, logPath)
	})

	// Regression (C-05, C-06): a failing runner that writes a fresh, non-empty
	// report ingest rejects has recorded nothing. `runner failure recorded:`
	// needs a successful ingest and a failed entry in this run's results file,
	// never the runner's exit code or report alone.
	t.Run("spec-release-gate/AC-21/failing-runner-rejected-report-records-nothing", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.jestMode = jestMalformed
		def.jestExit = 1
		root := def.build(t)

		// Precondition, outside the fixture root: the script exits 1 after
		// writing a non-empty report, and Specter's ingest rejects that report.
		probe := t.TempDir()
		writeFile(t, filepath.Join(probe, "run-tests.sh"), def.jestScript())
		if p := execute(t, probe, nil, "sh", "run-tests.sh"); p.code != 1 {
			setupFatalf(t, "fixture jest script exit %d, want 1", p.code)
		}
		if info, err := os.Stat(filepath.Join(probe, "junit.xml")); err != nil || info.Size() == 0 {
			setupFatalf(t, "fixture jest script wrote no non-empty report: %v", err)
		}
		if p := execute(t, probe, nil, specterBin, "ingest", "--junit", "junit.xml", "--output", "results.json"); p.code == 0 {
			setupFatalf(t, "specter ingest accepted the malformed report:\n%s", p)
		}

		r := runGate(t, root, gateOpts{})
		wantGateFailed(t, r)
		wantStage(t, r, "jest", "fail")
		wantStage(t, r, "ingest", "fail")
		if got := pathsIn(r, root, "runner failure recorded: "); contains(got, jestReport) {
			t.Errorf("claims a jest failure was recorded, but ingest rejected the report and wrote no results:\n%s", r)
		}
		causes := withPrefix(r, "coverage: unavailable: ")
		if len(causes) != 1 || strings.TrimSpace(causes[0]) == "" {
			t.Errorf("want one `coverage: unavailable: <cause>` line with a cause, got %v:\n%s", causes, r)
		}
	})
}

// @ac AC-22
func TestGate_CompleteProjectPasses(t *testing.T) {
	t.Run("spec-release-gate/AC-22/complete-fixture-exit-0", func(t *testing.T) {
		t.Parallel()
		def, root, r := completeRun(t)

		if r.code != 0 {
			t.Errorf("gate exit %d, want 0:\n%s", r.code, r)
		}
		if lastLine(r) != "release-gate: PASS" {
			t.Errorf("last line %q, want %q:\n%s", lastLine(r), "release-gate: PASS", r)
		}
		for _, s := range []string{"field check", "check --concrete --strict", "go test", "jest", "ingest", "coverage --strict"} {
			wantStage(t, r, s, "pass")
		}
		if !hasLine(r, "coverage: complete") {
			t.Errorf("no `coverage: complete` line:\n%s", r)
		}
		if got := withPrefix(r, "uncovered: "); len(got) != 0 {
			t.Errorf("uncovered %v, want none:\n%s", got, r)
		}
		if !hasLine(r, "all ACs covered") {
			t.Errorf("no `all ACs covered` line:\n%s", r)
		}
		if len(withPrefix(r, "mode: ")) != 1 || len(withPrefix(r, "permissive: ")) != 1 {
			t.Errorf("want one `mode:` and one `permissive:` line with coverage complete:\n%s", r)
		}
		if goRunArgv(r) == nil || npmRunArgv(r) == nil {
			t.Errorf("want a `run:` line for each runner, got %v:\n%s", runLines(r), r)
		}

		// The results file is this run's, and records every AC as passed.
		info, err := os.Stat(filepath.Join(root, resultsFile))
		if err != nil {
			t.Fatalf("no results file after the run: %v", err)
		}
		// Two seconds of slack for coarse file timestamps; the seeded file is two days old.
		if info.ModTime().Before(r.start.Add(-2 * time.Second)) {
			t.Errorf("results file modified %v, before the run started at %v", info.ModTime(), r.start)
		}
		wantNoStaleResults(t, root)
		for _, key := range def.allACs() {
			wantResult(t, root, key, "passed")
		}
	})
}
