package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// @spec spec-manifest
// @ac AC-78
func TestPrePushAnnotationGrammarCorpus(t *testing.T) {
	data, err := os.ReadFile("../../testdata/annotation/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			ID, Context, Text string
			Expected          struct{ Records []struct{ Line int } }
		}
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	sourceCases := 0
	check := func(t *testing.T, diff string, want bool) {
		t.Helper()
		if got := HasAnnotationDelta(diff); got != want {
			t.Errorf("HasAnnotationDelta(%q) = %v, want %v", diff, got, want)
		}
		summary := SummarizePushDiff([]FileChange{{Path: "impl.go", Status: 'A'}}, diff)
		if summary.AnnotationDelta != want {
			t.Errorf("summary delta for %q = %v, want %v", diff, summary.AnnotationDelta, want)
		}
		if len(summary.ImplFilesChanged) != 1 || summary.ImplFilesChanged[0] != "impl.go" {
			t.Fatalf("implementation classification lost: %+v", summary)
		}
		if got := ShouldBlockPush(summary); got != !want {
			t.Errorf("ShouldBlockPush = %v, want %v", got, !want)
		}
	}
	for _, c := range corpus.Cases {
		if c.Context != "source" {
			continue
		}
		sourceCases++
		lines := strings.Split(strings.ReplaceAll(c.Text, "\r\n", "\n"), "\n")
		if strings.HasSuffix(c.Text, "\n") {
			lines = lines[:len(lines)-1]
		}
		recorded := map[int]bool{}
		for _, r := range c.Expected.Records {
			if r.Line < 1 || r.Line > len(lines) {
				t.Fatalf("%s invalid recorded line %d", c.ID, r.Line)
			}
			recorded[r.Line] = true
		}
		for _, prefix := range []string{"+", "-"} {
			for _, ending := range []string{"\n", "\r\n"} {
				for _, final := range []bool{false, true} {
					suffix := ""
					if final {
						suffix = ending
					}
					variant := fmt.Sprintf("%s/%s/CRLF=%v/final=%v", c.ID, prefix, ending == "\r\n", final)
					for i, line := range lines {
						t.Run("spec-manifest/AC-78/"+variant+fmt.Sprintf("/line=%d", i+1), func(t *testing.T) { check(t, prefix+line+suffix, recorded[i+1]) })
					}
					projected := make([]string, len(lines))
					for i, line := range lines {
						projected[i] = prefix + line
					}
					t.Run("spec-manifest/AC-78/"+variant+"/whole", func(t *testing.T) { check(t, strings.Join(projected, ending)+suffix, len(c.Expected.Records) > 0) })
				}
			}
		}
	}
	if sourceCases == 0 {
		t.Fatal("no Source corpus cases exercised")
	}
	for name, diff := range map[string]string{"context": " // @spec a\n // @ac AC-01\n", "headers": "+++ // @spec a\n--- # @ac AC-01\n", "extra-plus": "++// @ac AC-01\n", "extra-minus": "--// @ac AC-01\n"} {
		t.Run("spec-manifest/AC-78/"+name, func(t *testing.T) { check(t, diff, false) })
	}
}
