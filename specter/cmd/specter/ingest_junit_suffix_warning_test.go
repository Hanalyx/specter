package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// @spec spec-ingest
// @ac AC-30
// @ac AC-34
// @ac AC-35
func TestIngestSuffixWarningArtifacts(t *testing.T) { suffixArtifactChecks(t, "AC-30") }

// @spec spec-ingest
// @ac AC-34
func TestIngestSuffixWarningGoIsolation(t *testing.T) { suffixArtifactChecks(t, "AC-34") }

// @spec spec-ingest
// @ac AC-35
func TestIngestSuffixWarningPreservedOutputs(t *testing.T) { suffixArtifactChecks(t, "AC-35") }
func suffixArtifactChecks(t *testing.T, ac string) {
	t.Run("spec-ingest/"+ac+"/frozen exports and coverage", func(t *testing.T) {
		fixture, err := filepath.Abs("../../testdata/ingest-go-suffix-warning")
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		for _, name := range []string{"junit.xml", "go.json", "dup_test.go", "specter.yaml", "specs/user-create.spec.yaml"} {
			data := suffixRead(t, filepath.Join(fixture, name))
			suffixWrite(t, dir, name, data)
		}
		warning := suffixWarning("TestDup/user-create/AC-03#01")
		cases := []struct {
			label   string
			args    []string
			warn    bool
			prefill string
		}{
			{"junit", []string{"--junit", "junit.xml"}, true, ""},
			{"go-test", []string{"--go-test", "go.json"}, false, ""},
			{"junit-stream", []string{"--junit", "junit.xml", "--stream", "unit"}, true, ""},
			{"go-test-stream", []string{"--go-test", "go.json", "--stream", "unit"}, false, ""},
			{"combined-unlabeled", []string{"--junit", "junit.xml", "--go-test", "go.json"}, true, ""},
			{"combined", []string{"--junit", "junit.xml", "--go-test", "go.json", "--stream", "unit"}, true, ""},
			{"verbose", []string{"--junit", "junit.xml", "--verbose"}, true, ""},
			{"merge-junit", []string{"--merge", "junit-stream.json", "--merge", "go-test-stream.json"}, false, ""},
			{"merge-go-test", []string{"--merge", "go-test-stream.json", "--merge", "junit-stream.json"}, false, ""},
			{"merge-prefilled-junit", []string{"--merge", "junit-stream.json", "--merge", "go-test-stream.json"}, false, `{"results":[{"spec_id":"other","ac_id":"AC-01","status":"passed","passed":true}]}`},
			{"merge-prefilled-go-test", []string{"--merge", "go-test-stream.json", "--merge", "junit-stream.json"}, false, `{"results":[{"spec_id":"other","ac_id":"AC-01","status":"passed","passed":true}]}`},
			{"accumulated", []string{"--junit", "junit.xml"}, true, `{"results":[{"spec_id":"user-create","ac_id":"AC-03","status":"failed","passed":false}]}`},
		}
		for _, tc := range cases {
			t.Run(tc.label, func(t *testing.T) {
				if tc.prefill != "" {
					suffixWrite(t, dir, tc.label+".json", tc.prefill)
				}
				args := append([]string{"ingest"}, tc.args...)
				args = append(args, "--output", tc.label+".json")
				out, stderr, code := runCLISplit(t, dir, args...)
				suffixEqual(t, "exit", fmt.Sprint(code)+"\n", suffixRead(t, filepath.Join(fixture, tc.label+".exit")))
				suffixEqual(t, "stdout", out, suffixRead(t, filepath.Join(fixture, tc.label+".stdout")))
				expected := suffixRead(t, filepath.Join(fixture, tc.label+".stderr"))
				if tc.warn {
					i := strings.Index(expected, "\n") + 1
					expected = expected[:i] + warning + expected[i:]
				}
				suffixEqual(t, "stderr", stderr, expected)
				data := suffixRead(t, filepath.Join(dir, tc.label+".json"))
				passed := tc.label == "junit" || tc.label == "junit-stream" || tc.label == "accumulated" || tc.label == "verbose"
				checkSuffixArtifact(t, dir, filepath.Join(fixture, tc.label+".json"), data, passed)
			})
		}
		// Default output receives the same JUnit bytes, replacing a failed prior row.
		suffixWrite(t, dir, ".specter-results.json", `{"results":[{"spec_id":"user-create","ac_id":"AC-03","status":"failed","passed":false}]}`)
		out, se, code := runCLISplit(t, dir, "ingest", "--junit", "junit.xml")
		suffixEqual(t, "default exit", fmt.Sprint(code), "0")
		suffixEqual(t, "default stdout", out, "Wrote 1 result entries to .specter-results.json\n")
		suffixEqual(t, "default stderr", se, suffixRead(t, filepath.Join(fixture, "junit.stderr"))+warning)
		checkSuffixArtifact(t, dir, filepath.Join(fixture, "junit.json"), suffixRead(t, filepath.Join(dir, ".specter-results.json")), true)
		extra := suffixRead(t, filepath.Join(dir, "go.json")) + "{\"Action\":\"fail\",\"Package\":\"p\",\"Test\":\"a/AC-01#001\"}\n{\"Action\":\"fail\",\"Package\":\"p\",\"Test\":\"test_x[AC-01#01]\"}\n"
		suffixWrite(t, dir, "extra.json", extra)
		_, se, code = runCLISplit(t, dir, "ingest", "--junit", "junit.xml", "--go-test", "extra.json", "--output", "extra-results.json")
		suffixEqual(t, "extra exit", fmt.Sprint(code), "0")
		suffixEqual(t, "extra stderr", se, "Scanned 8 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 5 with no runner-visible annotation.\n"+warning)
		checkSuffixArtifact(t, dir, filepath.Join(fixture, "go-test.json"), suffixRead(t, filepath.Join(dir, "extra-results.json")), false)
	})
}

