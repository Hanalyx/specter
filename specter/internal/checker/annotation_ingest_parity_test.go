// @spec spec-check
package checker_test

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/ingest"
)

type s5ParityCase struct {
	ID, Context, Text string
	Expected          struct {
		Valid      bool
		ValidSpecs []string `json:"valid_specs"`
		ValidACs   []string `json:"valid_acs"`
		Pairs      [][]string
	}
}
type s5ParityProjection struct{ Language, Context, ID, Literal, Decoded, Emitted string }
type s5ParityRecord struct{ source, file, name, body string }

// @ac AC-54
func TestAnnotationCheckerIngestRuntimeParity(t *testing.T) {
	t.Run("spec-check/AC-54/all corpus constructions twice", func(t *testing.T) {
		var corpus struct{ Cases []s5ParityCase }
		s5ParityLoad(t, "contract.json", &corpus)
		// AC-54 freezes the original 149 texts; AC-13 through AC-15 are additive.
		original := corpus.Cases[:0]
		for _, c := range corpus.Cases {
			if strings.HasPrefix(c.ID, "go-name-ac13-") || strings.HasPrefix(c.ID, "go-name-ac14-") || strings.HasPrefix(c.ID, "go-context-ac15-") {
				continue
			}
			original = append(original, c)
		}
		corpus.Cases = original
		if len(corpus.Cases) != 149 {
			t.Fatalf("corpus inventory: %d", len(corpus.Cases))
		}
		specIDs, acIDs := map[string]bool{}, map[string]bool{}
		for _, c := range corpus.Cases {
			for _, id := range c.Expected.ValidSpecs {
				specIDs[id] = true
			}
			for _, id := range c.Expected.ValidACs {
				acIDs[id] = true
			}
			for _, pair := range c.Expected.Pairs {
				if len(pair) != 2 {
					t.Fatal("invalid recorded pair")
				}
				specIDs[pair[0]] = true
				acIDs[pair[1]] = true
			}
			if c.Expected.Valid {
				if c.Context == "spec-id" {
					specIDs[c.Text] = true
				}
				if c.Context == "ac-id" {
					acIDs[c.Text] = true
				}
			}
		}
		inventory := func(m map[string]bool) []string {
			out := []string{}
			for k := range m {
				out = append(out, k)
			}
			sort.Strings(out)
			return out
		}
		if !reflect.DeepEqual(inventory(specIDs), []string{"a", "a-", "a--b", "a0", "b", "spec-coverage"}) || !reflect.DeepEqual(inventory(acIDs), []string{"AC-00", "AC-001", "AC-01", "AC-02", "AC-03"}) {
			t.Fatalf("independent inventory changed: %v %v", inventory(specIDs), inventory(acIDs))
		}
		targets := []string{}
		for _, spec := range inventory(specIDs) {
			for _, ac := range inventory(acIDs) {
				targets = append(targets, spec+"/"+ac)
			}
		}
		if len(targets) != 30 {
			t.Fatal("pair inventory")
		}
		byID := map[string]s5ParityCase{}
		names := 0
		for _, c := range corpus.Cases {
			byID[c.ID] = c
			if c.Context == "name" {
				names++
			}
		}
		if names != 39 {
			t.Fatalf("name inventory: %d", names)
		}
		var fixture struct {
			Generator       string
			RuntimeVersions map[string]string `json:"runtime_versions"`
			BodyExcluded    []string          `json:"body_excluded"`
			NameExcluded    []string          `json:"name_excluded"`
			Projections     []s5ParityProjection
		}
		s5ParityLoad(t, "checker-runtime.json", &fixture)
		if fixture.Generator != "scripts/check-annotation-runtime.py" || fixture.RuntimeVersions["node"] == "" || fixture.RuntimeVersions["python"] == "" {
			t.Fatal("missing measured provenance")
		}
		bodyEx := []string{"AC-11-069", "AC-11-073", "AC-11-079", "AC-12-084", "AC-12-085", "AC-05-138", "AC-11-146"}
		nameEx := []string{"AC-12-084", "AC-12-085"}
		if !reflect.DeepEqual(fixture.BodyExcluded, bodyEx) || !reflect.DeepEqual(fixture.NameExcluded, nameEx) {
			t.Fatal("transport exclusion inventory changed")
		}
		counts := map[string]int{}
		seen := map[string]bool{}
		for _, p := range fixture.Projections {
			c, ok := byID[p.ID]
			key := p.Language + "/" + p.Context + "/" + p.ID
			if !ok || seen[key] {
				t.Fatalf("unknown/duplicate projection %s", key)
			}
			seen[key] = true
			if p.Decoded != c.Text {
				t.Fatalf("decoded transport %s", key)
			}
			want := c.Text
			if p.Context == "body" {
				want += "\n"
			} else if c.Context != "name" {
				t.Fatalf("non-name projection %s", key)
			}
			if p.Emitted != want || p.Literal == "" {
				t.Fatalf("emission transport %s", key)
			}
			excluded := bodyEx
			if p.Context == "name" {
				excluded = nameEx
			}
			for _, id := range excluded {
				if id == p.ID {
					t.Fatalf("forbidden projection %s", key)
				}
			}
			counts[p.Language+"/"+p.Context]++
		}
		if !reflect.DeepEqual(counts, map[string]int{"ts/body": 142, "python/body": 142, "ts/name": 37}) {
			t.Fatalf("projection inventories: %v", counts)
		}
		records := []s5ParityRecord{}
		for _, p := range fixture.Projections {
			r := s5ParityRecord{file: "fixture.test.ts", name: "neutral", body: p.Emitted}
			if p.Context == "name" {
				r.name = p.Emitted
				r.body = ""
				r.source = "it(" + p.Literal + ", () => {});\n"
			} else if p.Language == "ts" {
				r.source = "it('neutral', () => {\nconsole.log(" + p.Literal + ");\n});\n"
			} else {
				r.file = "test_fixture.py"
				r.source = "def test_neutral():\n    print(" + p.Literal + ")\n"
			}
			records = append(records, r)
		}
		for pass := 0; pass < 2; pass++ {
			for i, r := range records {
				t.Run(fmt.Sprintf("stored-%d-%d", pass, i), func(t *testing.T) { s5ParityCompare(t, r, s5ParityJUnit(t, r.name, r.body), targets...) })
			}
		}
		// One package with unique parent names prevents testing's duplicate suffixes.
		dir := t.TempDir()
		var source strings.Builder
		source.WriteString("package fixture\nimport(\"testing\";\"fmt\")\n")
		type construction struct {
			c    s5ParityCase
			name bool
			top  string
		}
		all := []construction{}
		for _, c := range corpus.Cases {
			all = append(all, construction{c: c})
		}
		for _, c := range corpus.Cases {
			if c.Context == "name" {
				all = append(all, construction{c: c, name: true})
			}
		}
		for i := range all {
			v := &all[i]
			v.top = fmt.Sprintf("TestProjection%03d", i)
			fmt.Fprintf(&source, "func %s(t *testing.T){", v.top)
			if v.name {
				fmt.Fprintf(&source, "t.Run(%s,func(t *testing.T){})", strconv.Quote(v.c.Text))
			} else {
				fmt.Fprintf(&source, "fmt.Print(%s)", strconv.Quote(v.c.Text))
			}
			source.WriteString("}\n")
		}
		if len(all) != 188 || len(all)+len(records) != 509 || 30*(len(all)+len(records)) != 15270 {
			t.Fatal("construction/verdict inventory")
		}
		path := filepath.Join(dir, "projection_test.go")
		if err := os.WriteFile(path, []byte(source.String()), 0600); err != nil {
			t.Fatal(err)
		}
		var previous map[string][]string
		for pass := 0; pass < 2; pass++ {
			cmd := exec.Command("go", "test", "-json", "-count=1", path)

			data, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("actual Go fixture: %v\n%s", err, data)
			}
			outputs := map[string]string{}
			completed := map[string]bool{}
			events := map[string][]byte{}
			for _, line := range bytes.Split(data, []byte("\n")) {
				var e struct{ Action, Test, Output string }
				if json.Unmarshal(line, &e) != nil || e.Test == "" {
					continue
				}
				events[e.Test] = append(events[e.Test], append(append([]byte{}, line...), '\n')...)
				if e.Action == "output" {
					outputs[e.Test] += e.Output
				}
				if e.Action == "pass" {
					completed[e.Test] = true
				}
			}
			projections := map[string][]string{}
			for _, v := range all {
				name := v.top
				if v.name {
					name = ""
					for n := range completed {
						if strings.HasPrefix(n, v.top+"/") {
							if name != "" {
								t.Fatalf("multiple children %s", v.top)
							}
							name = n
						}
					}
					if name == "" {
						t.Fatalf("missing real name %s", v.top)
					}
				}
				r := s5ParityRecord{file: "fixture_test.go", source: "package fixture\nimport(\"testing\";\"fmt\")\n"}
				if v.name {
					r.source += "func TestFixture(t *testing.T){t.Run(" + strconv.Quote(v.c.Text) + ",func(t *testing.T){})}\n"
				} else {
					r.source += "func TestFixture(t *testing.T){fmt.Print(" + strconv.Quote(v.c.Text) + ")}\n"
					projected := strings.TrimPrefix(outputs[name], "=== RUN   "+name+"\n")
					terminal := strings.LastIndex(projected, "--- PASS: "+name+" (")
					if terminal < 0 {
						t.Fatalf("missing runner terminal for %s", name)
					}
					projected = projected[:terminal]
					if projected != v.c.Text {
						t.Errorf("Go literal output roundtrip %s", v.c.ID)
					}
				}
				selected, err := ingest.ParseGoTest(events[name])
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range selected {
					projections[v.top] = append(projections[v.top], s.SpecID+"/"+s.ACID)
				}
				t.Run(fmt.Sprintf("go-%d-%s-%t", pass, v.c.ID, v.name), func(t *testing.T) { s5ParityCompare(t, r, selected, targets...) })
			}
			if pass > 0 && !reflect.DeepEqual(previous, projections) {
				t.Fatal("Go repeated selection differs")
			}
			previous = projections
		}
	})
}
func s5ParityLoad(t *testing.T, name string, value any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "annotation", name))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}
func s5ParityJUnit(t *testing.T, name, body string) []ingest.TestResult {
	t.Helper()
	type tc struct {
		Name string `xml:"name,attr"`
		Body string `xml:"system-out"`
	}
	type suite struct {
		XMLName xml.Name `xml:"testsuite"`
		Case    tc       `xml:"testcase"`
	}
	input := suite{Case: tc{name, body}}
	data, err := xml.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var decoded suite
	if err = xml.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Case != input.Case {
		t.Fatal("lossy XML transport")
	}
	results, err := ingest.ParseJUnit(data)
	if err != nil {
		t.Fatal(err)
	}
	return results
}
func s5ParityCompare(t *testing.T, r s5ParityRecord, selected []ingest.TestResult, independent ...string) {
	t.Helper()
	pairs := map[string]bool{}
	for _, s := range selected {
		pairs[s.SpecID+"/"+s.ACID] = true
	}
	sentinel := "parity-absent/AC-999999"
	for pairs[sentinel] {
		sentinel = "x" + sentinel
	}
	targets := append([]string{}, independent...)
	querySet := map[string]bool{}
	for _, pair := range targets {
		querySet[pair] = true
	}
	for pair := range pairs {
		if !querySet[pair] {
			targets = append(targets, pair)
			querySet[pair] = true
		}
	}
	for querySet[sentinel] {
		sentinel = "x" + sentinel
	}
	targets = append(targets, sentinel)
	for _, pair := range targets {
		parts := strings.Split(pair, "/")
		prefix := "//"
		if strings.HasSuffix(r.file, ".py") {
			prefix = "#"
		}
		annotation := prefix + " @spec " + parts[0] + "\n" + prefix + " @ac " + parts[1] + "\n"
		source := annotation + r.source
		if strings.HasSuffix(r.file, ".go") {
			source = strings.Replace(r.source, "func TestFixture", annotation+"func TestFixture", 1)
		}
		diags := checker.CheckUnreachableAnnotations(map[string]string{r.file: source}, "zero-tolerance")
		// AC-54 retains every construction and its stored ingest check. Script
		// literal output is not a verified reporter transport (AC-52).
		if r.body != "" && (strings.HasSuffix(r.file, ".ts") || strings.HasSuffix(r.file, ".py")) {
			if len(diags) != 1 || diags[0].Kind != "unreachable_annotation_unknown" || diags[0].Severity != "warning" {
				t.Errorf("unverified script body for %s: want exactly one unknown warning, got %+v", pair, diags)
			}
			continue
		}
		reachable := true
		for _, d := range diags {
			if d.Kind == "unreachable_annotation_unknown" {
				t.Errorf("supported wrapper unknown for %s: %+v", pair, d)
			}
			if d.Kind == "unreachable_annotation" || d.Kind == "unreachable_annotation_unknown" {
				reachable = false
			}
		}
		if reachable != pairs[pair] {
			t.Errorf("exact pair %s: checker=%v ingest=%v diagnostics=%+v source=%q", pair, reachable, pairs[pair], diags, source)
		}
	}
}

