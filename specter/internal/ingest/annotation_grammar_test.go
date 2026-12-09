// @spec spec-ingest
package ingest

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func grammarXMLText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func grammarJUnit(name, classname, body, child string) []byte {
	return []byte(`<testsuite><testcase name="` + grammarXMLText(name) + `" classname="` + grammarXMLText(classname) + `"><system-out>` + grammarXMLText(body) + `</system-out>` + child + `</testcase></testsuite>`)
}

func grammarEvents(events ...map[string]string) []byte {
	var b bytes.Buffer
	for _, ev := range events {
		_ = json.NewEncoder(&b).Encode(ev)
	}
	return b.Bytes()
}

func grammarGo(name, body, action string) []byte {
	return grammarEvents(map[string]string{"Action": "output", "Package": "p", "Test": name, "Output": body}, map[string]string{"Action": action, "Package": "p", "Test": name})
}

func grammarCheck(t *testing.T, format string, data []byte, want []TestResult, scanned int, dropped []string) {
	t.Helper()
	var got []TestResult
	var n int
	var drops []string
	var err error
	if format == "junit" {
		got, n, drops, err = ParseJUnitStats(data)
	} else {
		got, n, drops, err = ParseGoTestStats(data)
	}
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !reflect.DeepEqual(append([]TestResult{}, got...), append([]TestResult{}, want...)) {
		t.Errorf("results = %#v; want %#v", got, want)
	}
	if n != scanned || !reflect.DeepEqual(append([]string{}, drops...), append([]string{}, dropped...)) {
		t.Errorf("scanned/dropped = %d/%q; want %d/%q", n, drops, scanned, dropped)
	}
	// Every rejection also exercises an accepted input through the same public
	// parser; rejecting every input cannot satisfy a negative corpus case.
	if len(want) == 0 {
		control := grammarJUnit("Control", "", "// @spec aa\n// @ac AC-01", "")
		if format == "go" {
			control = grammarGo("Control", "// @spec aa\n// @ac AC-01", "pass")
		}
		grammarCheck(t, format, control, []TestResult{{SpecID: "aa", ACID: "AC-01", Name: "Control", Status: StatusPassed}}, 1, nil)
	}
}

// @ac AC-03
func TestIngestGrammarExplicitGoName(t *testing.T) {
	t.Run("spec-ingest/AC-03/explicit name without package inference or uppercase suffix salvage", func(t *testing.T) {
		name := "TestAuthService/auth-service/AC-03"
		grammarCheck(t, "go", grammarEvents(map[string]string{"Action": "pass", "Package": "example/auth-service", "Test": name}), []TestResult{{SpecID: "auth-service", ACID: "AC-03", Status: StatusPassed, Name: name}}, 1, nil)
		name = "TestAuthService/AC-03"
		grammarCheck(t, "go", grammarEvents(map[string]string{"Action": "pass", "Package": "example/auth-service", "Test": name}), nil, 1, []string{name})
	})
}

// @ac AC-19
func TestIngestGrammarCanonicalIDs(t *testing.T) {
	pairs := []string{"a/AC-01", "ma-/AC-001", "a--b/AC-00", "Spec-aa/AC-01", "spec_aa/AC-01", "1spec-aa/AC-01", "spec-aa/AC-1", "spec-aa/AC-01x", "spec-aa/AC-01é"}
	for i, pair := range pairs {
		for _, format := range []string{"junit", "go"} {
			for _, context := range []string{"name", "body"} {
				t.Run(fmt.Sprintf("spec-ingest/AC-19/%s/%s/%d", format, context, i), func(t *testing.T) {
					name, body := pair, ""
					if context == "body" {
						name, body = "Plain", "// @spec "+strings.Replace(pair, "/", "\n// @ac ", 1)
					}
					var want []TestResult
					var dropped []string
					if i < 3 {
						parts := strings.Split(pair, "/")
						want = []TestResult{{SpecID: parts[0], ACID: parts[1], Name: name, Status: StatusPassed}}
					} else {
						dropped = []string{name}
					}
					data := grammarJUnit(name, "", body, "")
					if format == "go" {
						data = grammarGo(name, body, "pass")
					}
					grammarCheck(t, format, data, want, 1, dropped)
				})
			}
		}
	}
}

