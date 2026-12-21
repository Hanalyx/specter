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

const suffixFixture = "../../testdata/ingest-go-suffix-warning"

// @spec spec-ingest
// @ac AC-30
// @ac AC-34
// @ac AC-35
func TestIngestSuffixWarningArtifacts(t *testing.T) {
	t.Run("spec-ingest/AC-30/frozen exports and coverage", func(t *testing.T) {
		suffixEqual(t, "export exit", suffixRead(t, filepath.Join(suffixFixture, "export.exit")), "1\n")
		checkSingleExport(t, "--junit", "junit.xml", false)
		suffixArtifactChecks(t)
	})
	t.Run("spec-ingest/AC-34/Go alone retains the failed duplicate", func(t *testing.T) {
		checkSingleExport(t, "--go-test", "go.json", false)
	})
	t.Run("spec-ingest/AC-35/JUnit replaces a stale pass", func(t *testing.T) {
		checkSingleExport(t, "--junit", "junit.xml", true)
	})
}

func checkSingleExport(t *testing.T, flag, file string, stalePass bool) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{file, "dup_test.go", "specter.yaml", "specs/user-create.spec.yaml"} {
		suffixWrite(t, dir, name, suffixRead(t, filepath.Join(suffixFixture, name)))
	}
	if stalePass {
		suffixWrite(t, dir, "results.json", `{"results":[{"spec_id":"user-create","ac_id":"AC-03","status":"passed","passed":true}]}`)
	}
	out, stderr, code := runCLISplit(t, dir, "ingest", flag, file, "--output", "results.json")
	suffixEqual(t, "exit", fmt.Sprint(code), "0")
	suffixEqual(t, "stdout", out, "Wrote 1 result entries to results.json\n")
	suffixEqual(t, "stderr", stderr, "Scanned 3 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 1 with no runner-visible annotation.\n")
	checkSuffixArtifact(t, dir, filepath.Join(suffixFixture, "go-test.json"), suffixRead(t, filepath.Join(dir, "results.json")))
}

// @spec spec-ingest
// @ac AC-34
func TestIngestSuffixWarningGoIsolation(t *testing.T) {
	t.Run("spec-ingest/AC-34/frozen exports and coverage", func(t *testing.T) { suffixArtifactChecks(t) })
}

// @spec spec-ingest
// @ac AC-35
func TestIngestSuffixWarningPreservedOutputs(t *testing.T) {
	t.Run("spec-ingest/AC-35/frozen exports and coverage", func(t *testing.T) { suffixArtifactChecks(t) })
}

func suffixArtifactChecks(t *testing.T) {
	fixture, err := filepath.Abs(suffixFixture)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range []string{"junit.xml", "go.json", "dup_test.go", "specter.yaml", "specs/user-create.spec.yaml"} {
		data := suffixRead(t, filepath.Join(fixture, name))
		suffixWrite(t, dir, name, data)
	}
	single := "Scanned 3 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 1 with no runner-visible annotation.\n"
	combined := "Scanned 6 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 2 with no runner-visible annotation.\n"
	merged := "Merged 2 file(s) into 1 result entries across 1 stream(s).\n"
	cases := []struct {
		label, golden, stderr string
		args                  []string
		prefill               string
	}{
		{"junit", "go-test", single, []string{"--junit", "junit.xml"}, ""},
		{"go-test", "go-test", single, []string{"--go-test", "go.json"}, ""},
		{"junit-stream", "go-test-stream", single, []string{"--junit", "junit.xml", "--stream", "unit"}, ""},
		{"go-test-stream", "go-test-stream", single, []string{"--go-test", "go.json", "--stream", "unit"}, ""},
		{"combined-unlabeled", "combined-unlabeled", combined, []string{"--junit", "junit.xml", "--go-test", "go.json"}, ""},
		{"combined", "combined", combined, []string{"--junit", "junit.xml", "--go-test", "go.json", "--stream", "unit"}, ""},
		{"verbose", "go-test", single + "  dropped: TestDup — no (spec_id, ac_id) pair found in name, classname, or output\n", []string{"--junit", "junit.xml", "--verbose"}, ""},
		{"merge-junit", "merge-junit", merged, []string{"--merge", "junit-stream.json", "--merge", "go-test-stream.json"}, ""},
		{"merge-go-test", "merge-go-test", merged, []string{"--merge", "go-test-stream.json", "--merge", "junit-stream.json"}, ""},
		{"merge-prefilled-junit", "merge-prefilled-junit", merged, []string{"--merge", "junit-stream.json", "--merge", "go-test-stream.json"}, `{"results":[{"spec_id":"other","ac_id":"AC-01","status":"passed","passed":true}]}`},
		{"merge-prefilled-go-test", "merge-prefilled-go-test", merged, []string{"--merge", "go-test-stream.json", "--merge", "junit-stream.json"}, `{"results":[{"spec_id":"other","ac_id":"AC-01","status":"passed","passed":true}]}`},
		{"accumulated", "go-test", single, []string{"--junit", "junit.xml"}, `{"results":[{"spec_id":"user-create","ac_id":"AC-03","status":"failed","passed":false}]}`},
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
			suffixEqual(t, "stderr", stderr, tc.stderr)
			data := suffixRead(t, filepath.Join(dir, tc.label+".json"))
			checkSuffixArtifact(t, dir, filepath.Join(fixture, tc.golden+".json"), data)
		})
	}
	// Reingesting JUnit keeps the failure at the default output path.
	suffixWrite(t, dir, ".specter-results.json", `{"results":[{"spec_id":"user-create","ac_id":"AC-03","status":"failed","passed":false}]}`)
	out, se, code := runCLISplit(t, dir, "ingest", "--junit", "junit.xml")
	suffixEqual(t, "default exit", fmt.Sprint(code), "0")
	suffixEqual(t, "default stdout", out, "Wrote 1 result entries to .specter-results.json\n")
	suffixEqual(t, "default stderr", se, single)
	checkSuffixArtifact(t, dir, filepath.Join(fixture, "go-test.json"), suffixRead(t, filepath.Join(dir, ".specter-results.json")))
	extra := suffixRead(t, filepath.Join(dir, "go.json")) + "{\"Action\":\"fail\",\"Package\":\"p\",\"Test\":\"a/AC-01#001\"}\n{\"Action\":\"fail\",\"Package\":\"p\",\"Test\":\"test_x[AC-01#01]\"}\n"
	suffixWrite(t, dir, "extra.json", extra)
	_, se, code = runCLISplit(t, dir, "ingest", "--junit", "junit.xml", "--go-test", "extra.json", "--output", "extra-results.json")
	suffixEqual(t, "extra exit", fmt.Sprint(code), "0")
	suffixEqual(t, "extra stderr", se, "Scanned 8 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 4 with no runner-visible annotation.\n")
	checkSuffixArtifact(t, dir, filepath.Join(fixture, "go-test.json"), suffixRead(t, filepath.Join(dir, "extra-results.json")))
}

