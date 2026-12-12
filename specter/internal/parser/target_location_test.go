// @spec spec-check
package parser

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// @ac AC-92
func TestScopedCheckIDLocations(t *testing.T) {
	t.Run("spec-check/AC-92/source lines identify the actual ID keys", func(t *testing.T) {
		const source = `spec:
  'id':
    location-demo
  version: 1.0.0
  status: approved
  tier: 2
  context: {system: Test, feature: Review}
  objective: {summary: Locate the selected ID.}
  constraints: [{id: C-01, description: A constraint}]
  acceptance_criteria:
    - description: First criterion.
      inputs:
        second: &second {id: AC-02, description: Second criterion.}
        first_defaults: &first_defaults {id: AC-03, description: Third criterion.}
        other_defaults: &other_defaults {id: AC-04}
        id: AC-01
      id: AC-01
    - *second
    - <<: [*first_defaults, *other_defaults]
    - <<: *first_defaults
      id: AC-04
`
		result := ParseSpec(source)
		if !result.OK {
			t.Fatalf("parse: %v", result.Errors)
		}
		checkIDLine := func(value any, want int) {
			t.Helper()
			line := reflect.ValueOf(value).FieldByName("IDLine")
			if !line.IsValid() || line.Int() != int64(want) {
				t.Errorf("IDLine = %v, want %d", line, want)
			}
		}
		checkIDLine(*result.Value, 2)
		for i, want := range []int{17, 13, 14, 21} {
			checkIDLine(result.Value.AcceptanceCriteria[i], want)
		}
		for _, marshal := range []func(any) ([]byte, error){json.Marshal, yaml.Marshal} {
			b, err := marshal(result.Value)
			if err != nil {
				t.Fatal(err)
			}
			if text := strings.ToLower(string(b)); strings.Contains(text, "idline") || strings.Contains(text, "id_line") {
				t.Errorf("source lines leaked into serialized spec: %s", b)
			}
		}
	})
}
