// @spec spec-ingest
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Both renderers run in fresh directories with the same relative path arguments.
func contributionWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	pair := "<testcase name=\"Pair\"><system-out>// @" + "spec parcel\n// @" + "ac AC-01 AC-02</system-out></testcase>"
	files := map[string]string{
		"live.xml":    suffixXML([]string{"parcel/AC-01"}),
		"dead.xml":    suffixXML([]string{"plain"}),
		"empty.xml":   suffixXML(nil),
		"quiet.jsonl": `{"Action":"fail","Package":"quiet"}`,
		"one.jsonl":   `{"Action":"pass","Test":"TestParcel/parcel/AC-01","Package":"p"}`,
		"part-a.xml":  "<testsuite>" + pair + pair + "</testsuite>",
		"part-b.xml":  suffixXML([]string{"skipme"}),
		"first.xml":   suffixXML([]string{"z/AC-01#01", "a/AC-01#01", "z/AC-01#01"}),
		"second.xml":  suffixXML([]string{"b/AC-01#01", "c/AC-01#01", "d/AC-01#01", "e/AC-01#01", "Plain"}),
		"ci-a.json":   `{"streams":[{"name":"ci","scanned":2,"extracted":1},{"name":"smoke","scanned":0,"extracted":0,"zero_test_event_packages":1}],"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"passed","stream":"ci"}]}`,
		"ci-b.json":   `{"streams":[{"name":"ci","scanned":1,"extracted":1}],"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"failed","stream":"ci"}]}`,
		"empty.json":  `{"results":[]}`,
		"old.json":    `{"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"passed"}]}`,
		"named.json":  `{"streams":[{"name":"default","scanned":1,"extracted":1}],"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"passed","stream":"default"}]}`,
	}
	for file, body := range files {
		suffixWrite(t, dir, file, body)
	}
	return dir
}

const (
	deadInputs     = "--junit live.xml --junit dead.xml --junit empty.xml"
	liveStream     = "--stream ci --junit live.xml --go-test quiet.jsonl"
	quietStream    = "--stream smoke --go-test quiet.jsonl"
	quietUnlabeled = "--go-test quiet.jsonl"
	overlapInputs  = "--stream ci --go-test one.jsonl --junit part-*.xml --go-test one.jsonl"
	repeatedMerge  = "--merge ci-a.json --merge ci-b.json --merge empty.json --merge ci-b.json"
	legacyMerge    = "--merge old.json"
	mixedMerge     = "--merge old.json --merge named.json"
	suffixInputs   = "--junit first.xml --junit second.xml"
)

func contributionRun(t *testing.T, dir, flags string, asJSON bool) (string, string) {
	t.Helper()
	args := append([]string{"ingest"}, strings.Fields(flags)...)
	if asJSON {
		args = append(args, "--json")
	}
	out, stderr, code := runCLISplit(t, dir, args...)
	if code != 0 {
		t.Fatalf("ingest %v: exit %d, want 0: %s", args[1:], code, stderr)
	}
	return out, stderr
}

func contributionFields(t *testing.T, obj map[string]any, expected string) {
	t.Helper()
	rowFields(t, obj, evidenceDoc(t, expected))
}

func contributionObject(t *testing.T, obj map[string]any, key string) map[string]any {
	t.Helper()
	child, ok := obj[key].(map[string]any)
	if !ok {
		t.Fatalf("%s: expected an object, got %#v", key, obj[key])
	}
	return child
}

// Compare with the actual written stream rows. The writer may omit the zero
// package count. It must still record scanned and extracted even when zero.
func checkRecordedCounts(t *testing.T, rows []map[string]any, artifact map[string]any, merged bool) {
	t.Helper()
	persisted := jsonObjects(t, artifact, "streams", len(rows))
	for i, row := range rows {
		disk := persisted[i]
		rowFields(t, row, map[string]any{"name": disk["name"]})
		counts := row
		if merged {
			counts = contributionObject(t, row, "recorded_counts")
		}
		for _, key := range []string{"scanned", "extracted", "zero_test_event_packages"} {
			v, ok := disk[key]
			if !ok {
				if key != "zero_test_event_packages" {
					t.Fatalf("persisted row %v lacks %s", disk, key)
				}
				v = float64(0)
			}
			rowFields(t, counts, map[string]any{key: v})
		}
	}
}

