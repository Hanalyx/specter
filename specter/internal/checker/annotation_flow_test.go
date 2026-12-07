// @spec spec-check
package checker_test

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/ingest"
)

type flowXMLCase struct {
	Name      string  `json:"name" xml:"name,attr"`
	Classname string  `json:"classname" xml:"classname,attr"`
	Out       *string `json:"system_out" xml:"system-out"`
	Err       *string `json:"system_err" xml:"system-err"`
}
type flowXMLSuite struct {
	Name string  `json:"name" xml:"name,attr"`
	Out  *string `json:"system_out" xml:"system-out"`
	Err  *string `json:"system_err" xml:"system-err"`
}
type flowFixture struct {
	TargetPair  []string       `json:"target_pair"`
	XMLCases    []flowXMLCase  `json:"expected_xml_cases"`
	XMLSuites   []flowXMLSuite `json:"expected_xml_suites"`
	Name        string         `json:"name"`
	AC          int            `json:"ac"`
	File        string         `json:"file"`
	Source      string         `json:"source"`
	Report      string         `json:"report"`
	Format      string         `json:"format"`
	Pairs       [][]string     `json:"pairs"`
	Diagnostics []struct {
		Kind     string `json:"kind"`
		Severity string `json:"severity"`
		Line     int    `json:"line"`
	} `json:"diagnostics"`
	Scanned      int  `json:"scanned"`
	Dropped      int  `json:"dropped"`
	SuiteMarkers bool `json:"suite_markers"`
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74
func flowFixtures(t *testing.T) (string, []flowFixture) {
	t.Helper()
	root := filepath.Join("..", "..", "testdata", "annotation", "flow")
	b, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []flowFixture `json:"cases"`
	}
	if err = json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cases) != 75 {
		t.Fatalf("fixture inventory=%d want 75", len(doc.Cases))
	}
	return root, doc.Cases
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74
func TestAnnotationFlowProjection(t *testing.T) {
	root, cases := flowFixtures(t)
	for _, c := range cases {
		if len(c.TargetPair) != 2 {
			t.Fatalf("invalid source target pair for %s: %v", c.Name, c.TargetPair)
		}
		t.Run(fmt.Sprintf("spec-check/AC-%d/%s", c.AC, c.Name), func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join(root, c.Source))
			if err != nil {
				t.Fatal(err)
			}
			ds := checker.CheckUnreachableAnnotations(map[string]string{c.File: string(source)}, "threshold")
			if len(ds) != len(c.Diagnostics) {
				t.Errorf("diagnostic count=%d want %d: %+v", len(ds), len(c.Diagnostics), ds)
			}
			coordinate := regexp.MustCompile("^" + regexp.QuoteMeta(c.File) + `:([0-9]+)\b`)
			for i, want := range c.Diagnostics {
				if i >= len(ds) {
					break
				}
				got := ds[i]
				if got.Kind != want.Kind || got.Severity != want.Severity {
					t.Errorf("diagnostic %d=%s/%s want %s/%s", i, got.Kind, got.Severity, want.Kind, want.Severity)
				}
				match := coordinate.FindStringSubmatch(got.Message)
				line := 0
				if len(match) == 2 {
					line, _ = strconv.Atoi(match[1])
				}
				if line != want.Line {
					t.Errorf("coordinate in %q want %s:%d", got.Message, c.File, want.Line)
				}
				if !regexp.MustCompile(`(?:^|[^A-Za-z0-9-])AC-01(?:$|[^A-Za-z0-9-])`).MatchString(got.Message) {
					t.Errorf("message loses AC: %q", got.Message)
				}
				if want.Kind == "unreachable_annotation" && !regexp.MustCompile(`(?:^|[^A-Za-z0-9/-])`+regexp.QuoteMeta(strings.Join(c.TargetPair, "/"))+`(?:$|[^A-Za-z0-9/-])`).MatchString(got.Message) {
					t.Errorf("definite message loses target pair %s: %q", strings.Join(c.TargetPair, "/"), got.Message)
				}
				if want.Kind == "unreachable_annotation_unknown" && !strings.Contains(got.Message, "static reachability cannot be determined") {
					t.Errorf("unknown message=%q", got.Message)
				}
			}
		})
	}
}

