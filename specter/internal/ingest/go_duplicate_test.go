// @spec spec-ingest
package ingest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func duplicateRunner(t *testing.T, body string) []byte {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string]string{"go.mod": "module fixture\n\ngo 1.23\n", "duplicate_test.go": "package fixture\nimport \"testing\"\nfunc TestX(t *testing.T) {\n" + body + "\n}"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "-json", "-count=1", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTMPDIR="+t.TempDir(), "GOWORK=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	if code != 1 {
		t.Fatalf("go exit=%d want 1; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	return stdout.Bytes()
}

// @ac AC-27
func TestGoDuplicateNestedRunner(t *testing.T) {
	cli := filepath.Join(t.TempDir(), "specter")
	build := exec.Command("go", "build", "-o", cli, "../../cmd/specter")
	build.Env = os.Environ()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v: %s", err, out)
	}

	cases := []struct {
		body    string
		names   []string
		scanned int
	}{
		{`for i:=0;i<2;i++ { t.Run("user-create",func(t *testing.T){ t.Run("AC-03",func(t *testing.T){if i==1 {t.Fail()}}) }) }`, []string{"TestX/user-create/AC-03", "TestX/user-create#01/AC-03"}, 5},
		{`for i:=0;i<2;i++ { t.Run("group",func(t *testing.T){ t.Run("user-create/AC-03",func(t *testing.T){if i==1 {t.Fail()}}) }) }`, []string{"TestX/group/user-create/AC-03", "TestX/group#01/user-create/AC-03"}, 5},
		{`for i:=0;i<2;i++ {t.Run("user-create/AC-03/row",func(t *testing.T){if i==1 {t.Fail()}})}`, []string{"TestX/user-create/AC-03/row", "TestX/user-create/AC-03/row#01"}, 3},
		{`for i,n:=range []string{"user-create/AC-03#01","user-create/AC-03","user-create/AC-03"} {t.Run(n,func(t *testing.T){if i==2 {t.Fail()}})}`, []string{"TestX/user-create/AC-03#01", "TestX/user-create/AC-03", "TestX/user-create/AC-03#02"}, 4},
		{`for i,n:=range []string{"user-create/AC-03","user-create/AC-03","user-create/AC-03#01"} {t.Run(n,func(t *testing.T){if i==2 {t.Fail()}})}`, []string{"TestX/user-create/AC-03", "TestX/user-create/AC-03#01", "TestX/user-create/AC-03#01#01"}, 4},
	}
	names := []string{"TestX/user-create/AC-03"}
	for i := 1; i < 102; i++ {
		names = append(names, fmt.Sprintf("TestX/user-create/AC-03#%02d", i))
	}
	cases = append(cases, struct {
		body    string
		names   []string
		scanned int
	}{`for i:=0;i<102;i++ {t.Run("user-create/AC-03",func(t *testing.T){if i==101 {t.Fail()}})}`, names, 103})
	for i, tc := range cases {
		t.Run(fmt.Sprintf("spec-ingest/AC-27/real runner %d", i), func(t *testing.T) {
			raw := duplicateRunner(t, tc.body)
			workspace := t.TempDir()
			input := filepath.Join(workspace, "raw.json")
			artifact := filepath.Join(workspace, "results.json")
			if err := os.WriteFile(input, raw, 0600); err != nil {
				t.Fatal(err)
			}
			command := exec.Command(cli, "ingest", "--go-test", input, "--output", artifact)
			command.Dir = workspace
			if out, err := command.CombinedOutput(); err != nil {
				t.Errorf("ingest expected exit 0: %v: %s", err, out)
			}
			data, err := os.ReadFile(artifact)
			if err != nil {
				t.Fatal(err)
			}
			var written struct {
				Results []struct {
					SpecID string `json:"spec_id"`
					ACID   string `json:"ac_id"`
					Status string `json:"status"`
					Passed bool   `json:"passed"`
				}
			}
			if err := json.Unmarshal(data, &written); err != nil {
				t.Fatal(err)
			}
			if len(written.Results) != 1 {
				t.Errorf("artifact: %s", data)
			} else {
				r := written.Results[0]
				if r.SpecID != "user-create" || r.ACID != "AC-03" || r.Status != "failed" || r.Passed {
					t.Errorf("artifact want user-create AC-03 failed passed false: %s", data)
				}
			}

			terminal := map[string]string{}
			dec := json.NewDecoder(bytes.NewReader(raw))
			for dec.More() {
				var e map[string]any
				if err := dec.Decode(&e); err != nil {
					t.Fatal(err)
				}
				a, _ := e["Action"].(string)
				n, _ := e["Test"].(string)
				if n != "" && (a == "pass" || a == "fail" || a == "skip") {
					terminal[n] = a
				}
			}
			want := []TestResult{}
			for j, n := range tc.names {
				status := StatusPassed
				action := "pass"
				if j == len(tc.names)-1 {
					status = StatusFailed
					action = "fail"
				}
				if terminal[n] != action {
					t.Errorf("raw %s=%s want %s", n, terminal[n], action)
				}
				want = append(want, TestResult{SpecID: "user-create", ACID: "AC-03", Name: n, Status: status})
			}
			got, scanned, drops, err := ParseGoTestStats(raw)
			if err != nil {
				t.Fatal(err)
			}
			if len(terminal) != tc.scanned || scanned != tc.scanned || len(drops) != tc.scanned-len(want) {
				t.Errorf("terminal/scanned/dropped=%d/%d/%d want %d/%d/%d", len(terminal), scanned, len(drops), tc.scanned, tc.scanned, tc.scanned-len(want))
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("results=%#v want %#v", got, want)
			}
			merged := MergeResults(got)
			if len(merged) != 1 || merged[0].Status != StatusFailed || merged[0].SpecID != "user-create" || merged[0].ACID != "AC-03" {
				t.Errorf("merged=%#v want user-create AC-03 failed", merged)
			}
		})
	}
}

// @ac AC-28
func TestGoDuplicateContextPrecedence(t *testing.T) {
	body := "// @spec fallback\n// @ac AC-09"
	cases := []struct {
		format, name, class, body string
		pair                      [2]string
	}{
		{"go", "a/AC-01#01/b/AC-02#02", "", body, [2]string{"a", "AC-01"}},
		{"go", "a/AC-01#001/b/AC-02#02", "", body, [2]string{"b", "AC-02"}},
		{"go", "a/AC-01#001", "", body, [2]string{"fallback", "AC-09"}},
		{"junit", "a/AC-01#01", "", body, [2]string{"fallback", "AC-09"}},
		{"junit", "Plain", "a/AC-01#01", body, [2]string{"fallback", "AC-09"}},
		{"go", "Plain", "", "// @spec a\n// @ac AC-01#01", [2]string{}},
		{"go", "Plain", "", "// @spec a#01\n// @ac AC-01", [2]string{}},
	}
	for i, tc := range cases {
		t.Run(fmt.Sprintf("spec-ingest/AC-28/context %d", i), func(t *testing.T) {
			data := grammarGo(tc.name, tc.body, "fail")
			if tc.format == "junit" {
				data = grammarJUnit(tc.name, tc.class, tc.body, "<failure/>")
			}
			var want []TestResult
			var drops []string
			if tc.pair[0] != "" {
				want = []TestResult{{SpecID: tc.pair[0], ACID: tc.pair[1], Name: tc.name, Status: StatusFailed}}
			} else {
				drops = []string{tc.name}
			}
			grammarCheck(t, tc.format, data, want, 1, drops)
		})
	}
}

type goTransportCase struct {
	ID, Context, Text string
	Expected          struct{ Pairs [][2]string }
}

// Keep repeated pass events and reverse traversal at the consumer boundary.
// The pure grammar suite compares all pairs in both orders independently.
func goNameConsumer(t *testing.T, c goTransportCase) {
	t.Helper()
	var previous []byte
	for invocation := 0; invocation < 2; invocation++ {
		data, err := json.Marshal(map[string]string{"Action": "pass", "Package": "contract", "Test": c.Text})
		if err != nil {
			t.Fatal(err)
		}
		results, scanned, dropped, err := ParseGoTestStats(data)
		if err != nil {
			t.Fatal(err)
		}
		if scanned != 1 {
			t.Fatalf("scanned = %d; want 1", scanned)
		}
		wantCount := 0
		if len(c.Expected.Pairs) > 0 {
			wantCount = 1
		}
		if len(results) != wantCount {
			t.Errorf("invocation %d, name %q: results = %+v; want %d selected pair(s) from %v", invocation+1, c.Text, results, wantCount, c.Expected.Pairs)
		}
		if len(results) > 0 && wantCount > 0 {
			want := c.Expected.Pairs[0]
			got := results[0]
			if got.SpecID != want[0] || got.ACID != want[1] || got.Name != c.Text || got.Status != StatusPassed {
				t.Errorf("invocation %d: got %+v; want pair %v, raw name %q and passed status", invocation+1, got, want, c.Text)
			}
		}
		if wantCount == 0 && (len(dropped) != 1 || dropped[0] != c.Text) {
			t.Errorf("dropped = %q; want raw name %q", dropped, c.Text)
		}
		actual, err := json.Marshal(struct {
			Results []TestResult
			Scanned int
			Dropped []string
		}{results, scanned, dropped})
		if err != nil {
			t.Fatal(err)
		}
		if invocation > 0 && !bytes.Equal(previous, actual) {
			t.Errorf("repeated invocation changed output: %s then %s", previous, actual)
		}
		previous = actual
	}
}

// @ac AC-28
func TestGoDuplicateCorpus(t *testing.T) {
	var corpus struct{ Cases []goTransportCase }
	data, err := os.ReadFile("../../testdata/annotation/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, tc := range corpus.Cases {
		if tc.Context != "go-name" {
			continue
		}
		count++
		t.Run("spec-ingest/AC-28/"+tc.ID, func(t *testing.T) {
			goNameConsumer(t, tc)
			var want []TestResult
			var drops []string
			if len(tc.Expected.Pairs) > 0 {
				p := tc.Expected.Pairs[0]
				want = []TestResult{{SpecID: p[0], ACID: p[1], Name: tc.Text, Status: StatusFailed}}
			} else {
				drops = []string{tc.Text}
			}
			grammarCheck(t, "go", grammarGo(tc.Text, "", "fail"), want, 1, drops)
		})
	}
	if count == 0 {
		t.Error("no go-name corpus cases")
	}
	t.Run("spec-ingest/AC-28/reverse order", func(t *testing.T) {
		for i := len(corpus.Cases) - 1; i >= 0; i-- {
			tc := corpus.Cases[i]
			if tc.Context == "go-name" {
				t.Run(tc.ID, func(t *testing.T) { goNameConsumer(t, tc) })
			}
		}
	})
}

// @ac AC-29
func TestGoDuplicateRawIdentityIsolation(t *testing.T) {
	t.Run("spec-ingest/AC-29/raw names packages and clearing", func(t *testing.T) {
		var events []map[string]string
		add := func(action, pkg, name, out string) {
			events = append(events, map[string]string{"Action": action, "Package": pkg, "Test": name, "Output": out})
		}
		add("output", "p", "TestX/plain", "// @spec a\n")
		add("output", "p", "TestX/plain#01", "// @ac AC-01\n")
		add("output", "q", "TestX/plain", "// @ac AC-01\n")
		add("pass", "p", "TestX/plain", "")
		add("fail", "p", "TestX/plain#01", "")
		add("fail", "q", "TestX/plain", "")
		add("output", "p", "TestX/plain", "// @ac AC-01\n")
		add("fail", "p", "TestX/plain", "")
		add("output", "p", "TestX/control#01", "// @spec a\n// @ac AC-01\n")
		add("pass", "p", "TestX/control#01", "")
		grammarCheck(t, "go", grammarEvents(events...), []TestResult{{SpecID: "a", ACID: "AC-01", Name: "TestX/control#01", Status: StatusPassed}}, 5, strings.Fields("TestX/plain TestX/plain#01 TestX/plain TestX/plain"))
	})
}
