// regress_coverage_test.go holds regressions for the coverage status of
// `release-gate run` (C-06): a coverage report that exits 0 but measures
// nothing is not a valid report, so the status is `unavailable`, never
// `complete`, and the gate fails.
//
// The --binary is a wrapper around the real Specter binary. When a body file
// exists, every `coverage` call with --json prints that body and exits 0;
// every other call, and every call when no body file exists, goes to the real
// binary unchanged. The fixture is the complete project AC-22 uses, so the
// crafted body is the only thing wrong with the run.
//
// @spec spec-release-gate
package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// coverageBodyWrapper writes the wrapper and returns its path, the body file
// path it reads and the log path it appends to.
func coverageBodyWrapper(t *testing.T) (bin, bodyPath, logPath string) {
	t.Helper()
	dir := t.TempDir()
	bin = filepath.Join(dir, "specter")
	bodyPath = filepath.Join(dir, "coverage-body.json")
	logPath = filepath.Join(dir, "invocations.log")
	script := "#!/bin/sh\n" +
		"log='" + logPath + "'\n" +
		"body='" + bodyPath + "'\n" +
		"if [ \"$1\" = coverage ] && [ -f \"$body\" ]; then\n" +
		"  for a in \"$@\"; do\n" +
		"    case \"$a\" in --json|--json=*)\n" +
		"      printf 'crafted argv=%s\\n' \"$*\" >> \"$log\"\n" +
		"      cat \"$body\"\n" +
		"      exit 0;;\n" +
		"    esac\n" +
		"  done\n" +
		"fi\n" +
		"printf 'passthrough argv=%s\\n' \"$*\" >> \"$log\"\n" +
		"exec '" + specterBin + "' \"$@\"\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		setupFatal(t, err)
	}
	return bin, bodyPath, logPath
}

// @ac AC-21
func TestRegress_CoverageReportThatMeasuresNothingIsUnavailable(t *testing.T) {
	bodies := []struct{ name, body string }{
		{"entries-null", `{"entries":null}`},
		{"entries-empty-with-specs", `{"entries":[]}`},
		{"entries-one-empty-object", `{"entries":[{}]}`},
		{"no-entries-key", `{}`},
	}
	for _, b := range bodies {
		t.Run("spec-release-gate/AC-21/regress/crafted-coverage-json/"+b.name, func(t *testing.T) {
			t.Parallel()
			root := completeProject().build(t)
			bin, bodyPath, logPath := coverageBodyWrapper(t)
			writeFile(t, bodyPath, b.body+"\n")
			r := runGate(t, root, gateOpts{binary: bin})

			wantGateFailed(t, r)
			causes := withPrefix(r, "coverage: unavailable: ")
			if len(causes) != 1 || strings.TrimSpace(causes[0]) == "" {
				t.Errorf("want one `coverage: unavailable: <cause>` line with a cause, got %v:\n%s", causes, r)
			}
			if hasLine(r, "coverage: complete") {
				t.Errorf("printed `coverage: complete` for the report %s:\n%s", b.body, r)
			}
			if hasLine(r, "all ACs covered") {
				t.Errorf("printed the all-covered line for the report %s:\n%s", b.body, r)
			}
			for _, p := range []string{"uncovered: ", "mode: ", "permissive: "} {
				if got := withPrefix(r, p); len(got) != 0 {
					t.Errorf("printed %q lines %v with no valid report:\n%s", p, got, r)
				}
			}
			wantStage(t, r, "coverage --strict", "fail")
			for _, s := range []string{"field check", "check --concrete --strict", "go test", "jest", "ingest"} {
				wantStage(t, r, s, "pass")
			}
			crafted := 0
			for _, l := range readLog(t, logPath) {
				if strings.HasPrefix(l, "crafted ") {
					crafted++
				}
			}
			if crafted == 0 {
				t.Errorf("the gate made no `coverage` call with --json, so the crafted report was never served; log:\n%s",
					strings.Join(readLog(t, logPath), "\n"))
			}
		})
	}

	// Control: the same wrapper with no body file passes every call through,
	// and the complete fixture passes as AC-22 expects. The wrapper itself
	// does not cause the failures above.
	t.Run("spec-release-gate/AC-21/regress/crafted-coverage-json/control-passthrough-passes", func(t *testing.T) {
		t.Parallel()
		root := completeProject().build(t)
		bin, _, logPath := coverageBodyWrapper(t)
		r := runGate(t, root, gateOpts{binary: bin})

		if r.code != 0 || lastLine(r) != "release-gate: PASS" {
			t.Errorf("want exit 0 and `release-gate: PASS` through the passthrough wrapper:\n%s", r)
		}
		if !hasLine(r, "coverage: complete") {
			t.Errorf("no `coverage: complete` line:\n%s", r)
		}
		if !hasLine(r, "all ACs covered") {
			t.Errorf("no `all ACs covered` line:\n%s", r)
		}
		wantStage(t, r, "coverage --strict", "pass")
		if len(readLog(t, logPath)) == 0 {
			t.Errorf("the gate never ran the --binary it was given:\n%s", r)
		}
	})
}
