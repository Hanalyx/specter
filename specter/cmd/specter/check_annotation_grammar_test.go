// @spec spec-check
package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type referenceGrammarDiagnostic struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	SpecID   string `json:"spec_id"`
	Message  string `json:"message"`
}

func referenceGrammarCLI(t *testing.T, dir string, strict bool, want map[string]int, exit int) []referenceGrammarDiagnostic {
	t.Helper()
	args := []string{"check", "--test"}
	if strict {
		args = append(args, "--strict")
	}
	text, stderr, code := runCLISplit(t, dir, args...)
	stdout, jstderr, jcode := runCLISplit(t, dir, append(args, "--json")...)
	if code != exit || jcode != exit {
		t.Errorf("text/json exits=%d/%d; want %d; text=%s stderr=%s json=%s stderr=%s", code, jcode, exit, text, stderr, stdout, jstderr)
	}
	var doc struct {
		Diagnostics []referenceGrammarDiagnostic         `json:"diagnostics"`
		Summary     struct{ Errors, Warnings, Info int } `json:"summary"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("JSON: %v: %s (%s)", err, stdout, jstderr)
	}
	var fields struct {
		Diagnostics []map[string]json.RawMessage `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(stdout), &fields); err != nil {
		t.Fatal(err)
	}
	for _, d := range fields.Diagnostics {
		for _, key := range []string{"kind", "severity", "spec_id", "message"} {
			if _, ok := d[key]; !ok {
				t.Errorf("diagnostic missing %s: %v", key, d)
			}
		}
	}
	counts := map[string]int{}
	levels := map[string]int{}
	for _, d := range doc.Diagnostics {
		counts[d.Kind+"/"+d.Severity]++
		levels[d.Severity]++
		label := d.Severity
		if label == "warning" {
			label = "warn"
		}
		if !strings.Contains(text, label+" ["+d.Kind+"]") || !strings.Contains(text, d.Message) {
			t.Errorf("text missing JSON diagnostic %+v: %s", d, text)
		}
		if d.Message == "" {
			t.Errorf("missing diagnostic fields: %+v", d)
		}
	}
	for k, n := range want {
		if counts[k] != n {
			t.Errorf("%s count=%d; want %d; diagnostics=%+v", k, counts[k], n, doc.Diagnostics)
		}
	}
	for k, n := range counts {
		if want[k] != n {
			t.Errorf("unexpected %s count=%d; want %d", k, n, want[k])
		}
	}
	if doc.Summary.Errors != levels["error"] || doc.Summary.Warnings != levels["warning"] || doc.Summary.Info != levels["info"] {
		t.Errorf("summary=%+v; final severities=%v", doc.Summary, levels)
	}
	return doc.Diagnostics
}

// @ac AC-49
func TestCheckReferenceGrammarCLI(t *testing.T) {
	t.Run("spec-check/AC-49/raw references severity and format parity", func(t *testing.T) {
		for _, marker := range []string{"//", "#", "*"} {
			t.Run(map[string]string{"//": "slash", "#": "hash", "*": "star"}[marker], func(t *testing.T) {
				dir := t.TempDir()
				writeManifestWithStrictness(t, dir, "annotation")
				writeDefectSpec(t, dir, defectSpec{id: "a", tier: 3, acIDs: []string{"AC-01"}})
				writeDefectSpec(t, dir, defectSpec{id: "b", tier: 3, acIDs: []string{"AC-02"}})
				path := "case.test.ts"
				if marker == "#" {
					path = "case_test.py"
				}
				line := func(s string) string { return marker + " " + s + "\n" }
				manual := "// @reachable manual\n"
				if marker == "#" {
					manual = "# @reachable manual\n"
				}
				offset := 0
				writeSource := func(body string) {
					if marker == "*" {
						body = "/*\n" + body + " */\n"
					}
					writeRawFile(t, dir, path, manual+body)
				}
				if marker == "*" {
					offset = 1
				}
				t.Run("discovery control", func(t *testing.T) {
					writeSource(line("@spec absent") + line("@ac AC-1"))
					referenceGrammarCLI(t, dir, false, map[string]int{"unknown_spec_ref/error": 1, "malformed_ac_id/error": 1}, 1)
				})
				for _, raw := range []string{"a!", "A", "a_b", ""} {
					writeSource(line("@spec " + raw))
					ds := referenceGrammarCLI(t, dir, false, map[string]int{"unknown_spec_ref/error": 1}, 1)
					if len(ds) == 1 && (!strings.Contains(ds[0].Message, fmt.Sprintf("%s:%d", path, 2+offset)) || (raw != "" && !strings.Contains(ds[0].Message, raw)) || (raw == "" && !strings.Contains(ds[0].Message, `""`))) {
						t.Errorf("whole raw token/coordinate missing: %+v", ds)
					}
				}
				writeSource(line("@spec a") + line("@spec b") + line("@ac AC-01,AC-02;AC-99 AC-99 AC-1 ac-01 AC_01 AC-01x (AC-01) prose acceleration"))
				ds := referenceGrammarCLI(t, dir, false, map[string]int{"unknown_ac_ref/error": 2, "malformed_ac_id/error": 5}, 1)
				for _, d := range ds {
					if !strings.Contains(d.Message, fmt.Sprintf("%s:%d", path, 4+offset)) {
						t.Errorf("original line missing: %+v", d)
					}
				}
				writeSource(line("@spec a") + line("@ac AC-01 prose acceleration"))
				referenceGrammarCLI(t, dir, false, map[string]int{}, 0)
			})
		}
	})
}

// @ac AC-55
func TestCheckGrammarVerdictsCLI(t *testing.T) {
	t.Run("spec-check/AC-55/strictness and manual suppression", func(t *testing.T) {
		for _, mode := range []string{"zero-tolerance", "threshold", "annotation"} {
			for _, strict := range []bool{false, true} {
				for _, manual := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/strict=%t/manual=%t", mode, strict, manual), func(t *testing.T) {
						dir := t.TempDir()
						writeManifestWithStrictness(t, dir, mode)
						writeDefectSpec(t, dir, defectSpec{id: "a", tier: 3, acIDs: []string{"AC-01"}})
						mark := ""
						if manual {
							mark = "// @reachable manual\n"
						}
						writeRawFile(t, dir, "known_test.go", "package p\nimport \"testing\"\n"+mark+"// @spec a\n// @ac AC-01\nfunc TestNeutral(t *testing.T) { t.Log(\"// @ac AC-01\") }\n")
						writeRawFile(t, dir, "dynamic_test.go", "package p\n"+mark+"// @spec a\n// @ac AC-01\nvar dynamic = 1\n")
						want := map[string]int{}
						exit := 0
						if !manual {
							want["unreachable_annotation_unknown/warning"] = 1
							if mode != "annotation" {
								severity := "warning"
								if mode == "zero-tolerance" || strict {
									severity = "error"
									exit = 1
								}
								want["unreachable_annotation/"+severity] = 1
							}
						}
						ds := referenceGrammarCLI(t, dir, strict, want, exit)
						for _, d := range ds {
							if d.Kind == "unreachable_annotation" && (!strings.Contains(d.Message, "known_test.go:5") || !strings.Contains(d.Message, "a/AC-01")) {
								t.Errorf("target/coordinate missing: %+v", d)
							}
						}
						if manual {
							writeRawFile(t, dir, "reference_test.go", "package p\n// @reachable manual\n// @spec absent\n")
							referenceGrammarCLI(t, dir, strict, map[string]int{"unknown_spec_ref/error": 1}, 1)
						}
					})
				}
			}
		}
	})
}
