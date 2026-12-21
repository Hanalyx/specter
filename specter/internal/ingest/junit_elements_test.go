// @spec spec-ingest
package ingest

import (
	"strings"
	"testing"
)

// @ac AC-56
func TestJUnitElementCase(t *testing.T) {
	for _, tc := range []struct {
		tag    string
		status Status
	}{{"Failure", StatusFailed}, {"ERROR", StatusErrored}, {"sKipped", StatusSkipped}} {
		t.Run("spec-ingest/AC-56/"+tc.tag, func(t *testing.T) {
			doc := `<TestSuites><TestSuite><TestCase name="Mixed/cart/AC-01"><` + tc.tag + `/></TestCase><TESTCASE name="Body"><SYSTEM-OUT>// @spec cart
// @ac AC-02</SYSTEM-OUT></TESTCASE></TestSuite></TestSuites>`
			file, err := ReadJUnitCases([]byte(doc))
			if err != nil || file.Scanned() != 2 || len(file.Results) != 2 {
				t.Fatalf("file=%+v err=%v", file, err)
			}
			for i, want := range []TestResult{{SpecID: "cart", ACID: "AC-01", Status: tc.status, Name: "Mixed/cart/AC-01"}, {SpecID: "cart", ACID: "AC-02", Status: StatusPassed, Name: "Body"}} {
				if file.Results[i] != want {
					t.Errorf("row %d got %+v want %+v", i, file.Results[i], want)
				}
			}
		})
	}
	t.Run("spec-ingest/AC-56/sibling", func(t *testing.T) {
		const doc = `<TestSuite><Properties><Property name="go.version" value="go1.27.3"/></Properties><TestCase classname="Pkg" name="Test/cart/AC-01"/><TestCase classname="Pkg" name="Test/cart/AC-01#01"><Failure/></TestCase></TestSuite>`
		for _, in := range []string{doc, strings.Replace(doc, `classname="Pkg"`, `classname="pkg"`, 1)} {
			file, err := ReadJUnitCases([]byte(in))
			if err != nil || file.Scanned() != 2 || (in == doc && (len(file.Results) != 2 || file.Results[1].Status != StatusFailed)) || (in != doc && len(file.DroppedTests) != 1) {
				t.Fatalf("file=%+v err=%v", file, err)
			}
		}
	})
	t.Run("spec-ingest/AC-56/malformed", func(t *testing.T) {
		if _, err := ReadJUnitCases([]byte("<testsuite></TestSuite>")); err == nil {
			t.Fatal("accepted mismatched XML")
		}
	})
}

// @ac AC-57
func TestJUnitSuiteTraversal(t *testing.T) {
	t.Run("spec-ingest/AC-57/depth", func(t *testing.T) {
		const depth = 512
		doc := strings.Repeat("<testsuite>", depth) + `<testcase name="cart/AC-02"><Failure/></testcase>` + strings.Repeat("</testsuite>", depth)
		file, err := ReadJUnitCases([]byte(doc))
		if err != nil || file.Scanned() != 1 || len(file.Results) != 1 || file.Results[0].Status != StatusFailed {
			t.Fatalf("file=%+v err=%v", file, err)
		}
	})
	t.Run("spec-ingest/AC-57/decoder limit", func(t *testing.T) {
		// The XML decoder may refuse extreme depth. It must never return
		// only the passing case when the failure lies beyond its limit.
		const depth = 12000
		doc := `<testsuite><testcase name="cart/AC-02"/>` + strings.Repeat("<testsuite>", depth) + `<testcase name="cart/AC-02"><failure/></testcase>` + strings.Repeat("</testsuite>", depth) + "</testsuite>"
		file, err := ReadJUnitCases([]byte(doc))
		if err != nil {
			if file.Scanned() != 0 {
				t.Fatalf("partial file=%+v err=%v", file, err)
			}
			return
		}
		if file.Scanned() != 2 || len(file.Results) != 2 || file.Results[1].Status != StatusFailed {
			t.Fatalf("lost failure: %+v", file)
		}
	})
	t.Run("spec-ingest/AC-57/order and suite boundaries", func(t *testing.T) {
		const doc = `<testsuite>
 <testsuite>
   <properties><property name="go.version" value="go1.27.3"/></properties>
   <testcase name="Test/cart/AC-01#01" classname="pkg"><failure/></testcase>
   <testcase name="cart/AC-02"/>
 </testsuite>
 <testcase name="Test/cart/AC-01" classname="pkg"/>
 <testsuite><testcase name="cart/AC-03"/></testsuite>
 <system-out><testcase name="cart/AC-04"/></system-out>
</testsuite>`
		file, err := ReadJUnitCases([]byte(doc))
		if err != nil || file.Scanned() != 4 || len(file.Results) != 3 || len(file.DroppedTests) != 1 || file.DroppedTests[0] != "Test/cart/AC-01#01" {
			t.Fatalf("file=%+v err=%v", file, err)
		}
		for i, want := range []string{"AC-01", "AC-02", "AC-03"} {
			if file.Results[i].ACID != want {
				t.Errorf("row %d got %+v want %s", i, file.Results[i], want)
			}
		}
		partial, err := ReadJUnitCases([]byte(strings.TrimSuffix(doc, "</testsuite>")))
		if err == nil || partial.Scanned() != 0 {
			t.Fatalf("partial=%+v err=%v", partial, err)
		}
	})
}
