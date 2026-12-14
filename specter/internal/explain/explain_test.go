// Pure-function tests for the internal/explain package.
//
// @spec spec-explain
package explain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// Parity test: internal/explain/annotation_reference.md must match
// docs/TEST_ANNOTATION_REFERENCE.md byte-for-byte. The embed directive needs
// an in-package target; this keeps the two copies in sync.
func TestAnnotationReference_ParityWithDocs(t *testing.T) {
	t.Run("spec-explain/annotation-reference mirrors docs copy byte-for-byte", func(t *testing.T) {
		// Walk up to the specter module root so the test runs from any cwd.
		docsPath, err := findDocsCopy()
		if err != nil {
			t.Fatalf("locate docs copy: %v", err)
		}
		canonical, err := os.ReadFile(docsPath)
		if err != nil {
			t.Fatalf("read docs copy: %v", err)
		}
		embedded := AnnotationReference()
		if string(canonical) != embedded {
			t.Fatalf("annotation_reference.md drifted from docs/TEST_ANNOTATION_REFERENCE.md\n"+
				"  run: cp docs/TEST_ANNOTATION_REFERENCE.md internal/explain/annotation_reference.md\n"+
				"  canonical %d bytes, embedded %d bytes", len(canonical), len(embedded))
		}
	})
}

func findDocsCopy() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "docs", "TEST_ANNOTATION_REFERENCE.md")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

func TestRenderSchemaReference_ContainsRequiredFields(t *testing.T) {
	t.Run("spec-explain/render-schema-reference covers required top-level fields", func(t *testing.T) {
		// Load schema bytes via the parser package's exported helper. Done here
		// without importing parser to avoid a package cycle (parser doesn't
		// import explain, but explain_test in this package would). Use the
		// embedded asset directly.
		schemaPath, err := findSchema()
		if err != nil {
			t.Fatalf("locate schema: %v", err)
		}
		schemaJSON, err := os.ReadFile(schemaPath)
		if err != nil {
			t.Fatalf("read schema: %v", err)
		}
		out, err := RenderSchemaReference(schemaJSON)
		if err != nil {
			t.Fatalf("RenderSchemaReference: %v", err)
		}
		for _, field := range []string{"spec.id", "spec.version", "spec.status", "spec.tier"} {
			if !strings.Contains(out, field) {
				t.Errorf("expected %q in schema reference, got:\n%s", field, out)
			}
		}
	})
}

func TestRenderSchemaField_UnknownPath_DidYouMean(t *testing.T) {
	t.Run("spec-explain/unknown-field-path returns did-you-mean", func(t *testing.T) {
		schemaPath, err := findSchema()
		if err != nil {
			t.Fatalf("locate schema: %v", err)
		}
		schemaJSON, err := os.ReadFile(schemaPath)
		if err != nil {
			t.Fatalf("read schema: %v", err)
		}
		_, err = RenderSchemaField(schemaJSON, "spec.accptance_criteria")
		if err == nil {
			t.Fatal("expected error for unknown field path, got nil")
		}
		msg := err.Error()
		if !strings.Contains(msg, "unknown field path") {
			t.Errorf("expected 'unknown field path' in error, got: %s", msg)
		}
		if !strings.Contains(strings.ToLower(msg), "did you mean") {
			t.Errorf("expected 'did you mean' suggestion, got: %s", msg)
		}
	})
}

func findSchema() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "internal", "parser", "spec-schema.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

// schemaRow returns the one schema-reference row for a top-level field.
func schemaRow(t *testing.T, out, field string) string {
	t.Helper()
	prefix := field + " "
	found := ""
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, prefix) {
			count++
			found = line
		}
	}
	if count != 1 {
		t.Fatalf("want exactly one row for %s, got %d in:\n%q", field, count, out)
	}
	return found
}

// @ac AC-23
func TestRenderSchemaReferenceShortensOnCharacterBoundary(t *testing.T) {
	t.Run("spec-explain/AC-23/schema reference cuts on a character boundary", func(t *testing.T) {
		// note: 51 characters, the 37th is the two-byte e-acute.
		// plain: 41 ASCII x characters.
		// short: 40 copies of e-acute, 40 characters and 80 bytes.
		schemaJSON := []byte(`{"type": "object", "properties": {"note": {"type": "string", "description": "Shows the count of declared specs abétail text here"}, "plain": {"type": "string", "description": "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}, "short": {"type": "string", "description": "éééééééééééééééééééééééééééééééééééééééé"}}}`)
		out, err := RenderSchemaReference(schemaJSON)
		if err != nil {
			t.Fatalf("RenderSchemaReference: %v", err)
		}

		t.Run("output is valid UTF-8", func(t *testing.T) {
			if !utf8.ValidString(out) {
				t.Errorf("output is not valid UTF-8:\n%q", out)
			}
		})

		for _, tc := range []struct {
			field, name, want string
		}{
			{"note", "long text cut after the two-byte character", "Shows the count of declared specs abé..."},
			{"plain", "41 ASCII characters cut to 37 plus dots", "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx..."},
			{"short", "40 two-byte characters print whole", "éééééééééééééééééééééééééééééééééééééééé"},
		} {
			t.Run(tc.field+"/"+tc.name, func(t *testing.T) {
				row := schemaRow(t, out, tc.field)
				if !strings.HasSuffix(row, " "+tc.want) {
					t.Errorf("%s row = %q, want it to end with %q", tc.field, row, tc.want)
				}
			})
		}
	})
}
