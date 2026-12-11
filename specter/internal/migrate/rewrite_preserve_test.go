// @spec spec-doctor
package migrate

import (
	"bytes"
	"io"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

var preserveExamples = []string{
	"spec:\n  trust_level: high\n  id: a\n",
	"spec: {id: a, trust_level: high}",
	"spec: {id: a,\n  trust_level: high, version: 1.0.0}",
	"spec:\n  trust_level: high\n",
	"spec: &shared\n  trust_level: high\n  id: a\ncopy: *shared\n",
	"spec:\n  id: a\n  trust_level: &value high\n  other: *value\n",
	"spec:\n  id: a\n  trust_level: high\n---\nspec: {id: b, trust_level: high}\n",
	"spec:\r\n  id: a\r\n  'trust_level': low\r\n",
	"spec:\n  id: a\n  trust_level: |\n    high\n",
	"spec:\n  id: a\n  ? trust_level\n  : high\n",
	"spec:\n  trust_level: \n    high\n  id: a",
	"spec:\n  id: a\n  description: |\n    trust_level: high\n",
}

// readValues expands YAML aliases so a change in an aliased sibling is visible.
func readValues(t *testing.T, data []byte) []any {
	t.Helper()
	stream := yaml.NewDecoder(bytes.NewReader(data))
	var docs []any
	for {
		var v any
		err := stream.Decode(&v)
		if err == io.EOF {
			return docs
		}
		if err != nil {
			t.Fatalf("applied rewrite has invalid input or output YAML: %v\n%q", err, data)
		}
		docs = append(docs, v)
	}
}

func verifyTrustLevelRewrite(t *testing.T, input []byte) {
	t.Helper()
	got, applied, reason := stripTrustLevel(input)
	if !applied {
		if !bytes.Equal(input, got) {
			t.Fatalf("unapplied rewrite changed bytes: %q => %q", input, got)
		}
		return
	}
	if reason != "" {
		t.Fatalf("applied rewrite also refused: %q", reason)
	}
	want := readValues(t, input)
	for _, doc := range want {
		if root, ok := doc.(map[string]any); ok {
			if spec, ok := root["spec"].(map[string]any); ok {
				delete(spec, "trust_level")
			}
		}
	}
	if after := readValues(t, got); !reflect.DeepEqual(after, want) {
		t.Fatalf("rewrite changed other YAML data: %q => %q\ngot %#v, want %#v", input, got, after, want)
	}
}

// @ac AC-41
func TestTrustLevelRewritePreservesOtherData(t *testing.T) {
	t.Run("spec-doctor/AC-41/only the target key may change", func(t *testing.T) {
		for _, text := range preserveExamples {
			verifyTrustLevelRewrite(t, []byte(text))
		}
		for _, i := range []int{3, 4, 6} {
			input := []byte(preserveExamples[i])
			if _, applied, reason := stripTrustLevel(input); applied || reason == "" {
				t.Errorf("expected whole-file refusal for %q, applied=%v reason=%q", input, applied, reason)
			}
		}
	})
}

func FuzzTrustLevelRewritePreservesOtherData(f *testing.F) {
	for _, text := range preserveExamples {
		f.Add([]byte(text))
	}
	f.Fuzz(verifyTrustLevelRewrite)
}
