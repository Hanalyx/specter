package annotation_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/Hanalyx/specter/internal/annotation"
)

type expectation struct {
	annotation.Result
	Valid *bool `json:"valid,omitempty"`
}
type contractCase struct {
	ID       string      `json:"id"`
	AC       string      `json:"ac"`
	Context  string      `json:"context"`
	Text     string      `json:"text"`
	Expected expectation `json:"expected"`
}

func contractCases(t *testing.T) []contractCase {
	t.Helper()
	data, err := os.ReadFile("../../testdata/annotation/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Spec        string         `json:"spec"`
		Version     string         `json:"version"`
		Description string         `json:"description"`
		Cases       []contractCase `json:"cases"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Spec != "spec-annotation" || corpus.Version != "1.1.0" || len(corpus.Cases) == 0 {
		t.Fatal("missing or incorrect grammar contract")
	}
	return corpus.Cases
}

func runCriterion(t *testing.T, ac string) {
	t.Helper()
	count := 0
	for _, c := range contractCases(t) {
		if c.AC != ac {
			continue
		}
		count++
		t.Run(c.ID, func(t *testing.T) {
			var previous []byte
			for invocation := 0; invocation < 2; invocation++ {
				var got expectation
				switch c.Context {
				case "source":
					got.Result = annotation.Source(c.Text)
				case "body":
					got.Result = annotation.Body(c.Text)
				case "name":
					got.Result = annotation.Name(c.Text)
				case "go-name":
					got.Result = annotation.GoName(c.Text)
				case "spec-id":
					v := annotation.ValidSpecID(c.Text)
					got.Valid = &v
				case "ac-id":
					v := annotation.ValidACID(c.Text)
					got.Valid = &v
				default:
					t.Fatalf("unknown corpus context %q", c.Context)
				}
				// Marshaling canonical API structs treats absent and empty ordered arrays
				// equally, while still comparing all tokens, flags, order and duplicates.
				actual, err := json.Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				expected, err := json.Marshal(c.Expected)
				if err != nil {
					t.Fatal(err)
				}
				if string(actual) != string(expected) {
					t.Errorf("invocation %d, context %s, text %q: got %s; want %s", invocation+1, c.Context, c.Text, actual, expected)
				}
				if invocation > 0 && string(actual) != string(previous) {
					t.Errorf("identical invocation changed output: %s then %s", previous, actual)
				}
				previous = actual
			}
		})
	}
	if count == 0 {
		t.Fatalf("no shared corpus cases for %s", ac)
	}
}

// @spec spec-annotation
// @ac AC-01
func TestMarkers(t *testing.T) {
	t.Run("spec-annotation/AC-01", func(t *testing.T) { runCriterion(t, "AC-01") })
}

// @spec spec-annotation
// @ac AC-02
func TestContexts(t *testing.T) {
	t.Run("spec-annotation/AC-02", func(t *testing.T) { runCriterion(t, "AC-02") })
}

// @spec spec-annotation
// @ac AC-03
func TestSpecIDs(t *testing.T) {
	t.Run("spec-annotation/AC-03", func(t *testing.T) { runCriterion(t, "AC-03") })
}

// @spec spec-annotation
// @ac AC-04
func TestACIDs(t *testing.T) {
	t.Run("spec-annotation/AC-04", func(t *testing.T) { runCriterion(t, "AC-04") })
}

// @spec spec-annotation
// @ac AC-05
func TestRawCandidates(t *testing.T) {
	t.Run("spec-annotation/AC-05", func(t *testing.T) { runCriterion(t, "AC-05") })
}

// @spec spec-annotation
// @ac AC-06
func TestLists(t *testing.T) {
	t.Run("spec-annotation/AC-06", func(t *testing.T) { runCriterion(t, "AC-06") })
}

// @spec spec-annotation
// @ac AC-07
func TestNames(t *testing.T) {
	t.Run("spec-annotation/AC-07", func(t *testing.T) { runCriterion(t, "AC-07") })
}

// @spec spec-annotation
// @ac AC-08
func TestCompleteness(t *testing.T) {
	t.Run("spec-annotation/AC-08", func(t *testing.T) { runCriterion(t, "AC-08") })
}

// @spec spec-annotation
// @ac AC-09
func TestCompetingRecords(t *testing.T) {
	t.Run("spec-annotation/AC-09", func(t *testing.T) { runCriterion(t, "AC-09") })
}

// @spec spec-annotation
// @ac AC-10
func TestSharedContract(t *testing.T) {
	t.Run("spec-annotation/AC-10", func(t *testing.T) { runCriterion(t, "AC-10") })
}

// @spec spec-annotation
// @ac AC-11
func TestHorizontalASCII(t *testing.T) {
	t.Run("spec-annotation/AC-11", func(t *testing.T) { runCriterion(t, "AC-11") })
}

// @spec spec-annotation
// @ac AC-12
func TestNameDelimiters(t *testing.T) {
	t.Run("spec-annotation/AC-12", func(t *testing.T) { runCriterion(t, "AC-12") })
}

// @spec spec-annotation
// @ac AC-13
func TestGoNameSuffixProjection(t *testing.T) {
	t.Run("spec-annotation/AC-13", func(t *testing.T) { runCriterion(t, "AC-13") })
}

// @spec spec-annotation
// @ac AC-14
func TestGoNameSuffixRejections(t *testing.T) {
	t.Run("spec-annotation/AC-14", func(t *testing.T) { runCriterion(t, "AC-14") })
}

// @spec spec-annotation
// @ac AC-15
func TestGoNameContextIsolation(t *testing.T) {
	t.Run("spec-annotation/AC-15", func(t *testing.T) { runCriterion(t, "AC-15") })
}
