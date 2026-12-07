// @spec spec-check
package checker_test

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/ingest"
)

type transportCase struct {
	Name      string     `json:"name" xml:"name,attr"`
	Classname string     `json:"classname" xml:"classname,attr"`
	Out       *string    `json:"system_out" xml:"system-out"`
	Err       *string    `json:"system_err" xml:"system-err"`
	Pairs     [][]string `json:"pairs" xml:"-"`
}
type transportSuite struct {
	Name  string          `json:"name" xml:"name,attr"`
	Out   *string         `json:"system_out" xml:"system-out"`
	Err   *string         `json:"system_err" xml:"system-err"`
	Cases []transportCase `json:"-" xml:"testcase"`
}

func transportPairs(results []ingest.TestResult) [][]string {
	pairs := [][]string{}
	for _, r := range results {
		pairs = append(pairs, []string{r.SpecID, r.ACID})
	}
	return pairs
}

// @ac AC-64
// @ac AC-65
func TestAnnotationMeasuredReporterTransport(t *testing.T) {
	t.Run("spec-check/AC-64/real channels and name priority", func(t *testing.T) {
		root := filepath.Join("..", "..", "testdata", "annotation", "transport")
		var manifest struct {
			Reports []struct {
				Path   string
				Suites []transportSuite
				Cases  []transportCase
			}
		}
		data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, &manifest); err != nil {
			t.Fatal(err)
		}
		if len(manifest.Reports) != 12 {
			t.Fatalf("report inventory %d", len(manifest.Reports))
		}
		count := 0
		for _, report := range manifest.Reports {
			t.Run(report.Path, func(t *testing.T) {
				raw, err := os.ReadFile(filepath.Join(root, report.Path))
				if err != nil {
					t.Fatal(err)
				}
				var doc struct {
					XMLName xml.Name
					Suites  []transportSuite `xml:"testsuite"`
				}
				if err = xml.Unmarshal(raw, &doc); err != nil {
					t.Fatal(err)
				}
				if doc.XMLName.Local == "testsuite" {
					var suite transportSuite
					if err = xml.Unmarshal(raw, &suite); err != nil {
						t.Fatal(err)
					}
					doc.Suites = []transportSuite{suite}
				}
				cases := []transportCase{}
				suites := []transportSuite{}
				for _, suite := range doc.Suites {
					cases = append(cases, suite.Cases...)
					suite.Cases = nil
					suites = append(suites, suite)
				}
				if !reflect.DeepEqual(suites, report.Suites) {
					t.Fatalf("raw suite fields changed: got %#v want %#v", suites, report.Suites)
				}
				if len(cases) != len(report.Cases) {
					t.Fatalf("testcase inventory %d/%d", len(cases), len(report.Cases))
				}
				allWant := [][]string{}
				for i, want := range report.Cases {
					count++
					got := cases[i]
					fields := want
					fields.Pairs = nil
					if !reflect.DeepEqual(got, fields) {
						t.Errorf("exact testcase %d fields: got %#v want %#v", i, got, fields)
					}
					// Extract an actual testcase subtree; no invented channel bytes or suite output.
					one, err := xml.Marshal(struct {
						XMLName xml.Name      `xml:"testsuite"`
						Case    transportCase `xml:"testcase"`
					}{Case: got})
					if err != nil {
						t.Fatal(err)
					}
					selected, err := ingest.ParseJUnit(one)
					if err != nil {
						t.Fatal(err)
					}
					if pairs := transportPairs(selected); !reflect.DeepEqual(pairs, want.Pairs) {
						t.Errorf("%s ordered pairs got %v want %v", want.Name, pairs, want.Pairs)
					}
					allWant = append(allWant, want.Pairs...)
				}
				selected, err := ingest.ParseJUnit(raw)
				if err != nil {
					t.Fatal(err)
				}
				if got := transportPairs(selected); !reflect.DeepEqual(got, allWant) {
					t.Errorf("complete report pairs got %v want %v", got, allWant)
				}
			})
		}
		if count != 126 {
			t.Fatalf("record inventory %d", count)
		}
	})
	t.Run("spec-check/AC-65/real Go record isolation", func(t *testing.T) {
		root := filepath.Join("..", "..", "testdata", "annotation", "transport", "go")
		raw, err := os.ReadFile(filepath.Join(root, "go.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		selected, err := ingest.ParseGoTest(raw)
		if err != nil {
			t.Fatal(err)
		}
		byName := map[string][][]string{}
		for _, r := range selected {
			byName[r.Name] = append(byName[r.Name], []string{r.SpecID, r.ACID})
		}
		want := map[string][][]string{"TestComplete": {{"transport-spec", "AC-01"}}, "TestName/transport-spec/AC-01": {{"transport-spec", "AC-01"}}}
		if !reflect.DeepEqual(byName, want) {
			t.Fatalf("complete Go stream pairs %v", byName)
		}
		source, err := os.ReadFile(filepath.Join(root, "transport_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		ds := checker.CheckUnreachableAnnotations(map[string]string{"transport_test.go": string(source)}, "zero-tolerance")
		if len(ds) != 2 {
			t.Fatalf("want only split parent and child diagnostics: %+v", ds)
		}
		for i, line := range []int{13, 17} {
			if ds[i].Kind != "unreachable_annotation" || !strings.Contains(ds[i].Message, fmt.Sprintf("transport_test.go:%d", line)) {
				t.Errorf("split record diagnostic %+v", ds[i])
			}
		}
	})
}

// @ac AC-64
// @ac AC-65
func TestAnnotationScriptTransportUnknownOccurrences(t *testing.T) {
	t.Run("spec-check/AC-65/each body occurrence and query is unknown", func(t *testing.T) {
		tsBodies := []string{}
		for _, method := range []string{"log", "info", "debug", "warn", "error"} {
			tsBodies = append(tsBodies, "console."+method+"('// @spec transport-spec'); console."+method+"('// @ac AC-01');")
		}
		tsBodies = append(tsBodies, "console.log('// @spec transport-spec'); console.warn('// @spec other-spec'); console.error('// @ac AC-02,AC-01;AC-01'); console.info('// @ac AC-01');", "console.log('// @spec other-spec'); console.log('// @spec transport-spec'); console.log('// @ac AC-02,AC-01;AC-01'); console.log('// @ac AC-01');", "console.log('// @spec transport-spec');", "console.log('// @ac AC-01');")
		pyBodies := []string{"print('// @spec transport-spec')\n    print('// @ac AC-01')", "logging.warning('// @spec transport-spec')\n    logging.warning('// @ac AC-01')", "warnings.warn('// @spec transport-spec')\n    warnings.warn('// @ac AC-01')", "receiver.warn('// @spec transport-spec')\n    receiver.warn('// @ac AC-01')", "print('// @spec transport-spec')\n    logging.warning('// @spec other-spec')\n    logging.warning('// @ac AC-02')\n    print('// @ac AC-01')", "print('// @spec transport-spec')\n    logging.warning('// @spec other-spec')\n    print('// @ac AC-01 AC-01')\n    logging.warning('// @ac AC-02 AC-02')\n    print('// @spec other-spec')\n    print('// @ac AC-02')", "print('// @spec transport-spec')", "print('// @ac AC-01')"}
		for _, lang := range []string{"ts", "py"} {
			bodies := tsBodies
			if lang == "py" {
				bodies = pyBodies
			}
			for i, body := range bodies {
				for _, pair := range []string{"transport-spec/AC-01", "other-spec/AC-02", "other-spec/AC-01"} {
					t.Run(fmt.Sprintf("%s/%d/%s", lang, i, pair), func(t *testing.T) {
						parts := strings.Split(pair, "/")
						file := "transport.test.ts"
						source := "// @spec " + parts[0] + "\n// @ac " + parts[1] + " " + parts[1] + "\ntest('neutral', () => {\n" + body + "\n});\n"
						if lang == "py" {
							file = "test_transport.py"
							source = "# @spec " + parts[0] + "\n# @ac " + parts[1] + " " + parts[1] + "\ndef test_neutral():\n    " + body + "\n"
						}
						ds := checker.CheckUnreachableAnnotations(map[string]string{file: source}, "zero-tolerance")
						if len(ds) != 2 {
							t.Fatalf("want two unknown source occurrences got %+v", ds)
						}
						for _, d := range ds {
							if d.Kind != "unreachable_annotation_unknown" || d.Severity != "warning" || !strings.Contains(d.Message, file+":2") {
								t.Errorf("want unknown warning at duplicate line: %+v", d)
							}
						}
					})
				}
			}
		}
	})
}

// @ac AC-66
func TestAnnotationTransportNamePriority(t *testing.T) {
	t.Run("spec-check/AC-66/supported and unsupported names", func(t *testing.T) {
		for _, body := range []string{"console.warn('// @spec other-spec'); console.error('// @ac AC-02');", "console.log(value);"} {
			for _, title := range []string{"transport-spec/AC-01", "other-spec/AC-02", "neutral"} {
				want := ""
				if title == "other-spec/AC-02" {
					want = "unreachable_annotation"
				}
				if title == "neutral" {
					want = "unreachable_annotation_unknown"
				}
				source := "// @spec transport-spec\n// @ac AC-01\ntest('" + title + "', () => {\n" + body + "\n});\n"
				s5BoundaryAssert(t, s5BoundaryCase{file: "transport.test.ts", source: source, kind: want, target: "transport-spec/AC-01", line: 2})
				inherited := "// @spec transport-spec\ndescribe('transport-spec/AC-01', () => {\n// @ac AC-01\ntest('" + title + "', () => {\n" + body + "\n});\n});\n"
				s5BoundaryAssert(t, s5BoundaryCase{file: "transport.test.ts", source: inherited, line: 3})
				for _, modifier := range []string{"skip", "only", "each"} {
					modified := strings.Replace(source, "test(", "test."+modifier+"(", 1)
					s5BoundaryAssert(t, s5BoundaryCase{file: "transport.test.ts", source: modified, kind: "unreachable_annotation_unknown", line: 2})
				}
			}
		}
		s5ReachSource(t, "transport_test.go", "package p\nfunc TestActual(t *testing.T){t.Run(\"transport-spec/AC-01\",func(t *testing.T){\n// @spec transport-spec\n// @ac AC-01\nt.Logf(\"%s\",\"ordinary\")\n})}\n", "")
	})
}

// @ac AC-65
func TestAnnotationScriptSplitScopesUnknown(t *testing.T) {
	t.Run("spec-check/AC-65/parent describe and sibling records stay unknown", func(t *testing.T) {
		for _, source := range []string{
			"describe('neutral', () => {\nconsole.log('// @spec transport-spec');\n// @spec transport-spec\n// @ac AC-01 AC-01\ntest('child', () => { console.log('// @ac AC-01'); });\n});\n",
			"// @spec transport-spec\n// @ac AC-01 AC-01\ntest('first', () => { console.log('// @spec transport-spec'); });\ntest('second', () => { console.log('// @ac AC-01'); });\n",
			"test('first', () => { console.log('// @spec transport-spec'); });\n// @spec transport-spec\n// @ac AC-01 AC-01\ntest('second', () => { console.log('// @ac AC-01'); });\n",
		} {
			ds := checker.CheckUnreachableAnnotations(map[string]string{"transport.test.ts": source}, "zero-tolerance")
			if len(ds) != 2 {
				t.Fatalf("want two independent unknown occurrences: %+v", ds)
			}
			for _, d := range ds {
				if d.Kind != "unreachable_annotation_unknown" || d.Severity != "warning" {
					t.Errorf("split scope must remain unknown: %+v", d)
				}
			}
		}
	})
}