// @ac AC-52
// @ac AC-53
func TestAnnotationLiteralAndGoNameRuntimeControls(t *testing.T) {
	run := func(t *testing.T) {
		dir := t.TempDir()
		names := []string{"ma-spec/AC-01 prose", "ma-spec/AC-01/prose", "ma-spec/AC-01\tprose", "ma-spec/AC-01\x01/prose"}
		// These literals are compiled, not interpreted by a test-side decoder.
		bodies := []string{`fmt.Println("// @spec ma-\x73pec\n// @ac AC-\u00301")`, "fmt.Print(`// @spec ma-spec\n// @ac AC-01\n`)", `fmt.Print("// @spec ma-");fmt.Println("spec");fmt.Println("// @ac AC-01")`}
		var source strings.Builder
		source.WriteString("package fixture\nimport(\"testing\";\"fmt\")\n")
		for i, name := range names {
			fmt.Fprintf(&source, "func TestName%d(t *testing.T){t.Run(%s,func(t *testing.T){})}\n", i, strconv.Quote(name))
		}
		for i, body := range bodies {
			fmt.Fprintf(&source, "func TestBody%d(t *testing.T){%s}\n", i, body)
		}
		path := filepath.Join(dir, "controls_test.go")
		if err := os.WriteFile(path, []byte(source.String()), 0600); err != nil {
			t.Fatal(err)
		}
		var previous []string
		for pass := 0; pass < 2; pass++ {
			cmd := exec.Command("go", "test", "-json", "-count=1", path)

			data, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("actual controls: %v %s", err, data)
			}
			measured := []string{}
			events := map[string][]byte{}
			for _, line := range bytes.Split(data, []byte("\n")) {
				var e struct{ Action, Test string }
				if json.Unmarshal(line, &e) != nil || e.Test == "" {
					continue
				}
				events[e.Test] = append(events[e.Test], append(append([]byte{}, line...), '\n')...)
				if e.Action == "pass" && strings.Contains(e.Test, "/") {
					measured = append(measured, e.Test)
				}
			}
			if len(measured) != len(names) {
				t.Fatalf("name inventory %v", measured)
			}
			for i, name := range names {
				top := fmt.Sprintf("TestName%d", i)
				actual := ""
				for _, n := range measured {
					if strings.HasPrefix(n, top+"/") {
						actual = n
					}
				}
				if actual == "" {
					t.Fatal("missing actual name")
				}
				selected, err := ingest.ParseGoTest(events[actual])
				if err != nil {
					t.Fatal(err)
				}
				s5ParityCompare(t, s5ParityRecord{file: "fixture_test.go", source: "package fixture\nfunc TestFixture(t *testing.T){t.Run(" + strconv.Quote(name) + ",func(t *testing.T){})}\n"}, selected, "ma-spec/AC-01")
			}
			for i, body := range bodies {
				selected, err := ingest.ParseGoTest(events[fmt.Sprintf("TestBody%d", i)])
				if err != nil {
					t.Fatal(err)
				}
				if len(selected) != 1 || selected[0].SpecID != "ma-spec" || selected[0].ACID != "AC-01" {
					t.Fatalf("decoded real body %d: %+v", i, selected)
				}
				s5ParityCompare(t, s5ParityRecord{file: "fixture_test.go", source: "package fixture\nfunc TestFixture(t *testing.T){" + body + "}\n"}, selected)
			}
			if pass > 0 && !reflect.DeepEqual(previous, measured) {
				t.Fatal("actual testing names changed")
			}
			previous = measured
		}
	}
	t.Run("spec-check/AC-52/actual decoded Go emissions and testing names", func(t *testing.T) { run(t) })
	t.Run("spec-check/AC-53/actual testing names and decoded Go emissions", func(t *testing.T) { run(t) })
}