// The frozen result bytes pin the runner status. Exercise both artifacts with
// the current coverage binary so new coverage fields do not invalidate ingest.
func checkSuffixArtifact(t *testing.T, dir, baselinePath, actual string) {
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
	const pct, code = 0.0, 1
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
func TestIngestSuffixWarningCapAndQuote(t *testing.T) {
	t.Run("spec-ingest/AC-32", func(t *testing.T) { suffixCapChecks(t) })
	t.Run("spec-ingest/AC-33/quote decoded line feed", func(t *testing.T) {
		dir := t.TempDir()
		suffixWrite(t, dir, "case.xml", `<testsuite><testcase name="line&#10;quote&quot;\/a/AC-01#01"/></testsuite>`)
		_, stderr, code := runCLISplit(t, dir, "ingest", "--junit", "case.xml")
		suffixEqual(t, "exit", fmt.Sprint(code), "0")
		suffixEqual(t, "stderr", stderr, "Scanned 1 test cases; extracted 0 (spec_id, ac_id) pairs; dropped 1 with no runner-visible annotation.\n"+
			`Warning: dropped JUnit testcase "line\nquote\"\\/a/AC-01#01" has a Go-style duplicate suffix; ingest the original Go JSON with --go-test (go test -json or gotestsum --jsonfile output).`+"\n")
	})
}

// @spec spec-ingest
// @ac AC-33
func TestIngestSuffixWarningQuoteAndVerbose(t *testing.T) {
	t.Run("spec-ingest/AC-33", func(t *testing.T) { suffixCapChecks(t) })
}

func suffixCapChecks(t *testing.T) {
	all := []string{"z/AC-01#01", "a/AC-01#01", "z/AC-01#01", "b/AC-01#01", "c/AC-01#01", "d/AC-01#01", "e/AC-01#01"}
	for _, n := range []int{0, 1, 5, 6, 7, 8, 9} {
		t.Run(fmt.Sprintf("case-%d", n), func(t *testing.T) {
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

// @spec spec-ingest
// @ac AC-55
func TestJUnitDuplicateCannotBorrowFromAnotherInput(t *testing.T) {
	t.Run("spec-ingest/AC-55/input file boundary", func(t *testing.T) {
		dir := t.TempDir()
		const suite = `<testsuite><properties><property name="go.version" value="go1.27.3"/></properties>`
		suffixWrite(t, dir, "one.xml", suite+`<testcase name="T/cart/AC-01" classname="pkg"/></testsuite>`)
		suffixWrite(t, dir, "two.xml", suite+`<testcase name="T/cart/AC-01#01" classname="pkg"><failure/></testcase></testsuite>`)
		_, stderr, code := runCLISplit(t, dir, "ingest", "--junit", "one.xml", "--junit", "two.xml")
		if code != 0 || !strings.Contains(stderr, suffixWarning("T/cart/AC-01#01")) {
			t.Fatalf("ingest exit %d, stderr %s", code, stderr)
		}
		var doc struct{ Results []struct{ Status string } }
		err := json.Unmarshal([]byte(suffixRead(t, filepath.Join(dir, ".specter-results.json"))), &doc)
		if err != nil || len(doc.Results) != 1 || doc.Results[0].Status != "passed" {
			t.Fatalf("unexpected results: %+v, err %v", doc, err)
		}
	})
}
