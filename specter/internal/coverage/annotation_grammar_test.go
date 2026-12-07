// @spec spec-coverage
package coverage

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Compare sets while also rejecting duplicate matches and duplicate AC IDs.
func assertGrammarMatches(t *testing.T, source string, want map[string]map[string]int) {
	t.Helper()
	got := map[string]map[string]int{}
	for _, m := range ExtractAnnotations(source, "case.test.ts") {
		if m.File != "case.test.ts" {
			t.Errorf("file = %q", m.File)
		}
		if _, exists := got[m.SpecID]; exists {
			t.Errorf("duplicate spec %q", m.SpecID)
		}
		lines := map[string]int{}
		for _, ac := range m.ACIDs {
			if _, exists := lines[ac]; exists {
				t.Errorf("duplicate AC %q", ac)
			}
			line, exists := m.Lines[ac]
			if !exists {
				t.Errorf("missing first line for %q", ac)
			}
			lines[ac] = line
		}
		if len(lines) != len(m.Lines) {
			t.Errorf("extra line entries: %v", m.Lines)
		}
		got[m.SpecID] = lines
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("matches = %v; want %v", got, want)
	}
}

// @ac AC-75
func TestAnnotationGrammarJSDoc(t *testing.T) {
	t.Run("spec-coverage/AC-75", func(t *testing.T) {
		assertGrammarMatches(t, "/**\n * @spec a\n * @ac AC-01\n */\n", map[string]map[string]int{"a": {"AC-01": 3}})
	})
}

// @ac AC-76
func TestAnnotationGrammarSpecTokens(t *testing.T) {
	t.Run("spec-coverage/AC-76", func(t *testing.T) {
		for i, candidate := range []string{"a", "a-", "a--b", "a0", "A", "a_b", "1a", "-a", "a.b", "a,b", "a;b", "a\u00a0b", ""} {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				want := map[string]map[string]int{}
				if i < 4 {
					want[candidate] = map[string]int{"AC-01": 2}
				}
				assertGrammarMatches(t, "// @spec "+candidate+"\n// @ac AC-01", want)
			})
		}
	})
}

// @ac AC-77
func TestAnnotationGrammarAssociation(t *testing.T) {
	t.Run("spec-coverage/AC-77", func(t *testing.T) {
		for i, line := range []string{"// @spec A", "// @spec a.b", "// @spec ", "* @spec a_b", "# @spec 1a", "// prose @spec b", "// @spec", "// @SPEC b", "prefix // @spec b"} {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				want := map[string]map[string]int{"a": {"AC-01": 3}, "b": {"AC-03": 7}}
				if i >= 5 {
					want["a"]["AC-02"] = 5
				}
				assertGrammarMatches(t, "// @ac AC-00\n// @spec a\n// @ac AC-01\n"+line+"\n// @ac AC-02\n// @spec b\n// @ac AC-03", want)
			})
		}
	})
}

// @ac AC-78
func TestAnnotationGrammarMixedACs(t *testing.T) {
	t.Run("spec-coverage/AC-78", func(t *testing.T) {
		assertGrammarMatches(t, "// @spec a\n// @ac AC-00,AC-001;\tAC-02 AC-02 AC-1 ac-03 AC_04 AC-05x xAC-06 AC-07. AC-１２ AC-08/AC-09 note\n// @ac \n// @ac AC-1\n// @ac AC-03\n// @spec b\n// @ac AC-02\n// @spec a\n// @ac AC-02 AC-10", map[string]map[string]int{"a": {"AC-00": 2, "AC-001": 2, "AC-02": 2, "AC-03": 5, "AC-10": 9}, "b": {"AC-02": 7}})
	})
}

type coverageCorpusRecord struct {
	Tag   string   `json:"tag"`
	Line  int      `json:"line"`
	Raw   []string `json:"raw"`
	Valid []bool   `json:"valid"`
}

