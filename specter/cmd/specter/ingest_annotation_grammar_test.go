// @spec spec-ingest
package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func annotationRunnerFile(format string, indices []int, silent bool) string {
	names := []string{"First", "Second", "Missing"}
	bodies := []string{"// @spec aa\n// @ac AC-01 AC-02 AC-02 AC-03", "// @spec aa\n// @ac AC-02", "// @spec aa\n// @ac AC-1"}
	var b bytes.Buffer
	if format == "junit" {
		b.WriteString("<testsuite>")
	}
	for _, i := range indices {
		if format == "junit" {
			fmt.Fprintf(&b, `<testcase name="%s"><system-out>`, names[i])
			_ = xml.EscapeText(&b, []byte(bodies[i]))
			b.WriteString("</system-out>")
			if i == 1 {
				b.WriteString("<failure/>")
			}
			b.WriteString("</testcase>")
		} else {
			_ = json.NewEncoder(&b).Encode(map[string]string{"Action": "output", "Package": "p", "Test": names[i], "Output": bodies[i]})
			action := "pass"
			if i == 1 {
				action = "fail"
			}
			_ = json.NewEncoder(&b).Encode(map[string]string{"Action": action, "Package": "p", "Test": names[i]})
		}
	}
	if format == "junit" {
		b.WriteString("</testsuite>")
	} else if silent {
		_ = json.NewEncoder(&b).Encode(map[string]string{"Action": "fail", "Package": "silent"})
	}
	return b.String()
}

type annotationArtifact struct {
	Results []struct {
		SpecID string `json:"spec_id"`
		ACID   string `json:"ac_id"`
		Status string `json:"status"`
		Passed bool   `json:"passed"`
		Stream string `json:"stream"`
	} `json:"results"`
	Streams []struct {
		Name      string `json:"name"`
		Scanned   int    `json:"scanned"`
		Extracted int    `json:"extracted"`
		Silent    int    `json:"zero_test_event_packages"`
	} `json:"streams"`
}

// @ac AC-24
func TestIngestGrammarInvocationCounts(t *testing.T) {
	for _, format := range []string{"junit", "go-test"} {
		for _, mode := range []string{"single", "first-only", "repeated-flags", "replace-existing"} {
			t.Run("spec-ingest/AC-24/"+format+"/"+mode, func(t *testing.T) {
				dir := t.TempDir()
				out := filepath.Join(dir, "results.json")
				args := []string{"ingest", "--stream", "unit", "--output", out}
				groups := [][]int{{0, 1, 2}}
				if mode == "first-only" {
					groups = [][]int{{0}}
				}
				if mode == "repeated-flags" {
					groups = [][]int{{0}, {1}, {2}}
				}
				for i, group := range groups {
					path := writeFixture(t, dir, fmt.Sprintf("runner-%d.txt", i), annotationRunnerFile(format, group, mode != "first-only" && i == len(groups)-1))
					args = append(args, "--"+format, path)
				}
				if mode == "replace-existing" {
					writeFixture(t, dir, "results.json", `{"streams":[{"name":"unit","scanned":99,"extracted":1,"zero_test_event_packages":0}],"results":[{"spec_id":"old-spec","ac_id":"AC-99","status":"passed","passed":true,"stream":"unit"}]}`)
				}
				_, stderr, code := runCLISplit(t, dir, args...)
				if code != 0 {
					t.Fatalf("ingest exit %d: %s", code, stderr)
				}
				scanned, dropped, silent := 3, 1, 0
				if format == "go-test" {
					silent = 1
				}
				if mode == "first-only" {
					scanned, dropped, silent = 1, 0, 0
				}
				wantSummary := fmt.Sprintf("Scanned %d test cases; extracted 3 (spec_id, ac_id) pairs; dropped %d with no runner-visible annotation.", scanned, dropped)
				if strings.Count(stderr, wantSummary) != 1 {
					t.Errorf("stderr = %q; want exactly one %q", stderr, wantSummary)
				}
				data, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				var artifact annotationArtifact
				if err := json.Unmarshal(data, &artifact); err != nil {
					t.Fatal(err)
				}
				if len(artifact.Streams) != 1 {
					t.Errorf("streams = %#v; want one", artifact.Streams)
				} else {
					s := artifact.Streams[0]
					if s.Name != "unit" || s.Scanned != scanned || s.Extracted != 3 || s.Silent != silent {
						t.Errorf("stream = %#v; want unit/%d/3/%d", s, scanned, silent)
					}
				}
				var rows [][5]string
				for _, r := range artifact.Results {
					rows = append(rows, [5]string{r.SpecID, r.ACID, r.Status, fmt.Sprint(r.Passed), r.Stream})
				}
				status, passed := "failed", "false"
				if mode == "first-only" {
					status, passed = "passed", "true"
				}
				want := [][5]string{{"aa", "AC-01", "passed", "true", "unit"}, {"aa", "AC-02", status, passed, "unit"}, {"aa", "AC-03", "passed", "true", "unit"}}
				if !reflect.DeepEqual(rows, want) {
					t.Errorf("rows = %#v; want %#v", rows, want)
				}
			})
		}
	}
}

// @ac AC-23
func TestIngestGrammarSeparateFileIsolation(t *testing.T) {
	t.Run("spec-ingest/AC-23/output cannot cross runner file boundary", func(t *testing.T) {
		dir := t.TempDir()
		a := writeFixture(t, dir, "a.json", "{\"Action\":\"output\",\"Package\":\"p\",\"Test\":\"T\",\"Output\":\"// @spec aa\"}\n")
		b := writeFixture(t, dir, "b.json", "{\"Action\":\"output\",\"Package\":\"p\",\"Test\":\"T\",\"Output\":\"// @ac AC-01\"}\n{\"Action\":\"pass\",\"Package\":\"p\",\"Test\":\"T\"}\n")
		out := filepath.Join(dir, "isolated.json")
		_, stderr, code := runCLISplit(t, dir, "ingest", "--go-test", a, "--go-test", b, "--output", out)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		if !strings.Contains(stderr, "Scanned 1 test cases; extracted 0 (spec_id, ac_id) pairs; dropped 1 with no runner-visible annotation.") {
			t.Errorf("summary: %s", stderr)
		}
		if got := readArtifact(t, out); len(got.Results) != 0 {
			t.Errorf("cross-file results: %#v", got.Results)
		}
		// A complete body in one file is the positive control for this refusal.
		c := writeFixture(t, dir, "complete.json", annotationRunnerFile("go-test", []int{1}, false))
		_, stderr, code = runCLISplit(t, dir, "ingest", "--go-test", c, "--output", out)
		if code != 0 {
			t.Fatalf("control exit %d: %s", code, stderr)
		}
		got := readArtifact(t, out)
		if len(got.Results) != 1 || got.Results[0].SpecID != "aa" || got.Results[0].ACID != "AC-02" {
			t.Errorf("control results = %#v", got.Results)
		}
	})
}
