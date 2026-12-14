// @spec spec-ingest
package ingest

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// @ac AC-55
func TestJUnitDuplicateOutcome(t *testing.T) {
	const props = `<properties><property name="go.version" value="go1.27.3"/></properties>`
	const plain = "TestDup/cart/AC-01"
	const dup = plain + "#01"
	testcase := func(name, class, children string) string {
		return fmt.Sprintf(`<testcase name="%s" classname="%s">%s</testcase>`, name, class, children)
	}
	suite := func(metadata, cases string) string {
		return "<testsuite>" + metadata + cases + "</testsuite>"
	}
	base := testcase(plain, "pkg", "")
	failure := testcase(dup, "pkg", "<failure/>")
	for _, tc := range []struct {
		name, document, target, ac string
		status                     Status
		dropped                    int
	}{
		{"duplicate last", suite(props, base+failure), dup, "AC-01", StatusFailed, 0},
		{"duplicate first", suite(props, failure+base), dup, "AC-01", StatusFailed, 0},
		{"error", suite(props, base+testcase(dup, "pkg", "<error/>")), dup, "AC-01", StatusErrored, 0},
		{"chain", suite(props, base+testcase(dup+"#02", "pkg", "<failure/>")), dup + "#02", "AC-01", StatusFailed, 0},
		{"ancestor", suite(props, base+testcase("TestDup/cart#01/AC-01", "pkg", "<failure/>")), "TestDup/cart#01/AC-01", "AC-01", StatusFailed, 0},
		{"no property", suite("", base+failure), dup, "", "", 1},
		{"blank property", suite(strings.Replace(props, "go1.27.3", " ", 1), base+failure), dup, "", "", 1},
		{"no sibling", suite(props, failure), dup, "", "", 1},
		{"different suite", "<testsuites>" + suite(props, base) + suite(props, failure) + "</testsuites>", dup, "", "", 1},
		{"different class", suite(props, base+testcase(dup, "other", "<failure/>")), dup, "", "", 1},
		{"empty class", suite(props, testcase(plain, "", "")+testcase(dup, "", "<failure/>")), dup, "", "", 1},
		{"different path", suite(props, testcase("Other/cart/AC-01", "pkg", "")+failure), dup, "", "", 1},
		{"invalid suffix", suite(props, base+testcase(plain+"#001", "pkg", "<failure/>")), plain + "#001", "", "", 1},
		{"passing", suite(props, base+testcase(dup, "pkg", "")), dup, "", "", 1},
		{"skipped", suite(props, base+testcase(dup, "pkg", "<skipped/>")), dup, "", "", 1},
		{"name precedence", suite(props, base+testcase(dup+"/cart/AC-02", "pkg", "<error/>")), dup + "/cart/AC-02", "AC-02", StatusErrored, 0},
		{"body precedence", suite(props, base+testcase(dup, "pkg", "<failure/><system-out>// @spec cart\n// @ac AC-02</system-out>")), dup, "AC-02", StatusFailed, 0},
		{"classname precedence", suite(props, testcase(plain, "cart/AC-02", "")+testcase(dup, "cart/AC-02", "<error/>")), dup, "AC-02", StatusErrored, 0},
	} {
		t.Run("spec-ingest/AC-55/"+tc.name, func(t *testing.T) {
			file, err := ReadJUnitCases([]byte(tc.document))
			if err != nil {
				t.Fatal(err)
			}
			if file.Scanned() != strings.Count(tc.document, "<testcase ") || len(file.DroppedTests) != tc.dropped {
				t.Fatalf("unexpected counts: %+v", file)
			}
			var actual []TestResult
			for _, r := range file.Results {
				if r.Name == tc.target {
					actual = append(actual, r)
				}
			}
			var want []TestResult
			if tc.ac != "" {
				want = []TestResult{{Name: tc.target, SpecID: "cart", ACID: tc.ac, Status: tc.status}}
			}
			if !slices.Equal(actual, want) {
				t.Fatalf("results for %s = %+v, want %+v", tc.target, actual, want)
			}
			if tc.name == "duplicate first" && !slices.Equal(file.ExtractedTests, []string{dup, plain}) {
				t.Fatalf("order = %v", file.ExtractedTests)
			}
		})
	}
}
