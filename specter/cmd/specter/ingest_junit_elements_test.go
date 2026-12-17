// @spec spec-ingest
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @ac AC-56
func TestJUnitMixedCaseGates(t *testing.T) {
	t.Run("spec-ingest/AC-56/status only", func(t *testing.T) {
		checkJUnitGates(t, `<testsuites><testsuite><testcase name="demo-spec/AC-01"/><testcase name="demo-spec/AC-01"><Failure/></testcase></testsuite></testsuites>`, true)
	})
	const pass = `<TestCase name="demo-spec/AC-01"/>`
	const fail = `<TestCase name="demo-spec/AC-01"><Failure/></TestCase>`
	for _, tc := range []struct {
		name, cases string
		failed      bool
	}{{"first", fail + pass, true}, {"last", pass + fail, true}, {"control", pass + pass, false}} {
		t.Run("spec-ingest/AC-56/"+tc.name, func(t *testing.T) {
			checkJUnitGates(t, "<TestSuites><TestSuite>"+tc.cases+"</TestSuite></TestSuites>", tc.failed)
		})
	}
}

func checkJUnitGates(t *testing.T, doc string, failed bool) {
	t.Helper()
	dir := t.TempDir()
	spec := strings.Replace(minimalValidSpec("demo-spec", 1), "status: draft", "status: approved", 1)
	writeSpec(t, dir, "demo.spec.yaml", spec)
	for path, content := range map[string]string{"cases.xml": doc, "demo.test.ts": "// @spec demo-spec\n// @ac AC-01\nit('demo-spec/AC-01', () => {});\n"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, code := runCLI(t, dir, "ingest", "--junit", "cases.xml")
	if code != 0 || !strings.Contains(out, "Scanned 2 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 0") {
		t.Fatalf("ingest %d: %s", code, out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".specter-results.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Results []struct {
			Spec   string `json:"spec_id"`
			AC     string `json:"ac_id"`
			Status string
			Passed *bool
		}
	}
	if err := json.Unmarshal(raw, &report); err != nil || len(report.Results) != 1 {
		t.Fatalf("%v %s", err, raw)
	}
	r := report.Results[0]
	want, exit := "passed", 0
	if failed {
		want, exit = "failed", 1
	}
	if r.Spec != "demo-spec" || r.AC != "AC-01" || r.Status != want || r.Passed == nil || *r.Passed == failed {
		t.Fatalf("unexpected result %s", raw)
	}
	for _, cmd := range []string{"coverage", "sync"} {
		if failed && cmd == "sync" {
			exit = 2 // sync --strict selects zero tolerance.
		}
		for _, args := range [][]string{{cmd, "--strict"}, {cmd, "--strict", "--json"}} {
			if out, code := runCLI(t, dir, args...); code != exit {
				t.Errorf("%v exit=%d want %d: %.400s", args, code, exit, out)
			}
		}
	}
}

// @ac AC-57
func TestJUnitNestedGates(t *testing.T) {
	const pass = `<testcase name="demo-spec/AC-01/pass"/>`
	const fail = `<testcase name="demo-spec/AC-01/fail"><failure/></testcase>`
	const third = "<testsuite><testsuite>" + fail + "</testsuite></testsuite>"
	const fourth = "<TestSuite>" + third + "</TestSuite>"
	for _, tc := range []struct{ name, doc string }{
		{"bare", "<testsuite>" + fail + "<testsuite>" + pass + "</testsuite></testsuite>"},
		{"three levels", "<testsuites><testsuite>" + pass + third + "</testsuite></testsuites>"},
		{"four levels", "<testsuites><testsuite>" + fourth + pass + "</testsuite></testsuites>"},
		{"passing sibling first", "<testsuites><testsuite>" + pass + "</testsuite>" + fourth + "</testsuites>"},
		{"passing sibling last", "<testsuites>" + fourth + "<testsuite>" + pass + "</testsuite></testsuites>"},
	} {
		t.Run("spec-ingest/AC-57/"+tc.name, func(t *testing.T) { checkJUnitGates(t, tc.doc, true) })
	}
}