func TestIngestContributionReport(t *testing.T) {
	// @ac AC-41
	t.Run("spec-ingest/AC-41/dead and empty inputs", func(t *testing.T) {
		_, textErr := contributionRun(t, contributionWorkspace(t), deadInputs, false)
		out, stderr := contributionRun(t, contributionWorkspace(t), deadInputs, true)
		suffixEqual(t, "text summary and warnings", textErr,
			"Scanned 2 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 1 with no runner-visible annotation.\n"+
				"warn: input \"dead.xml\" scanned 1 test cases; extracted 0 results\n"+
				"warn: input \"empty.xml\" scanned 0 test cases; extracted 0 results\n")
		suffixEqual(t, "stderr", stderr, textErr)
		doc := evidenceDoc(t, out)
		contributionFields(t, doc, `{"ok":true,"mode":"runner","output_file":".specter-results.json","entries_written":1,"totals":{"scanned":2,"extracted":1,"dropped":1},"streams":[]}`)
		rows := jsonObjects(t, doc, "inputs", 3)
		contributionFields(t, rows[0], `{"file":"live.xml","kind":"junit","scanned":1,"extracted":1,"dropped":0,"extracted_tests":["parcel/AC-01"],"dropped_tests":[],"zero_test_event_packages":0}`)
		contributionFields(t, rows[1], `{"file":"dead.xml","kind":"junit","scanned":1,"extracted":0,"dropped":1,"extracted_tests":[],"dropped_tests":["plain"],"zero_test_event_packages":0}`)
		contributionFields(t, rows[2], `{"file":"empty.xml","kind":"junit","scanned":0,"extracted":0,"dropped":0,"extracted_tests":[],"dropped_tests":[],"zero_test_event_packages":0}`)
	})
	// @ac AC-42
	t.Run("spec-ingest/AC-42/quiet packages", func(t *testing.T) {
		for _, tc := range []struct {
			flags, name string
			scanned     int
		}{{liveStream, "ci", 1}, {quietStream, "smoke", 0}, {quietUnlabeled, "", 0}} {
			t.Run(tc.flags, func(t *testing.T) {
				dir := contributionWorkspace(t)
				out, stderr := contributionRun(t, dir, tc.flags, true)
				doc := evidenceDoc(t, out)
				inputs := jsonObjects(t, doc, "inputs", tc.scanned+1)
				contributionFields(t, inputs[len(inputs)-1], `{"file":"quiet.jsonl","kind":"go-test","scanned":0,"extracted":0,"dropped":0,"extracted_tests":[],"dropped_tests":[],"zero_test_event_packages":1}`)
				summary := fmt.Sprintf("Scanned %d test cases; extracted %d (spec_id, ac_id) pairs; dropped 0 with no runner-visible annotation.\n", tc.scanned, tc.scanned)
				suffixEqual(t, "summary", stderr, summary)
				disk := evidenceDoc(t, suffixRead(t, filepath.Join(dir, ".specter-results.json")))
				if tc.name == "" {
					jsonObjects(t, doc, "streams", 0)
					if _, ok := disk["streams"]; ok {
						t.Error("unlabeled artifact carries streams")
					}
					return
				}
				rows := jsonObjects(t, doc, "streams", 1)
				names := []any{}
				if tc.scanned == 1 {
					names = append(names, "parcel/AC-01")
				}
				rowFields(t, rows[0], map[string]any{"name": tc.name, "scanned": float64(tc.scanned), "extracted": float64(tc.scanned), "dropped": float64(0), "extracted_tests": names, "dropped_tests": []any{}, "zero_test_event_packages": float64(1)})
				checkRecordedCounts(t, rows, disk, false)
			})
		}
	})
	// @ac AC-43
	t.Run("spec-ingest/AC-43/overlapping pairs", func(t *testing.T) {
		out, stderr := contributionRun(t, contributionWorkspace(t), overlapInputs, true)
		again, _ := contributionRun(t, contributionWorkspace(t), overlapInputs, true)
		suffixEqual(t, "repeated stdout", again, out)
		suffixEqual(t, "summary", stderr, "Scanned 5 test cases; extracted 2 (spec_id, ac_id) pairs; dropped 1 with no runner-visible annotation.\n")
		doc := evidenceDoc(t, out)
		contributionFields(t, doc, `{"totals":{"scanned":5,"extracted":2,"dropped":1},"entries_written":2}`)
		rows := jsonObjects(t, doc, "inputs", 4)
		for i, s := range []string{
			`{"file":"one.jsonl","extracted":1,"extracted_tests":["TestParcel/parcel/AC-01"]}`,
			`{"file":"part-a.xml","extracted":2,"extracted_tests":["Pair","Pair"]}`,
			`{"file":"part-b.xml","extracted":0,"dropped_tests":["skipme"]}`,
			`{"file":"one.jsonl","extracted":1,"extracted_tests":["TestParcel/parcel/AC-01"]}`,
		} {
			contributionFields(t, rows[i], s)
		}
		var sum float64
		for _, row := range rows {
			extracted, ok := row["extracted"].(float64)
			if !ok {
				t.Fatalf("expected numeric extracted count in row %v", row)
			}
			sum += extracted
		}
		if sum != 4 {
			t.Errorf("per-input extracted counts sum to %v, want 4", sum)
		}
		stream := jsonObjects(t, doc, "streams", 1)[0]
		contributionFields(t, stream, `{"name":"ci","scanned":5,"extracted":2,"dropped":1,"extracted_tests":["TestParcel/parcel/AC-01","Pair","Pair","TestParcel/parcel/AC-01"],"dropped_tests":["skipme"]}`)
	})
	// @ac AC-44
	t.Run("spec-ingest/AC-44/merge attribution", func(t *testing.T) {
		for _, flags := range []string{repeatedMerge, legacyMerge, mixedMerge} {
			t.Run(flags, func(t *testing.T) {
				dir := contributionWorkspace(t)
				out, _ := contributionRun(t, dir, flags, true)
				doc := evidenceDoc(t, out)
				contributionFields(t, doc, `{"ok":true,"mode":"merge","entries_written":1,"totals":{"scanned":null,"extracted":null,"dropped":null}}`)
				disk := evidenceDoc(t, suffixRead(t, filepath.Join(dir, ".specter-results.json")))
				if flags == repeatedMerge {
					contributionFields(t, doc, `{"input_files":["ci-a.json","ci-b.json","empty.json","ci-b.json"]}`)
					rows := jsonObjects(t, doc, "streams", 2)
					contributionFields(t, rows[0], `{"name":"ci","entries_written":1,"dropped":null,"extracted_tests":null,"dropped_tests":null}`)
					contributionFields(t, contributionObject(t, rows[0], "recorded_counts"), `{"scanned":4,"extracted":3,"zero_test_event_packages":0}`)
					contributionFields(t, rows[1], `{"name":"smoke","entries_written":0,"dropped":null,"extracted_tests":null,"dropped_tests":null}`)
					contributionFields(t, contributionObject(t, rows[1], "recorded_counts"), `{"scanned":0,"extracted":0,"zero_test_event_packages":1}`)
					sources := jsonObjects(t, rows[0], "sources", 3)
					for i, file := range []string{"ci-a.json", "ci-b.json", "ci-b.json"} {
						rowFields(t, sources[i], map[string]any{"file": file, "counts_recorded": true})
					}
					contributionFields(t, jsonObjects(t, rows[1], "sources", 1)[0], `{"file":"ci-a.json","counts_recorded":true}`)
					checkRecordedCounts(t, rows, disk, true)
					contributionFields(t, jsonObjects(t, disk, "results", 1)[0], `{"status":"failed","stream":"ci","spec_id":"parcel","ac_id":"AC-01"}`)
					return
				}
				rows := jsonObjects(t, doc, "streams", 1)
				contributionFields(t, rows[0], `{"name":"default","entries_written":1,"extracted_tests":null,"dropped_tests":null,"dropped":null}`)
				if flags == legacyMerge {
					contributionFields(t, doc, `{"input_files":["old.json"]}`)
					contributionFields(t, rows[0], `{"recorded_counts":null}`)
					contributionFields(t, jsonObjects(t, rows[0], "sources", 1)[0], `{"file":"old.json","counts_recorded":false}`)
				} else {
					contributionFields(t, doc, `{"input_files":["old.json","named.json"]}`)
					sources := jsonObjects(t, rows[0], "sources", 2)
					contributionFields(t, sources[0], `{"file":"old.json","counts_recorded":false}`)
					contributionFields(t, sources[1], `{"file":"named.json","counts_recorded":true}`)
					contributionFields(t, contributionObject(t, rows[0], "recorded_counts"), `{"scanned":1,"extracted":1,"zero_test_event_packages":0}`)
					checkRecordedCounts(t, rows, disk, true)
				}
			})
		}
	})
	// @ac AC-45
	t.Run("spec-ingest/AC-45/paired outputs", func(t *testing.T) {
		for _, flags := range []string{deadInputs, liveStream, quietStream, quietUnlabeled, overlapInputs, repeatedMerge, legacyMerge, mixedMerge, suffixInputs} {
			for _, verbosity := range []string{"", " --verbose"} {
				args := flags + verbosity + " --output out.json"
				t.Run(args, func(t *testing.T) {
					textDir, jsonDir := contributionWorkspace(t), contributionWorkspace(t)
					text, textErr := contributionRun(t, textDir, args, false)
					out, jsonErr := contributionRun(t, jsonDir, args, true)
					doc := evidenceDoc(t, out)
					file := suffixRead(t, filepath.Join(textDir, "out.json"))
					suffixEqual(t, "artifact", suffixRead(t, filepath.Join(jsonDir, "out.json")), file)
					suffixEqual(t, "stderr", jsonErr, textErr)
					var written int
					if _, err := fmt.Sscanf(text, "Wrote %d result entries to out.json", &written); err != nil {
						t.Fatal(err)
					}
					suffixEqual(t, "text stdout", text, fmt.Sprintf("Wrote %d result entries to out.json\n", written))
					rowFields(t, doc, map[string]any{"ok": true, "output_file": "out.json", "entries_written": float64(written)})
				})
			}
		}
	})
}