// @ac AC-20
func TestIngestGrammarPrecedence(t *testing.T) {
	body := "// @spec body-spec\n// @ac AC-04 AC-05"
	cases := []struct {
		name, class string
		pairs       [][2]string
	}{
		{"[name-spec/AC-01] [other-spec:AC-02]", "pkg.class-spec:AC-03", [][2]string{{"name-spec", "AC-01"}}},
		{"Bad/AC-01", "pkg.class-spec:AC-03 other-spec/AC-06", [][2]string{{"class-spec", "AC-03"}}},
		{"Bad/AC-01", "Bad/AC-03", [][2]string{{"body-spec", "AC-04"}, {"body-spec", "AC-05"}}},
	}
	for i, tc := range cases {
		for _, format := range []string{"junit", "go"} {
			if format == "go" && i == 1 {
				continue
			}
			t.Run(fmt.Sprintf("spec-ingest/AC-20/%s/%d", format, i), func(t *testing.T) {
				var want []TestResult
				for _, p := range tc.pairs {
					want = append(want, TestResult{SpecID: p[0], ACID: p[1], Status: StatusPassed, Name: tc.name})
				}
				data := grammarJUnit(tc.name, tc.class, body, "")
				if format == "go" {
					data = grammarGo(tc.name, body, "pass")
				}
				grammarCheck(t, format, data, want, 1, nil)
			})
		}
	}
}

// @ac AC-21
func TestIngestGrammarBodySelectionAndStatus(t *testing.T) {
	body := "runner: // @spec \n# @spec Bad\n* @ac \n// @ac AC-1 nope\n# @ac bad AC-02,AC-03;AC-02 AC-04x\n// @spec a- // @ac AC-99\n// @spec other-spec\n// @ac AC-98"
	for _, format := range []string{"junit", "go"} {
		statuses := []Status{StatusPassed, StatusFailed, StatusSkipped, StatusErrored}
		if format == "go" {
			statuses = statuses[:3]
		}
		for i, status := range statuses {
			t.Run(fmt.Sprintf("spec-ingest/AC-21/%s/%s", format, status), func(t *testing.T) {
				want := []TestResult{}
				for _, ac := range []string{"AC-02", "AC-03", "AC-02"} {
					want = append(want, TestResult{SpecID: "a-", ACID: ac, Name: "Plain", Status: status})
				}
				data := grammarJUnit("Plain", "", body, []string{"", "<failure/>", "<skipped/>", "<error/>"}[i])
				if format == "go" {
					data = grammarGo("Plain", body, []string{"pass", "fail", "skip"}[i])
				}
				grammarCheck(t, format, data, want, 1, nil)
				var results []TestResult
				if format == "go" {
					results, _ = ParseGoTest(data)
				} else {
					results, _ = ParseJUnit(data)
				}
				merged := MergeResults(results)
				if !reflect.DeepEqual(merged, want[:2]) {
					t.Errorf("merged results = %#v; want %#v", merged, want[:2])
				}
			})
		}
	}
}

// @ac AC-22
func TestIngestGrammarUnsupportedSources(t *testing.T) {
	evidence := "// @spec aa\n// @ac AC-01"
	cases := []struct{ class, child, suite, body string }{
		{class: "// @spec aa // @ac AC-01"},
		{child: "<failure>" + grammarXMLText(evidence) + "</failure>"},
		{child: `<failure message="// @spec aa // @ac AC-01"/>`},
		{child: "<error>" + grammarXMLText(evidence) + "</error>"},
		{child: `<error message="// @spec aa // @ac AC-01"/>`},
		{child: "<system-err>" + grammarXMLText(evidence) + "</system-err>"},
		{suite: "<system-out>" + grammarXMLText(evidence) + "</system-out>"},
		{body: "aa/AC-01"}, {body: "@spec aa\n@ac AC-01"}, {body: "// @spec aa"}, {body: "// @ac AC-01"}, {body: "// @spec Bad\n// @ac AC-01"}, {body: "// @spec aa\n// @ac AC-1"}, {body: "prefix # @spec aa * @ac AC-01"},
	}
	for i, tc := range cases {
		t.Run(fmt.Sprintf("spec-ingest/AC-22/junit/%d", i), func(t *testing.T) {
			data := strings.Replace(string(grammarJUnit("Plain", tc.class, tc.body, tc.child)), "</testsuite>", tc.suite+"</testsuite>", 1)
			var want []TestResult
			drops := []string{"Plain"}
			if i == len(cases)-1 {
				want = []TestResult{{SpecID: "aa", ACID: "AC-01", Name: "Plain", Status: StatusPassed}}
				drops = nil
			}
			grammarCheck(t, "junit", []byte(data), want, 1, drops)
		})
	}
}

