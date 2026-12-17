// @spec spec-parse
package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// @ac AC-19
func TestParseValidationCompatibility(t *testing.T) {
	// SSRB-107 section 7.1 keeps the legacy object during the warning period.
	// The current release still accepts it silently.
	for _, tc := range []struct {
		name, operand string
		want          any
	}{
		{"absent", "", nil},
		{"string", `"03"`, "03"},
		{"number", "0", float64(0)},
		{"boolean", "false", false},
		{"list", `["One", "Two"]`, []any{"One", "Two"}},
	} {
		t.Run("spec-parse/AC-19/validation/"+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			spec := minimalValidSpec("retries", 1)
			if tc.operand != "" {
				spec = strings.Replace(spec, "enforcement: error", "enforcement: error\n      validation: {field: retries, rule: max, value: "+tc.operand+"}", 1)
			}
			writeSpec(t, dir, "retries.spec.yaml", spec)
			text, stderr, exit := runCLISplit(t, dir, "parse")
			if exit != 0 || stderr != "" || strings.Contains(text, "deprecated") {
				t.Fatalf("parse exit=%d stdout=%q stderr=%q", exit, text, stderr)
			}
			stdout, stderr, exit := runCLISplit(t, dir, "parse", "--json")
			if exit != 0 || stderr != "" {
				t.Fatalf("parse --json exit=%d stderr=%q", exit, stderr)
			}
			var report struct {
				OK    bool
				Value struct{ Constraints []map[string]any }
			}
			if err := json.Unmarshal([]byte(stdout), &report); err != nil || !report.OK || len(report.Value.Constraints) != 1 {
				t.Fatalf("parse --json %v: %s", err, stdout)
			}
			got, present := report.Value.Constraints[0]["validation"]
			if tc.operand == "" {
				if present {
					t.Errorf("unexpected validation object: %#v", got)
				}
				return
			}
			want := map[string]any{"field": "retries", "rule": "max", "value": tc.want}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("validation=%#v want %#v", got, want)
			}
		})
	}
}
