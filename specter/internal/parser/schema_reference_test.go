// @spec spec-parse
package parser

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// Follow declarations only. Conditional schemas constrain existing fields,
// and free-form maps have no declared keys to document.
type referenceSchema struct {
	Properties map[string]referenceSchema `json:"properties"`
	Defs       map[string]referenceSchema `json:"$defs"`
	Items      *referenceSchema           `json:"items"`
}

type referenceFields map[string]bool

func (fields referenceFields) collect(prefix string, schema referenceSchema) {
	for name, child := range schema.Properties {
		key := prefix + "." + name
		fields[key] = true
		fields.collect(key, child)
	}
	if schema.Items != nil {
		fields.collect(prefix, *schema.Items)
	}
}

func tableFields(t *testing.T, doc string) referenceFields {
	t.Helper()
	// The two top-level tables describe the contents of the spec wrapper.
	sections := map[string]string{
		"Required Fields": "spec", "Optional Fields": "spec",
		"Context Object": "spec.context", "Objective Object": "spec.objective",
		"Environment Object": "spec.environment", "Generated From Object": "spec.generated_from",
		"Integer comparisons": "constraint.comparison",
		"Constraint Object":   "constraint", "Constraint Validation Object": "constraint_validation",
		"Acceptance Criterion Object": "acceptance_criterion", "Error Case Object": "acceptance_criterion.error_cases",
		"Dependency Reference Object": "dependency_ref", "Changelog Entry Object": "changelog_entry",
		"Changelog Change Object": "changelog_entry.changes",
	}
	fields := referenceFields{}
	var heading, owner string
	for line := range strings.SplitSeq(doc, "\n") {
		line = strings.TrimSpace(line)
		if title, ok := strings.CutPrefix(line, "## "); ok {
			heading = title
		}
		if !strings.HasPrefix(line, "|") {
			owner = ""
			continue
		}
		name, _, ok := strings.Cut(strings.TrimPrefix(line, "|"), "|")
		name = strings.TrimSpace(name)
		if name == "Field" {
			owner = sections[heading]
			if owner == "" {
				t.Fatalf("unmapped field table under %q", heading)
			}
			continue
		}
		if owner == "" || strings.HasPrefix(name, "---") {
			continue
		}
		if !ok || name == "" {
			t.Fatalf("invalid field row under %q: %s", heading, line)
		}
		fields[owner+"."+strings.Trim(name, "`")] = true
	}
	return fields
}

func fieldDifference(a, b referenceFields) []string {
	diff := maps.Clone(a)
	for k := range b {
		delete(diff, k)
	}
	return slices.Sorted(maps.Keys(diff))
}

func TestSchemaReference(t *testing.T) {
	raw, err := SchemaBytes()
	if err != nil {
		t.Fatal(err)
	}
	var schema referenceSchema
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	want := referenceFields{}
	want.collect("spec", schema.Properties["spec"])
	for name, def := range schema.Defs {
		want.collect(name, def)
	}
	doc, err := os.ReadFile("../../docs/SPEC_SCHEMA_REFERENCE.md")
	if err != nil {
		t.Fatal(err)
	}
	// @ac AC-27
	t.Run("spec-parse/AC-27/schema and reference agree", func(t *testing.T) {
		got := tableFields(t, string(doc))
		if missing := fieldDifference(want, got); len(missing) > 0 {
			t.Errorf("missing fields in reference: %v", missing)
		}
		if extra := fieldDifference(got, want); len(extra) > 0 {
			t.Errorf("extra fields in reference: %v", extra)
		}
	})
	// @ac AC-28
	t.Run("spec-parse/AC-28/identify both sides of a renamed field", func(t *testing.T) {
		changed := strings.Replace(string(doc), "| `approval_gate` |", "| `unknown_field` |", 1)
		got := tableFields(t, changed)
		if missing := fieldDifference(want, got); !slices.Equal(missing, []string{"acceptance_criterion.approval_gate"}) {
			t.Errorf("missing fields: %v", missing)
		}
		if extra := fieldDifference(got, want); !slices.Equal(extra, []string{"acceptance_criterion.unknown_field"}) {
			t.Errorf("extra fields: %v", extra)
		}
	})
}
