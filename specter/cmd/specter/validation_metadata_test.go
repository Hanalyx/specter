package main

import (
	"os"
	"strings"
	"testing"
)

// @spec spec-explain
// @ac AC-24
func TestConstraintValidationReference(t *testing.T) {
	t.Run("spec-explain/AC-24/metadata agrees with check and parse", func(t *testing.T) {
		dir := t.TempDir()
		const field = "spec.constraints.items.validation"
		const limit = "No command applies the rule to example values."
		out, code := runCLI(t, dir, "explain", "schema", field)
		if code != 0 || !strings.Contains(out, limit) {
			t.Errorf("field help: exit %d, output %s", code, out)
		}
		for _, path := range []string{"../../docs/SPEC_SCHEMA_REFERENCE.md", "../../specs/spec-check.spec.yaml"} {
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			text := string(body)
			if !strings.Contains(text, limit) || strings.Contains(text, "Enables deterministic checking by spec-check") ||
				strings.Contains(text, "Constraints with validation rules enable deterministic checking") {
				t.Errorf("%s must describe the limit on constraint.validation", path)
			}
		}
		spec := minimalValidSpec("addresses", 1)
		spec = strings.Replace(spec, "enforcement: error", "enforcement: error\n      validation: {field: postcode, rule: min, value: 8}", 1)
		spec = strings.Replace(spec, "priority: high", "priority: high\n      inputs: {postcode: 3}\n      expected_output: {accepted: true}", 1)
		writeSpec(t, dir, "addresses.spec.yaml", spec)
		if out, code := runCLI(t, dir, "check", "--concrete"); code != 0 || !strings.Contains(out, "All 1 specs passed") {
			t.Errorf("check with example below the minimum: exit %d, output %s", code, out)
		}
		writeSpec(t, dir, "addresses.spec.yaml", strings.Replace(spec, "value: 8", "value: eight", 1))
		if out, code := runCLI(t, dir, "parse"); code != 0 {
			t.Errorf("parse with a string operand: exit %d, output %s", code, out)
		}
		writeSpec(t, dir, "addresses.spec.yaml", strings.Replace(spec, "rule: min", "rule: unknown", 1))
		if out, code := runCLI(t, dir, "parse"); code != 1 || !strings.Contains(out, "validation.rule") {
			t.Errorf("parse with unknown rule: exit %d, output %s", code, out)
		}
	})
}