// @ac AC-23
func TestIngestGrammarChunkIsolation(t *testing.T) {
	t.Run("spec-ingest/AC-23/concatenate exact keys reset and nonterminal", func(t *testing.T) {
		events := []map[string]string{
			{"Action": "output", "Package": "p", "Test": "Plain", "Output": "// @spe"},
			{"Action": "output", "Package": "p", "Test": "Plain/child", "Output": "// @ac AC-90\n"},
			{"Action": "output", "Package": "q", "Test": "Plain", "Output": "// @ac AC-91\n"},
			{"Action": "output", "Package": "p", "Output": "// @spec wrong\n// @ac AC-92\n"},
			{"Action": "output", "Package": "p", "Test": "Plain", "Output": "c aa\n# @ac AC-0"},
			{"Action": "output", "Package": "p", "Test": "Plain", "Output": "1 AC-02\n"},
			{"Action": "pass", "Package": "p", "Test": "Plain"},
			{"Action": "pass", "Package": "p", "Test": "Plain/child"},
			{"Action": "pass", "Package": "q", "Test": "Plain"},
			{"Action": "pass", "Package": "p", "Test": "Plain"},
			{"Action": "output", "Package": "p", "Test": "Unfinished", "Output": "// @spec aa\n// @ac AC-03\n"},
			{"Action": "fail", "Package": "silent"},
		}
		data := grammarEvents(events...)
		grammarCheck(t, "go", data, []TestResult{{SpecID: "aa", ACID: "AC-01", Status: StatusPassed, Name: "Plain"}, {SpecID: "aa", ACID: "AC-02", Status: StatusPassed, Name: "Plain"}}, 4, []string{"Plain/child", "Plain", "Plain"})
		_, _, _, silent, err := ParseGoTestStreamStats(data)
		if err != nil || silent != 1 {
			t.Errorf("silent packages = %d, err %v; want 1", silent, err)
		}
	})
	t.Run("spec-ingest/AC-23/nonterminal actions neither emit nor supply output evidence", func(t *testing.T) {
		// Output events alone, with no run event, never open a test: no
		// result, not scanned, not dropped.
		var outputOnly []map[string]string
		for range 2 {
			outputOnly = append(outputOnly, map[string]string{"Action": "output", "Package": "p", "Test": "Plain", "Output": "// @spec wrong\n// @ac AC-99\n"})
		}
		grammarCheck(t, "go", grammarEvents(outputOnly...), nil, 0, nil)

		var events []map[string]string
		for _, action := range []string{"run", "pause", "cont"} {
			events = append(events, map[string]string{"Action": action, "Package": "p", "Test": "Plain", "Output": "// @spec wrong\n// @ac AC-99\n"})
		}
		// A run event with no terminal event is an interrupted test (C-24):
		// scanned once and, since run, pause and cont supply no body
		// evidence, dropped with no result.
		grammarCheck(t, "go", grammarEvents(events...), nil, 1, []string{"Plain"})
		events = append(events, map[string]string{"Action": "pass", "Package": "p", "Test": "Plain"})
		grammarCheck(t, "go", grammarEvents(events...), nil, 1, []string{"Plain"})
		// A subsequent occurrence obtains its evidence from output actions only.
		events = append(events,
			map[string]string{"Action": "output", "Package": "p", "Test": "Plain", "Output": "// @spec aa\n// @ac AC-01\n"},
			map[string]string{"Action": "pause", "Package": "p", "Test": "Plain"},
			map[string]string{"Action": "cont", "Package": "p", "Test": "Plain"},
			map[string]string{"Action": "skip", "Package": "p", "Test": "Plain"})
		grammarCheck(t, "go", grammarEvents(events...), []TestResult{{SpecID: "aa", ACID: "AC-01", Name: "Plain", Status: StatusSkipped}}, 2, []string{"Plain"})
	})
}

