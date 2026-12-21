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
	// A warning belongs on stderr in both modes.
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
			wantWarnings := 0
			if tc.operand != "" {
				wantWarnings = 1
			}
			if exit != 0 || strings.Count(stderr, "deprecated") != wantWarnings || strings.Contains(text, "deprecated") {
				t.Fatalf("parse exit=%d stdout=%q stderr=%q", exit, text, stderr)
			}
			stdout, stderr, exit := runCLISplit(t, dir, "parse", "--json")
			if exit != 0 || strings.Count(stderr, "deprecated") != wantWarnings {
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

// @ac AC-29
func TestParseLegacyWarnings(t *testing.T) {
	t.Run("spec-parse/AC-29/one warning per constraint", func(t *testing.T) {
		dir := t.TempDir()
		spec := strings.Replace(minimalValidSpec("sample", 2), "enforcement: error", `validation: {field: retries, rule: max, value: 0}
    - id: C-02
      description: "Allowed roles"
      validation: {field: role, rule: enum, value: [A, B]}`, 1)
		writeSpec(t, dir, "sample.spec.yaml", spec)
		if out, stderr, exit := runCLISplit(t, dir, "diff", "specs/sample.spec.yaml", "specs/sample.spec.yaml"); exit != 0 || strings.Count(stderr, "deprecated") != 2 || strings.Contains(out, "deprecated") {
			t.Fatalf("diff exit=%d stdout=%q stderr=%q", exit, out, stderr)
		}
		for _, args := range [][]string{{"parse"}, {"parse", "--json"}, {"check", "--json"}, {"sync", "--json", "--only", "parse"}} {
			out, err, code := runCLISplit(t, dir, args...)
			if code != 0 || strings.Count(err, "deprecated") != 2 || (len(args) > 1 && !json.Valid([]byte(out))) {
				t.Fatalf("%v exit %d: %s %s", args, code, err, out)
			}
			for _, part := range []string{"sample", "C-01", "C-02", "retries", "max", "0", "role", "enum", `["A","B"]`, "v1.0.0", "description"} {
				if !strings.Contains(err, part) {
					t.Errorf("%v missing %s in %s", args, part, err)
				}
			}
		}
	})
}
