// @spec spec-ingest
package ingest

import (
	"encoding/json"
	"os"
	"testing"
)

// @ac AC-58
func TestSuffixTransport(t *testing.T) {
	t.Run("spec-ingest/AC-58/supplemental corpus transports", func(t *testing.T) {
		var corpus struct {
			Cases []struct{ ID, Context, Text string }
		}
		data, err := os.ReadFile("../../testdata/annotation/contract.json")
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, &corpus); err != nil {
			t.Fatal(err)
		}
		input := func(context, want string) string {
			t.Helper()
			var text string
			for _, c := range corpus.Cases {
				if c.ID != "go-context-ac15-"+context {
					continue
				}
				if text != "" || c.Context != context || c.Text != want {
					t.Fatalf("unexpected or duplicate corpus case: %+v", c)
				}
				text = c.Text
			}
			if text == "" {
				t.Fatalf("missing corpus case for %s", context)
			}
			return text
		}
		name := input("name", "user-create/AC-03#01")
		body := input("body", "// @spec user-create#01\n// @ac AC-03#01")
		const valid = "// @spec fallback-body\n// @ac AC-05"
		for _, tc := range []struct{ kind, format, name, class, body, spec, ac string }{
			{"Go name", "go", name, "", "", "user-create", "AC-03"},
			{"JUnit name", "junit", name, "", "", "", ""},
			{"JUnit classname", "junit", "Plain", name, "", "", ""},
			{"class before body", "junit", name, "fallback-class/AC-04", valid, "fallback-class", "AC-04"},
			{"name to body", "junit", name, "", valid, "fallback-body", "AC-05"},
			{"class to body", "junit", "Plain", name, valid, "fallback-body", "AC-05"},
			{"invalid Go body", "go", "Plain", "", body, "", ""},
			{"invalid JUnit body", "junit", "Plain", "", body, "", ""},
			{"Go recovery", "go", "Plain", "", body + "\n" + valid, "fallback-body", "AC-05"},
			{"JUnit recovery", "junit", "Plain", "", body + "\n" + valid, "fallback-body", "AC-05"},
		} {
			t.Run(tc.kind, func(t *testing.T) {
				payload := grammarJUnit(tc.name, tc.class, tc.body, "")
				if tc.format == "go" {
					payload = grammarGo(tc.name, tc.body, "pass")
				}
				var want []TestResult
				var drops []string
				if tc.spec == "" {
					drops = []string{tc.name}
				} else {
					want = []TestResult{{SpecID: tc.spec, ACID: tc.ac, Name: tc.name, Status: StatusPassed}}
				}
				grammarCheck(t, tc.format, payload, want, 1, drops)
			})
		}
	})
}