// @ac AC-58
func TestAnnotationGoRunnerFraming(t *testing.T) {
	t.Run("spec-check/AC-58/actual terminal and Log seams twice", func(t *testing.T) {
		rows := []struct {
			name, body string
			want       []string
		}{
			{"UnterminatedAC", `fmt.Print("// @spec a\n// @ac AC-01")`, nil},
			{"TerminatedAC", `fmt.Print("// @spec a\n// @ac AC-01\n")`, []string{"a/AC-01"}},
			{"UnterminatedSpec", `fmt.Print("// @ac AC-01\n// @spec a")`, []string{"a---/AC-01"}},
			{"TerminatedSpec", `fmt.Print("// @ac AC-01\n// @spec a\n")`, []string{"a/AC-01"}},
			{"LogSeam", `fmt.Print("// @spec ma-");t.Log("spec");t.Log("// @ac AC-01")`, []string{"ma-/AC-01"}},
			{"PrintlnJoin", `fmt.Print("// @spec ma-");fmt.Println("spec");t.Log("// @ac AC-01")`, []string{"ma-spec/AC-01"}},
		}
		dir := t.TempDir()
		var source strings.Builder
		source.WriteString("package fixture\nimport(\"fmt\";\"testing\")\n")
		for _, r := range rows {
			fmt.Fprintf(&source, "func Test%s(t *testing.T){%s}\n", r.name, r.body)
		}
		path := filepath.Join(dir, "seams_test.go")
		if err := os.WriteFile(path, []byte(source.String()), 0600); err != nil {
			t.Fatal(err)
		}
		var previous map[string][]string
		for pass := 0; pass < 2; pass++ {
			cmd := exec.Command("go", "test", "-json", "-count=1", path)

			data, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("actual seams: %v\n%s", err, data)
			}
			// Parse the complete emitted stream through the public ingestion boundary.
			selected, err := ingest.ParseGoTest(data)
			if err != nil {
				t.Fatal(err)
			}
			byName := map[string][]ingest.TestResult{}
			projection := map[string][]string{}
			for _, r := range selected {
				byName[r.Name] = append(byName[r.Name], r)
				projection[r.Name] = append(projection[r.Name], r.SpecID+"/"+r.ACID)
			}
			for _, r := range rows {
				actual := projection["Test"+r.name]
				if !reflect.DeepEqual(actual, r.want) {
					t.Fatalf("actual framing outcome %s: got %v want %v", r.name, actual, r.want)
				}
				t.Run(fmt.Sprintf("run-%d-%s", pass, r.name), func(t *testing.T) {
					s5ParityCompare(t, s5ParityRecord{file: "fixture_test.go", source: "package fixture\nfunc TestFixture(t *testing.T){" + r.body + "}\n"}, byName["Test"+r.name], "a/AC-01", "a---/AC-01", "ma-spec/AC-01", "ma-/AC-01")
				})
			}
			if pass > 0 && !reflect.DeepEqual(previous, projection) {
				t.Fatal("framing outcomes changed between runs")
			}
			previous = projection
		}
	})
}

