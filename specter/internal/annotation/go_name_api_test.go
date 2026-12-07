package annotation_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Hanalyx/specter/internal/annotation"
)

// runGoNameAPIContract compares the complete pure API result with the manually
// recorded shared contract, including all ordered pairs and duplicates. Running
// every input twice in both orders also checks independence from prior calls.
func runGoNameAPIContract(t *testing.T, ac string, wantCases int) {
	t.Helper()
	var cases []contractCase
	for _, c := range contractCases(t) {
		if c.AC == ac {
			cases = append(cases, c)
		}
	}
	if len(cases) != wantCases {
		t.Fatalf("%s corpus cases = %d; want %d", ac, len(cases), wantCases)
	}
	for _, reverse := range []bool{false, true} {
		order := "forward"
		if reverse {
			order = "reverse"
		}
		t.Run(order, func(t *testing.T) {
			for index := range cases {
				if reverse {
					index = len(cases) - 1 - index
				}
				c := cases[index]
				t.Run(c.ID, func(t *testing.T) {
					want, err := json.Marshal(c.Expected)
					if err != nil {
						t.Fatal(err)
					}
					for invocation := 0; invocation < 2; invocation++ {
						var got expectation
						switch c.Context {
						case "go-name":
							got.Result = annotation.GoName(c.Text)
						case "name":
							got.Result = annotation.Name(c.Text)
						case "source":
							got.Result = annotation.Source(c.Text)
						case "body":
							got.Result = annotation.Body(c.Text)
						case "spec-id":
							valid := annotation.ValidSpecID(c.Text)
							got.Valid = &valid
						case "ac-id":
							valid := annotation.ValidACID(c.Text)
							got.Valid = &valid
						default:
							t.Fatalf("unexpected context %q", c.Context)
						}
						// The API's omitempty fields equate empty and nil slices;
						// every populated field, order and duplicate is compared.
						actual, err := json.Marshal(got)
						if err != nil {
							t.Fatal(err)
						}
						if !bytes.Equal(actual, want) {
							t.Errorf("invocation %d, context %s, text %q: got %s; want %s", invocation+1, c.Context, c.Text, actual, want)
						}
					}
				})
			}
		})
	}
}

// @spec spec-annotation
// @ac AC-13
func TestGoNameAPISuffixProjection(t *testing.T) {
	t.Run("spec-annotation/AC-13", func(t *testing.T) {
		runGoNameAPIContract(t, "AC-13", 8)
	})
}

// @spec spec-annotation
// @ac AC-14
func TestGoNameAPIInvalidSuffixesAndControls(t *testing.T) {
	t.Run("spec-annotation/AC-14", func(t *testing.T) {
		runGoNameAPIContract(t, "AC-14", 23)
	})
}

// @spec spec-annotation
// @ac AC-15
func TestGoNameAPIContextBoundaries(t *testing.T) {
	t.Run("spec-annotation/AC-15", func(t *testing.T) {
		runGoNameAPIContract(t, "AC-15", 6)
	})
}