// These fixtures also drive the ingest rows in the system exit-code table.
type ingestFailureFixture struct {
	name, kind, cause string
	args              []string
}

var ingestFailureFixtures = []ingestFailureFixture{
	{"no input flags", "invalid_flag", "at least one of", nil},
	{"merge with junit", "invalid_flag", "cannot be combined with --junit", []string{"--merge", "input.json", "--junit", "live.xml"}},
	{"merge with go-test", "invalid_flag", "cannot be combined with --go-test", []string{"--merge", "input.json", "--go-test", "live.jsonl"}},
	{"merge with stream", "invalid_flag", "cannot be combined with --stream", []string{"--merge", "input.json", "--stream", "ci"}},
	{"empty stream name", "invalid_flag", "non-empty name", []string{"--junit", "live.xml", "--stream", ""}},
	{"malformed glob", "invalid_flag", "bad pattern", []string{"--junit", "["}},
	{"unmatched glob", "unmet_precondition", "no files matched", []string{"--junit", "*.absent"}},
	{"missing literal input", "unmet_precondition", "missing.jsonl", []string{"--go-test", "missing.jsonl"}},
	{"malformed JUnit XML", "unmet_precondition", "unexpected EOF", []string{"--junit", "bad.xml"}},
	{"malformed merge JSON", "unmet_precondition", "unexpected end of JSON input", []string{"--merge", "bad.json"}},
	{"oversized merge input", "unmet_precondition", "exceeds the 16777216 byte limit", []string{"--merge", "big.json"}},
	{"inconsistent prospective merge", "unmet_precondition", "merged artifact is inconsistent", []string{"--merge", "ci.json", "--merge", "smoke.json"}},
	{"oversized prospective merge", "unmet_precondition", "16777216 byte limit", []string{"--merge", "a.json", "--merge", "b.json"}},
	{"output write failure", "unmet_precondition", "write out.json", []string{"--junit", "live.xml"}},
	{"merge output write failure", "unmet_precondition", "write out.json", []string{"--merge", "input.json"}},
}