// @ac AC-25
func TestIngestGrammarCorpusProjection(t *testing.T) {
	var corpus struct {
		Cases []struct {
			ID, Context, Text string
			Expected          struct {
				Pairs   [][2]string
				Records []struct {
					Tag   string
					Raw   []string
					Valid []bool
				}
			}
		}
	}
	data, err := os.ReadFile("../../testdata/annotation/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	// AC-25 freezes the original 149-case transport contract. Go suffix
	// additions are exercised separately under AC-28, without changing that
	// inventory or its 164 existing transport constructions.
	baseline := corpus.Cases[:0]
	for _, tc := range corpus.Cases {
		if strings.HasPrefix(tc.ID, "AC-") {
			baseline = append(baseline, tc)
		}
	}
	if len(baseline) != 149 {
		t.Fatalf("frozen baseline cases = %d; want 149", len(baseline))
	}
	corpus.Cases = baseline
	xmlRepresentable := func(text string) bool {
		for _, r := range text {
			if !(r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF) {
				return false
			}
		}
		return true
	}
	// Bind the transport inventory before any supported construction runs.
	if !t.Run("spec-ingest/AC-25/frozen transport inventory", func(t *testing.T) {
		var excludedNames, excludedBodies []string
		counts := map[string]int{}
		controls := map[string]int{}
		excludedConstructions := 0
		for _, tc := range corpus.Cases {
			if tc.Context != "name" && tc.Context != "body" {
				continue
			}
			counts["go-"+tc.Context]++
			if !xmlRepresentable(tc.Text) {
				if tc.Context == "name" {
					excludedNames = append(excludedNames, tc.ID)
					excludedConstructions += 2
				} else {
					excludedBodies = append(excludedBodies, tc.ID)
					excludedConstructions++
				}
				continue
			}
			counts["junit-"+tc.Context]++
			if tc.Context == "name" {
				counts["junit-classname"]++
			}
			switch tc.ID {
			case "AC-12-081", "AC-12-082", "AC-12-083":
				if tc.Context != "name" || !reflect.DeepEqual(tc.Expected.Pairs, [][2]string{{"a", "AC-01"}}) {
					t.Errorf("whitespace control %s must remain a name with pair a/AC-01", tc.ID)
				}
				controls[tc.ID] += 2 // Both supported JUnit name surfaces below.
			}
		}
		if !reflect.DeepEqual(excludedNames, []string{"AC-12-084", "AC-12-085"}) || !reflect.DeepEqual(excludedBodies, []string{"AC-11-146"}) || excludedConstructions != 5 {
			t.Errorf("XML exclusions: names=%q bodies=%q constructions=%d; want [AC-12-084 AC-12-085], [AC-11-146], 5", excludedNames, excludedBodies, excludedConstructions)
		}
		wantCounts := map[string]int{"go-name": 39, "go-body": 26, "junit-name": 37, "junit-classname": 37, "junit-body": 25}
		if !reflect.DeepEqual(counts, wantCounts) {
			t.Errorf("transport constructions = %v; want %v (164 total)", counts, wantCounts)
		}
		if !reflect.DeepEqual(controls, map[string]int{"AC-12-081": 2, "AC-12-082": 2, "AC-12-083": 2}) {
			t.Errorf("JUnit whitespace control constructions = %v; want two per frozen control", controls)
		}
	}) {
		return
	}
	for _, tc := range corpus.Cases {
		if tc.Context != "name" && tc.Context != "body" {
			continue
		}
		var pairs [][2]string
		if tc.Context == "name" {
			if len(tc.Expected.Pairs) > 0 {
				pairs = tc.Expected.Pairs[:1]
			}
		} else {
			var spec string
			var acs []string
			for _, record := range tc.Expected.Records {
				var valid []string
				for i, raw := range record.Raw {
					if i < len(record.Valid) && record.Valid[i] {
						valid = append(valid, raw)
					}
				}
				if len(valid) == 0 {
					continue
				}
				if record.Tag == "spec" && spec == "" {
					spec = valid[0]
				}
				if record.Tag == "ac" && len(acs) == 0 {
					acs = valid
				}
			}
			if spec != "" {
				for _, ac := range acs {
					pairs = append(pairs, [2]string{spec, ac})
				}
			}
		}
		contexts := []string{"junit-name", "junit-classname", "go-name"}
		if tc.Context == "body" {
			contexts = []string{"junit-body", "go-body"}
		}
		for _, context := range contexts {
			if strings.HasPrefix(context, "junit-") && !xmlRepresentable(tc.Text) {
				continue
			}
			t.Run("spec-ingest/AC-25/"+tc.ID+"/"+context, func(t *testing.T) {
				name, class, body := "Plain", "", ""
				switch context {
				case "junit-name", "go-name":
					name = tc.Text
				case "junit-classname":
					class = tc.Text
				default:
					body = tc.Text
				}
				var want []TestResult
				var drops []string
				for _, pair := range pairs {
					want = append(want, TestResult{SpecID: pair[0], ACID: pair[1], Name: name, Status: StatusPassed})
				}
				if len(want) == 0 {
					drops = []string{name}
				}
				format := "junit"
				var input []byte
				if strings.HasPrefix(context, "go-") {
					format, input = "go", grammarGo(name, body, "pass")
					decoder := json.NewDecoder(bytes.NewReader(input))
					for event := 0; event < 2; event++ {
						var decoded map[string]string
						if err := decoder.Decode(&decoded); err != nil {
							t.Fatalf("JSON fixture decode: %v", err)
						}
						if decoded["Test"] != name || event == 0 && decoded["Output"] != body {
							t.Fatalf("JSON fixture changed original corpus text: %#v", decoded)
						}
					}
				} else {
					input = grammarJUnit(name, class, body, "")
					var decoded struct {
						Case struct {
							Name      string `xml:"name,attr"`
							Classname string `xml:"classname,attr"`
							Body      string `xml:"system-out"`
						} `xml:"testcase"`
					}
					if err := xml.Unmarshal(input, &decoded); err != nil {
						t.Fatalf("XML fixture decode: %v", err)
					}
					if decoded.Case.Name != name || decoded.Case.Classname != class || decoded.Case.Body != body {
						t.Fatalf("XML fixture changed original corpus text: %#v", decoded.Case)
					}
				}
				for repeat := 0; repeat < 2; repeat++ {
					grammarCheck(t, format, input, want, 1, drops)
				}
			})
		}
	}
}
