// @spec spec-ingest
package main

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

	"github.com/Hanalyx/specter/internal/ingest"
)

// @ac AC-26
func TestIngestGoDuplicateStrictCoverage(t *testing.T) {
	sequences := [][]bool{{true, false}, {false, true}, {true, true}, {true, true, false}, {false, true, true}, {true, true, true}}
	for i, seq := range sequences {
		t.Run(fmt.Sprintf("spec-ingest/AC-26/sequence %d", i), func(t *testing.T) {
			dir := t.TempDir()
			writeSpec(t, dir, "user-create.spec.yaml", minimalValidSpec("user-create", 1, "AC-03"))
			source := "package fixture\nimport \"testing\"\n// @spec user-create\n// @ac AC-03\nfunc TestDuplicate(t *testing.T) {\n"
			failed := false
			want := []ingest.TestResult{}
			for j, pass := range seq {
				source += fmt.Sprintf("t.Run(\"user-create/AC-03\",func(t *testing.T){if %t {t.Fail()}})\n", !pass)
				suffix := ""
				if j > 0 {
					suffix = fmt.Sprintf("#%02d", j)
				}
				status := ingest.StatusPassed
				if !pass {
					failed = true
					status = ingest.StatusFailed
				}
				want = append(want, ingest.TestResult{SpecID: "user-create", ACID: "AC-03", Status: status, Name: "TestDuplicate/user-create/AC-03" + suffix})
			}
			source += "}\n"
			for name, data := range map[string]string{"go.mod": "module fixture\n\ngo 1.23\n", "duplicate_test.go": source} {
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
			goCode := 0
			if err != nil {
				if e, ok := err.(*exec.ExitError); ok {
					goCode = e.ExitCode()
				} else {
					t.Fatal(err)
				}
			}
			wantCode := 0
			if failed {
				wantCode = 1
			}
			if goCode != wantCode {
				t.Fatalf("go exit=%d want %d stderr=%s", goCode, wantCode, stderr.String())
			}
			raw := stdout.Bytes()
			input := filepath.Join(dir, "results.json")
			if err := os.WriteFile(input, raw, 0600); err != nil {
				t.Fatal(err)
			}
			terminal := map[string]string{}
			dec := json.NewDecoder(bytes.NewReader(raw))
			for dec.More() {
				var ev map[string]any
				if err := dec.Decode(&ev); err != nil {
					t.Fatal(err)
				}
				name, _ := ev["Test"].(string)
				action, _ := ev["Action"].(string)
				if name != "" && (action == "pass" || action == "fail" || action == "skip") {
					terminal[name] = action
				}
			}
			for _, r := range want {
				action := "pass"
				if r.Status == ingest.StatusFailed {
					action = "fail"
				}
				if terminal[r.Name] != action {
					t.Errorf("raw terminal %s=%q want %s", r.Name, terminal[r.Name], action)
				}
			}
			if len(terminal) != len(seq)+1 {
				t.Errorf("terminal count=%d want %d", len(terminal), len(seq)+1)
			}
			got, scanned, drops, err := ingest.ParseGoTestStats(raw)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("parser=%#v want %#v", got, want)
			}
			if scanned != len(seq)+1 || !reflect.DeepEqual(drops, []string{"TestDuplicate"}) {
				t.Errorf("scanned/drops=%d/%q", scanned, drops)
			}
			merged := ingest.MergeResults(got)
			status := "passed"
			if failed {
				status = "failed"
			}
			if len(merged) != 1 || string(merged[0].Status) != status {
				t.Errorf("merged=%#v want %s", merged, status)
			}
			out, code := runCLI(t, dir, "ingest", "--go-test", input)
			if code != 0 {
				t.Fatalf("ingest exit=%d: %s", code, out)
			}
			summary := fmt.Sprintf("Scanned %d test cases; extracted 1 (spec_id, ac_id) pairs; dropped 1", len(seq)+1)
			if !strings.Contains(out, summary) {
				t.Errorf("summary want %q got %s", summary, out)
			}
			data, err := os.ReadFile(filepath.Join(dir, ".specter-results.json"))
			if err != nil {
				t.Fatal(err)
			}
			var artifact struct {
				Results []struct {
					SpecID string `json:"spec_id"`
					ACID   string `json:"ac_id"`
					Status string `json:"status"`
					Passed bool   `json:"passed"`
				}
			}
			if err = json.Unmarshal(data, &artifact); err != nil {
				t.Fatal(err)
			}
			if len(artifact.Results) != 1 {
				t.Errorf("artifact=%s", data)
			} else {
				r := artifact.Results[0]
				if r.SpecID != "user-create" || r.ACID != "AC-03" || r.Status != status || r.Passed == failed {
					t.Errorf("artifact=%s want %s passed=%t", data, status, !failed)
				}
			}
			out, code = runCLI(t, dir, "coverage", "--strict", "--json")
			if code != wantCode {
				t.Errorf("coverage exit=%d want %d: %s", code, wantCode, out)
			}
			var coverage struct {
				Specs []struct {
					SpecID   string  `json:"spec_id"`
					Coverage float64 `json:"coverage_pct"`
				} `json:"entries"`
			}
			if err = json.NewDecoder(strings.NewReader(out)).Decode(&coverage); err != nil {
				t.Fatalf("coverage JSON: %v: %s", err, out)
			}
			pct := float64(100)
			if failed {
				pct = 0
			}
			if len(coverage.Specs) != 1 || coverage.Specs[0].Coverage != pct {
				t.Errorf("coverage want %g: %s", pct, out)
			}
		})
	}
}