// @ac AC-69 AC-70 AC-71 AC-72 AC-73 AC-74
func TestAnnotationFlowSavedReports(t *testing.T) {
	root, cases := flowFixtures(t)
	for _, c := range cases {
		if len(c.TargetPair) != 2 {
			t.Fatalf("invalid source target pair for %s: %v", c.Name, c.TargetPair)
		}
		t.Run(fmt.Sprintf("spec-check/AC-%d/%s", c.AC, c.Name), func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, c.Report))
			if err != nil {
				t.Fatal(err)
			}
			var results []ingest.TestResult
			var scanned int
			var dropped []string
			if c.Format == "go" {
				results, scanned, dropped, err = ingest.ParseGoTestStats(raw)
			} else if c.Format == "junit" {
				results, scanned, dropped, err = ingest.ParseJUnitStats(raw)
			} else {
				t.Fatalf("unknown report format %q", c.Format)
			}
			if err != nil {
				t.Fatal(err)
			}
			pairs := make([][]string, 0, len(results))
			for _, r := range results {
				pairs = append(pairs, []string{r.SpecID, r.ACID})
			}
			if !reflect.DeepEqual(pairs, c.Pairs) {
				t.Errorf("ordered parser pairs=%v want %v", pairs, c.Pairs)
			}
			if scanned != c.Scanned || len(dropped) != c.Dropped {
				t.Errorf("scanned/dropped=%d/%d want %d/%d", scanned, len(dropped), c.Scanned, c.Dropped)
			}
			if c.Format == "junit" {
				var xmlDoc struct {
					Suites []struct {
						Name  string        `xml:"name,attr"`
						Out   *string       `xml:"system-out"`
						Err   *string       `xml:"system-err"`
						Cases []flowXMLCase `xml:"testcase"`
					} `xml:"testsuite"`
				}
				if err = xml.Unmarshal(raw, &xmlDoc); err != nil {
					t.Fatal(err)
				}
				gotCases := []flowXMLCase{}
				gotSuites := []flowXMLSuite{}
				for _, suite := range xmlDoc.Suites {
					gotCases = append(gotCases, suite.Cases...)
					gotSuites = append(gotSuites, flowXMLSuite{Name: suite.Name, Out: suite.Out, Err: suite.Err})
				}
				if !reflect.DeepEqual(gotCases, c.XMLCases) {
					t.Errorf("raw testcase names/classnames/channels changed: got %#v want %#v", gotCases, c.XMLCases)
				}
				if !reflect.DeepEqual(gotSuites, c.XMLSuites) {
					t.Errorf("raw suite names/channels changed: got %#v want %#v", gotSuites, c.XMLSuites)
				}
			}
			if c.AC == 69 {
				var doc struct {
					Suites []struct {
						Out   string `xml:"system-out"`
						Cases []struct {
							Out *string `xml:"system-out"`
							Err *string `xml:"system-err"`
						} `xml:"testcase"`
					} `xml:"testsuite"`
				}
				if err = xml.Unmarshal(raw, &doc); err != nil {
					t.Fatal(err)
				}
				suiteOutput := ""
				records := 0
				for _, suite := range doc.Suites {
					suiteOutput += suite.Out
					for _, record := range suite.Cases {
						records++
						if record.Out != nil || record.Err != nil {
							t.Errorf("Jest testcase unexpectedly contains output: %+v", record)
						}
					}
				}
				if records != c.Scanned {
					t.Errorf("raw testcase count=%d want %d", records, c.Scanned)
				}
				spec := strings.Contains(suiteOutput, "@spec flow-spec")
				ac := strings.Contains(suiteOutput, "@ac AC-01")
				if spec != c.SuiteMarkers || ac != c.SuiteMarkers {
					t.Errorf("suite marker presence=%t/%t want both %t", spec, ac, c.SuiteMarkers)
				}
			}
		})
	}
}
