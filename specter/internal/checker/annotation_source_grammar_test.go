// @spec spec-check
package checker

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/schema"
)

type referenceGrammarRecord struct {
	Tag   string
	Line  int
	Raw   []string
	Valid []bool
}
type referenceGrammarWant struct {
	kind, token string
	line        int
}

func referenceGrammarAssert(t *testing.T, text string, specs []schema.SpecAST, want []referenceGrammarWant) {
	t.Helper()
	files := map[string]string{"case_test.go": text}
	got := CheckTestAnnotations(files, specs)
	if again := CheckTestAnnotations(files, specs); !reflect.DeepEqual(got, again) {
		t.Fatal("nondeterministic diagnostics")
	}
	if len(got) != len(want) {
		t.Errorf("diagnostics=%+v; want %+v", got, want)
		return
	}
	for i, d := range got {
		w := want[i]
		quoted := strconv.Quote(w.token)
		if d.Kind != w.kind || d.Severity != "error" || !strings.Contains(d.Message, fmt.Sprintf("case_test.go:%d", w.line)) || (!strings.Contains(d.Message, w.token) && !strings.Contains(d.Message, quoted[1:len(quoted)-1])) {
			t.Errorf("diagnostic=%+v; want %+v", d, w)
		}
		if w.token == "" && !strings.Contains(d.Message, `""`) {
			t.Errorf("empty candidate missing: %+v", d)
		}
	}
}

// @ac AC-56
func TestReferenceGrammarSourceCorpus(t *testing.T) {
	t.Run("spec-check/AC-56/recorded source contract", func(t *testing.T) {
		var corpus struct {
			Cases []struct {
				ID, Context, Text string
				Expected          struct{ Records []referenceGrammarRecord }
			}
		}
		b, err := os.ReadFile("../../testdata/annotation/contract.json")
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(b, &corpus); err != nil {
			t.Fatal(err)
		}
		like := regexp.MustCompile(`(?i)\bac[-_]?\d+\w*\b`)
		n := 0
		addedSource := 0
		for _, c := range corpus.Cases {
			if c.Context != "source" {
				continue
			}
			if c.ID == "go-context-ac15-source" {
				addedSource++
			} else {
				n++
			}
			for _, known := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/known=%t", c.ID, known), func(t *testing.T) {
					specs := []schema.SpecAST{makeSpecWithACs("seed", "AC-01")}
					if known {
						specs = append(specs, makeSpecWithACs("a", "AC-02"))
					}
					declared := map[string]bool{"seed": true}
					var want []referenceGrammarWant
					for _, r := range c.Expected.Records {
						if r.Tag == "spec" {
							raw := ""
							valid := false
							if len(r.Raw) > 0 {
								raw = r.Raw[0]
								valid = r.Valid[0]
							}
							if valid && ((raw == "a" && known) || raw == "seed") {
								declared[raw] = true
							} else {
								want = append(want, referenceGrammarWant{"unknown_spec_ref", raw, r.Line + 1})
							}
						} else {
							for i, raw := range r.Raw {
								kind := ""
								if !r.Valid[i] {
									if like.MatchString(raw) {
										kind = "malformed_ac_id"
									}
								} else if raw != "AC-01" && !(raw == "AC-02" && declared["a"]) {
									kind = "unknown_ac_ref"
								}
								if kind != "" {
									want = append(want, referenceGrammarWant{kind, raw, r.Line + 1})
								}
							}
						}
					}
					referenceGrammarAssert(t, "// @spec seed\n"+c.Text, specs, want)
				})
			}
		}
		if addedSource != 1 {
			t.Fatalf("AC-15 source contexts=%d; want 1", addedSource)
		}
		if n != 61 {
			t.Fatalf("source cases=%d; want 61", n)
		}
	})
}

// @ac AC-49
func TestReferenceGrammarUnionAndCascade(t *testing.T) {
	t.Run("spec-check/AC-49/whole candidates union cascade duplicates and masking", func(t *testing.T) {
		specs := []schema.SpecAST{makeSpecWithACs("a", "AC-01"), makeSpecWithACs("b", "AC-02")}
		for _, marker := range []string{"//", "#", "*"} {
			t.Run(marker, func(t *testing.T) {
				line := func(s string) string { return marker + " " + s + "\n" }
				for _, raw := range []string{"a!", "A", "a_b", ""} {
					referenceGrammarAssert(t, line("@spec "+raw), specs, []referenceGrammarWant{{"unknown_spec_ref", raw, 1}})
				}
				referenceGrammarAssert(t, line("@spec a")+line("@spec b")+line("@ac AC-01,AC-02;AC-99 AC-99 AC-1 ac-01 AC_01 AC-01x (AC-01) prose acceleration"), specs, []referenceGrammarWant{{"unknown_ac_ref", "AC-99", 3}, {"unknown_ac_ref", "AC-99", 3}, {"malformed_ac_id", "AC-1", 3}, {"malformed_ac_id", "ac-01", 3}, {"malformed_ac_id", "AC_01", 3}, {"malformed_ac_id", "AC-01x", 3}, {"malformed_ac_id", "(AC-01)", 3}})
				referenceGrammarAssert(t, line("@ac AC-99 AC-1")+line("@spec absent")+line("@ac AC-99 AC-1")+line("@spec a")+line("@spec absent")+line("@ac AC-01"), specs, []referenceGrammarWant{{"malformed_ac_id", "AC-1", 1}, {"unknown_spec_ref", "absent", 2}, {"malformed_ac_id", "AC-1", 3}, {"unknown_spec_ref", "absent", 5}})
				referenceGrammarAssert(t, line("@spec a")+line("@ac AC-01 prose acceleration"), specs, nil)
			})
		}
	})
}

// @ac AC-57
func TestReferenceGrammarBlockAnchoring(t *testing.T) {
	t.Run("spec-check/AC-57/bare and star block source lines", func(t *testing.T) {
		specs := []schema.SpecAST{makeSpecWithACs("ma-spec", "AC-01")}
		referenceGrammarAssert(t, "/*\n@spec absent\n@ac AC-1\n*/", specs, nil)
		referenceGrammarAssert(t, "/*\n * @spec ma-spec\n * @ac AC-01\n */", specs, nil)
		referenceGrammarAssert(t, "/*\n * @spec absent\n * @ac AC-1\n */", specs, []referenceGrammarWant{{"unknown_spec_ref", "absent", 2}, {"malformed_ac_id", "AC-1", 3}})
	})
}

// @ac AC-49
func TestReferenceGrammarLiteralMasking(t *testing.T) {
	t.Run("spec-check/AC-49/literal masking keeps real source control", func(t *testing.T) {
		specs := []schema.SpecAST{makeSpecWithACs("a", "AC-01")}

		for _, quote := range []string{"`", `"""`, "'''"} {
			referenceGrammarAssert(t, "value = "+quote+"\n// @spec absent\n# @ac AC-1\n* @spec absent\n"+quote+"\n// @spec a\n// @ac AC-01\n// @spec absent\n// @ac AC-1", specs, []referenceGrammarWant{{"unknown_spec_ref", "absent", 8}, {"malformed_ac_id", "AC-1", 9}})
		}
		referenceGrammarAssert(t, "// @spec absent\n// @ac AC-1", specs, []referenceGrammarWant{{"unknown_spec_ref", "absent", 1}, {"malformed_ac_id", "AC-1", 2}})
	})
}