// The frozen result bytes pin the runner status. Exercise both artifacts with
// the current coverage binary so new coverage fields do not invalidate ingest.
func checkSuffixArtifact(t *testing.T, dir, baselinePath, actual string, passed bool) {
	t.Helper()
	baseline := suffixRead(t, baselinePath)
	suffixEqual(t, "result bytes", actual, baseline)
	runCoverage := func(results string) (string, string, int) {
		suffixWrite(t, dir, ".specter-results.json", results)
		return runCLISplit(t, dir, "coverage", "--strict", "--json", "--tests", "*_test.go")
	}
	wantOut, wantErr, wantExit := runCoverage(baseline)
	out, stderr, exit := runCoverage(actual)
	suffixEqual(t, "coverage stdout", out, wantOut)
	suffixEqual(t, "coverage stderr", stderr, wantErr)
	if exit != wantExit {
		t.Errorf("coverage exit %d differs from baseline results exit %d", exit, wantExit)
	}

	var report struct {
		Entries []struct {
			SpecID      string   `json:"spec_id"`
			CoveragePct *float64 `json:"coverage_pct"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	pct, code := 0.0, 1
	if passed {
		pct, code = 100, 0
	}
	if len(report.Entries) != 1 || report.Entries[0].SpecID != "user-create" || report.Entries[0].CoveragePct == nil {
		t.Fatalf("expected a coverage percentage for user-create, got %s", out)
	}
	if got := *report.Entries[0].CoveragePct; got != pct || exit != code {
		t.Errorf("coverage %.1f%%, exit %d; want %.1f%%, exit %d", got, exit, pct, code)
	}
}

func suffixRead(t *testing.T, p string) string {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func suffixWrite(t *testing.T, d, n, s string) {
	t.Helper()
	p := filepath.Join(d, n)
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(s), 0644); e != nil {
		t.Fatal(e)
	}
}
func suffixEqual(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s mismatch\ngot: %q\nwant: %q", label, got, want)
	}
}
func suffixWarning(name string) string {
	return "Warning: dropped JUnit testcase " + strconv.Quote(name) + " has a Go-style duplicate suffix; ingest the original Go JSON with --go-test (go test -json or gotestsum --jsonfile output).\n"
}
func suffixXML(names []string) string {
	var b strings.Builder
	b.WriteString("<testsuites><testsuite>")
	for _, n := range names {
		b.WriteString("<testcase name=\"")
		_ = xml.EscapeText(&b, []byte(n))
		b.WriteString("\"/>")
	}
	b.WriteString("</testsuite></testsuites>")
	return b.String()
}

// @spec spec-ingest
// @ac AC-31
func TestIngestSuffixWarningSelection(t *testing.T) {
	names := []string{"a/AC-01#01", "a/AC-01#99", "a/AC-01#100", "a/AC-01#01#02", "TestX/a#01/AC-01", "a/AC-01#001", "a/AC-01#00", "a/AC-01#1", "a/AC-01#01x", "a/AC-01", "test_x[AC-01#01]", "a/AC-01#01/b/AC-02", "a/AC-01#01", "a/AC-01#01"}
	for i, n := range names {
		t.Run(fmt.Sprintf("spec-ingest/AC-31/row-%02d", i), func(t *testing.T) {
			d := t.TempDir()
			body := ""
			class := ""
			if i == 12 {
				class = ` classname="keep/AC-02"`
			}
			if i == 13 {
				body = "<system-out>// @spec keep\n// @ac AC-02</system-out>"
			}
			suffixWrite(t, d, "case.xml", `<testsuites><testsuite><testcase name="`+n+`"`+class+`><failure/>`+body+`</testcase></testsuite></testsuites>`)
			out, se, c := runCLISplit(t, d, "ingest", "--junit", "case.xml")
			kept := i == 9 || i >= 11
			extracted, dropped := 0, 1
			if kept {
				extracted, dropped = 1, 0
			}
			want := fmt.Sprintf("Scanned 1 test cases; extracted %d (spec_id, ac_id) pairs; dropped %d with no runner-visible annotation.\n", extracted, dropped)
			if i < 5 {
				want += suffixWarning(n)
			}
			suffixEqual(t, "stderr", se, want)
			suffixEqual(t, "exit", fmt.Sprint(c), "0")
			suffixEqual(t, "stdout", out, fmt.Sprintf("Wrote %d result entries to .specter-results.json\n", extracted))
			result := "{\n  \"results\": []\n}"
			if kept {
				spec, ac := "a", "AC-01"
				if i == 11 {
					spec, ac = "b", "AC-02"
				}
				if i >= 12 {
					spec, ac = "keep", "AC-02"
				}
				result = fmt.Sprintf("{\n  \"results\": [\n    {\n      \"spec_id\": %q,\n      \"ac_id\": %q,\n      \"status\": \"failed\",\n      \"passed\": false\n    }\n  ]\n}", spec, ac)
			}
			suffixEqual(t, "results", suffixRead(t, filepath.Join(d, ".specter-results.json")), result)
		})
	}
}

// @spec spec-ingest
// @ac AC-32
// @ac AC-33
func TestIngestSuffixWarningCapAndQuote(t *testing.T) { suffixCapChecks(t, "AC-32") }

// @spec spec-ingest
// @ac AC-33
func TestIngestSuffixWarningQuoteAndVerbose(t *testing.T) { suffixCapChecks(t, "AC-33") }
func suffixCapChecks(t *testing.T, ac string) {
	all := []string{"z/AC-01#01", "a/AC-01#01", "z/AC-01#01", "b/AC-01#01", "c/AC-01#01", "d/AC-01#01", "e/AC-01#01"}
	for _, n := range []int{0, 1, 5, 6, 7, 8, 9} {
		t.Run(fmt.Sprintf("spec-ingest/%s/case-%d", ac, n), func(t *testing.T) {
			names := append([]string{}, all...)
			if n <= 7 {
				names = names[:n]
			}
			if n == 8 {
				names = append(append([]string{}, all[:3]...), all[:3]...)
			}
			if n == 9 {
				names = []string{"line\nquote\"\\/a/AC-01#01"}
			}
			for _, verbose := range []bool{false, true} {
				d := t.TempDir()
				args := []string{"ingest"}
				inputNames := append(append([]string{}, names...), "Plain")
				if n == 9 {
					inputNames = append([]string{}, names...)
				}
				if n == 7 || n == 8 {
					suffixWrite(t, d, "first.xml", suffixXML(names[:3]))
					suffixWrite(t, d, "second.xml", suffixXML(append(append([]string{}, names[3:]...), "Plain")))
					args = append(args, "--junit", "first.xml", "--junit", "second.xml")
				} else {
					suffixWrite(t, d, "case.xml", suffixXML(inputNames))
					args = append(args, "--junit", "case.xml")
				}
				if n == 8 { // Repeat the same file, then a plain case, to retain duplicate occurrences.
					suffixWrite(t, d, "plain.xml", suffixXML([]string{"Plain"}))
					args = []string{"ingest", "--junit", "first.xml", "--junit", "first.xml", "--junit", "plain.xml"}
				}
				if verbose {
					args = append(args, "--verbose")
				}
				out, se, c := runCLISplit(t, d, args...)
				want := fmt.Sprintf("Scanned %d test cases; extracted 0 (spec_id, ac_id) pairs; dropped %d with no runner-visible annotation.\n", len(inputNames), len(inputNames))
				switch n {
				case 7:
					want += "warn: input \"first.xml\" scanned 3 test cases; extracted 0 results\n"
					want += "warn: input \"second.xml\" scanned 5 test cases; extracted 0 results\n"
				case 8:
					want += "warn: input \"first.xml\" scanned 3 test cases; extracted 0 results\n"
					want += "warn: input \"first.xml\" scanned 3 test cases; extracted 0 results\n"
					want += "warn: input \"plain.xml\" scanned 1 test cases; extracted 0 results\n"
				}
				for i, name := range names {
					if i < 5 {
						want += suffixWarning(name)
					}
				}
				omitted := len(names) - 5
				if omitted == 1 {
					want += "Warning: 1 additional JUnit duplicate-suffix warning omitted.\n"
				} else if omitted > 1 {
					want += fmt.Sprintf("Warning: %d additional JUnit duplicate-suffix warnings omitted.\n", omitted)
				}
				if verbose {
					for _, name := range inputNames {
						want += "  dropped: " + name + " — no (spec_id, ac_id) pair found in name, classname, or output\n"
					}
				}
				suffixEqual(t, "stderr", se, want)
				suffixEqual(t, "stdout", out, "Wrote 0 result entries to .specter-results.json\n")
				suffixEqual(t, "exit", fmt.Sprint(c), "0")
				suffixEqual(t, "results", suffixRead(t, filepath.Join(d, ".specter-results.json")), "{\n  \"results\": []\n}")
			}
		})
	}
}