// Project declared expectations, never production recognition or validation.
func projectCoverageCorpus(records []coverageCorpusRecord, hidden map[int]bool, seed bool) map[string]map[string]int {
	want := map[string]map[string]int{}
	active := ""
	shift := 0
	if seed {
		active = "seed"
		shift = 1
		want[active] = map[string]int{}
	}
	for _, r := range records {
		if hidden[r.Line] {
			continue
		}
		if r.Tag == "spec" {
			active = ""
			if len(r.Raw) > 0 && len(r.Valid) > 0 && r.Valid[0] {
				active = r.Raw[0]
				if want[active] == nil {
					want[active] = map[string]int{}
				}
			}
		} else if r.Tag == "ac" && active != "" {
			for i, raw := range r.Raw {
				if r.Valid[i] {
					if _, exists := want[active][raw]; !exists {
						want[active][raw] = r.Line + shift
					}
				}
			}
		}
	}
	return want
}

// This test-side quote walk only filters corpus record lines. It does not
// recognize annotations, validate IDs or call any production lexer.
func corpusHiddenLines(source string) map[int]bool {
	hidden := map[int]bool{}
	quote := ""
	for i, line := range strings.Split(source, "\n") {
		hidden[i+1] = quote != ""
		trimmed := strings.TrimLeft(line, " \t")
		if quote == "" && (strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "*")) {
			continue
		}
		for pos := 0; pos < len(line); {
			if line[pos] == '\\' {
				pos += 2
				continue
			}
			if quote != "" {
				if strings.HasPrefix(line[pos:], quote) {
					pos += len(quote)
					quote = ""
				} else {
					pos++
				}
				continue
			}
			found := false
			for _, delimiter := range []string{"\"\"\"", "'''", "`"} {
				if strings.HasPrefix(line[pos:], delimiter) {
					quote = delimiter
					pos += len(delimiter)
					found = true
					break
				}
			}
			if !found {
				pos++
			}
		}
	}
	return hidden
}

// @ac AC-79
func TestAnnotationGrammarSourceCorpus(t *testing.T) {
	t.Run("spec-coverage/AC-79", func(t *testing.T) {
		data, err := os.ReadFile("../../testdata/annotation/contract.json")
		if err != nil {
			t.Fatal(err)
		}
		var corpus struct {
			Cases []struct {
				ID       string `json:"id"`
				Context  string `json:"context"`
				Text     string `json:"text"`
				Expected struct {
					Records []coverageCorpusRecord `json:"records"`
				} `json:"expected"`
			} `json:"cases"`
		}
		if err := json.Unmarshal(data, &corpus); err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, c := range corpus.Cases {
			if c.Context != "source" {
				continue
			}
			count++
			for _, seed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/seed=%t", c.ID, seed), func(t *testing.T) {
					source := c.Text
					if seed {
						source = "// @spec seed\n" + source
					}
					want := projectCoverageCorpus(c.Expected.Records, corpusHiddenLines(c.Text), seed)
					for repeat := 0; repeat < 2; repeat++ {
						assertGrammarMatches(t, source, want)
					}
				})
			}
		}
		if count == 0 {
			t.Fatal("no source cases consumed")
		}
		t.Logf("consumed %d source cases, raw and seeded twice", count)
	})
}

// @ac AC-80
func TestAnnotationGrammarStringSuppression(t *testing.T) {
	t.Run("spec-coverage/AC-80", func(t *testing.T) {
		for _, d := range []string{"`", "\"\"\"", "'''"} {
			t.Run(d, func(t *testing.T) {
				assertGrammarMatches(t, "// @spec a\n// @ac AC-01\nx = "+d+"\n// @spec A\n// @spec ghost\n// @ac AC-99\n"+d+"\n// @ac AC-02", map[string]map[string]int{"a": {"AC-01": 2, "AC-02": 8}})
				// Visible counterfactual proves the hidden records would select ghost.
				assertGrammarMatches(t, "// @spec ghost\n// @ac AC-99", map[string]map[string]int{"ghost": {"AC-99": 2}})
			})
		}
	})
}

// @ac AC-82
func TestAnnotationGrammarLineEndings(t *testing.T) {
	t.Run("spec-coverage/AC-82", func(t *testing.T) {
		source := "// @spec a\r\n// @ac AC-01\r\n// @ac AC-01 AC-02\r\n"
		assertGrammarMatches(t, source, map[string]map[string]int{"a": {"AC-01": 2, "AC-02": 3}})
		assertGrammarMatches(t, strings.ReplaceAll(source, "\r\n", "\n"), map[string]map[string]int{"a": {"AC-01": 2, "AC-02": 3}})
		assertGrammarMatches(t, "// @spec a\n// @ac AC-01\r", map[string]map[string]int{"a": {}})
	})
}