func prepareIngestFailure(t *testing.T, dir string, tc ingestFailureFixture) []string {
	t.Helper()
	suffixWrite(t, dir, "input.json", passedResult)
	suffixWrite(t, dir, "live.xml", suffixXML([]string{"parcel/AC-01"}))
	suffixWrite(t, dir, "live.jsonl", `{"Action":"pass","Package":"p","Test":"TestParcel/parcel/AC-01"}`)
	switch tc.name {
	case "malformed JUnit XML":
		suffixWrite(t, dir, "bad.xml", "<testsuite>")
	case "malformed merge JSON":
		suffixWrite(t, dir, "bad.json", "{")
	case "oversized merge input":
		path := filepath.Join(dir, "big.json")
		suffixWrite(t, dir, "big.json", "")
		if err := os.Truncate(path, (16<<20)+1); err != nil {
			t.Fatal(err)
		}
	case "inconsistent prospective merge":
		suffixWrite(t, dir, "ci.json", strings.ReplaceAll(declaresGo, `"go"`, `"ci"`))
		suffixWrite(t, dir, "smoke.json", strings.ReplaceAll(labelsUndeclaredWithNoBlock, "handwritten", "smoke"))
	case "oversized prospective merge":
		// Two distinct keys survive merging. Each input is below 16 MiB;
		// their combined ID bytes alone reach the cap before JSON framing.
		for _, name := range []string{"a", "b"} {
			id := strings.Repeat(name, 8<<20)
			suffixWrite(t, dir, name+".json", fmt.Sprintf(`{"results":[{"spec_id":"%s","ac_id":"AC-01","status":"passed"}]}`, id))
		}
	case "output write failure", "merge output write failure":
		if err := os.Mkdir(filepath.Join(dir, "out.json"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	return append(append([]string{"ingest"}, tc.args...), "--output", "out.json")
}

// @ac AC-46
func TestIngestContributionRefusals(t *testing.T) {
	t.Run("spec-ingest/AC-46/stop documents", func(t *testing.T) {
		for _, tc := range ingestFailureFixtures {
			states := []string{"absent"}
			if tc.name == "inconsistent prospective merge" || tc.name == "oversized prospective merge" {
				states = append(states, "sentinel")
			}
			for _, state := range states {
				t.Run(tc.name+"/"+state, func(t *testing.T) {
					var textErr string
					for _, format := range []string{"text", "json"} {
						dir := t.TempDir()
						args := prepareIngestFailure(t, dir, tc)
						path := filepath.Join(dir, "out.json")
						if state == "sentinel" {
							suffixWrite(t, dir, "out.json", "sentinel\n")
						}
						if format == "json" {
							args = append(args, "--json")
						}
						out, stderr, exit := runCLISplit(t, dir, args...)
						if exit != 1 || !strings.Contains(stderr, tc.cause) {
							t.Fatalf("%s exit %d, want 1 and %q on stderr: %s", format, exit, tc.cause, stderr)
						}
						if state == "sentinel" {
							suffixEqual(t, "existing output", suffixRead(t, path), "sentinel\n")
						} else if strings.HasSuffix(tc.name, "write failure") {
							entries, err := os.ReadDir(path)
							if err != nil || len(entries) != 0 {
								t.Fatalf("output directory changed: %v, %v", entries, err)
							}
						} else if _, err := os.Stat(path); !os.IsNotExist(err) {
							t.Fatalf("expected absent output: %v", err)
						}
						if format == "text" {
							suffixEqual(t, "text stdout", out, "")
							textErr = stderr
							continue
						}
						suffixEqual(t, "stderr", stderr, textErr)
						doc := evidenceDoc(t, out)
						contributionFields(t, doc, `{"entries":[],"summary":{"total_specs":0,"fully_covered":0,"partially_covered":0,"uncovered":0,"passing":0,"failing":0},"spec_candidates_count":0}`)
						reason := contributionObject(t, doc, "stop_reason")
						rowFields(t, reason, map[string]any{"kind": tc.kind})
						msg, ok := reason["message"].(string)
						if !ok || !strings.Contains(msg, tc.cause) {
							t.Errorf("stop_reason.message = %q, want cause %q", msg, tc.cause)
						}
						for _, key := range []string{"ok", "entries_written", "totals", "output_file", "mode"} {
							if _, present := doc[key]; present {
								t.Errorf("refusal carries success field %s", key)
							}
						}
					}
				})
			}
		}
	})
}