// @ac AC-52
func TestAnnotationScriptEscapedIDRuntimeControls(t *testing.T) {
	t.Run("spec-check/AC-52/measured script hex and Unicode IDs", func(t *testing.T) {
		var fixture struct{ Controls []s5ParityProjection }
		s5ParityLoad(t, "checker-runtime.json", &fixture)
		if len(fixture.Controls) != 4 {
			t.Fatalf("escape control inventory: %d", len(fixture.Controls))
		}
		literals := map[string]string{"escape-0": `"// @spec ma-\x73pec\n// @ac AC-\u00301"`, "escape-1": `"// @spec ma-\u0073pec\n// @ac AC-\x301"`}
		seen := map[string]bool{}
		for _, p := range fixture.Controls {
			key := p.Language + "/" + p.ID
			if seen[key] || p.Language != "ts" && p.Language != "python" {
				t.Fatalf("unexpected escape control %s", key)
			}
			seen[key] = true
			if p.Context != "body" || p.Literal != literals[p.ID] || p.Decoded != "// @spec ma-spec\n// @ac AC-01" || p.Emitted != p.Decoded+"\n" {
				t.Fatalf("escape control transport: %+v", p)
			}
			r := s5ParityRecord{file: "fixture.test.ts", name: "neutral", body: p.Emitted, source: "it('neutral', () => {\nconsole.log(" + p.Literal + ");\n});\n"}
			if p.Language == "python" {
				r.file = "test_fixture.py"
				r.source = "def test_fixture():\n    print(" + p.Literal + ")\n"
			}
			results := s5ParityJUnit(t, r.name, r.body)
			if len(results) != 1 || results[0].SpecID != "ma-spec" || results[0].ACID != "AC-01" {
				t.Fatalf("actual decoded selection %s: %+v", key, results)
			}
			for pass := 0; pass < 2; pass++ {
				t.Run(fmt.Sprintf("%s-%d", key, pass), func(t *testing.T) { s5ParityCompare(t, r, results, "ma-spec/AC-01") })
			}
		}
	})
}
