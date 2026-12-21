// @spec spec-ingest
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const jestFixture = `{"success":false,"wasInterrupted":false,"numRuntimeErrorTestSuites":0,
"numFailedTestSuites":1,"numTotalTestSuites":1,"numTotalTests":5,"numFailedTests":1,
"testResults":[{"status":"failed","assertionResults":[
 {"ancestorTitles":["group","parcel/AC-01"],"title":"first","fullName":"group parcel/AC-01 first","status":"passed"},
 {"ancestorTitles":["group","parcel/AC-01"],"title":"second","fullName":"group parcel/AC-01 second","status":"failed"},
 {"ancestorTitles":["parcel/AC-01"],"title":"parcel/AC-02","fullName":"parcel/AC-01 parcel/AC-02","status":"pending"},
 {"ancestorTitles":[],"title":"parcel/AC-03","fullName":"parcel/AC-03","status":"todo"},
 {"ancestorTitles":[],"title":"plain","fullName":"plain","status":"passed"}
]}]}`

// @ac AC-59
func TestNativeJest(t *testing.T) {
	t.Run("spec-ingest/AC-59/mixed evidence", func(t *testing.T) {
		dir := contributionWorkspace(t)
		suffixWrite(t, dir, "run.json", jestFixture)
		for _, pattern := range []string{"run.json", "ru*.json"} {
			out, stderr, code := runCLISplit(t, dir, "ingest", "--jest-json", pattern, "--go-test", "one.jsonl", "--stream", "ci", "--output", "out.json", "--json")
			var report struct{ Inputs []runnerInputSummary }
			if code != 0 || json.Unmarshal([]byte(out), &report) != nil || len(report.Inputs) != 2 {
				t.Fatalf("exit %d: %s %s", code, out, stderr)
			}
			row := report.Inputs[0]
			if row.Kind != "jest-json" || row.Scanned != 5 || row.Extracted != 3 || row.Dropped != 1 || strings.Join(row.DroppedTests, ",") != "plain" || report.Inputs[1].Kind != "go-test" {
				t.Fatalf("inputs: %+v", report.Inputs)
			}
			var result struct {
				Results []struct {
					ID             string `json:"ac_id"`
					Spec           string `json:"spec_id"`
					Status, Stream string
				}
			}
			data, err := os.ReadFile(filepath.Join(dir, "out.json"))
			if err != nil || json.Unmarshal(data, &result) != nil || len(result.Results) != 3 {
				t.Fatalf("%v %s", err, data)
			}
			want := map[string]string{"AC-01": "failed", "AC-02": "skipped", "AC-03": "skipped"}
			for _, entry := range result.Results {
				if entry.Spec != "parcel" || entry.Stream != "ci" || entry.Status != want[entry.ID] {
					t.Fatalf("%+v", entry)
				}
				delete(want, entry.ID)
			}
			if len(want) != 0 {
				t.Fatal(want)
			}
		}
	})
}

// @ac AC-60
func TestRejectNativeJest(t *testing.T) {
	t.Run("spec-ingest/AC-60/invalid evidence", func(t *testing.T) {
		skippedPass := `{"success":true,"wasInterrupted":false,"numRuntimeErrorTestSuites":0,
"numFailedTestSuites":0,"numTotalTestSuites":1,"numTotalTests":1,"numFailedTests":0,
"testResults":[{"status":"pending","assertionResults":[
 {"ancestorTitles":[],"title":"parcel/AC-01","fullName":"parcel/AC-01","status":"passed"}
]}]}`
		for name, body := range map[string]string{
			"pending passing": skippedPass,
			"passed count":    strings.Replace(jestFixture, `"numTotalTests":5`, `"numTotalTests":5,"numPassedTests":4`, 1),
			"pending count":   strings.Replace(jestFixture, `"numTotalTests":5`, `"numTotalTests":5,"numPendingTests":0`, 1),
			"todo count":      strings.Replace(jestFixture, `"numTotalTests":5`, `"numTotalTests":5,"numTodoTests":3`, 1),
			"suite count":     strings.Replace(jestFixture, `"numTotalTests":5`, `"numTotalTests":5,"numPassedTestSuites":1`, 1),
			"truncated":       jestFixture[:len(jestFixture)-1], "empty": "{}",
			"runtime":     strings.Replace(jestFixture, "TestSuites\":0", "TestSuites\":1", 1),
			"interrupted": strings.Replace(jestFixture, "Interrupted\":false", "Interrupted\":true", 1),
			"count":       strings.Replace(jestFixture, "TotalTests\":5", "TotalTests\":4", 1),
			"status":      strings.Replace(jestFixture, "pending", "invented", 1),
			"suite":       strings.ReplaceAll(strings.Replace(jestFixture, "FailedTests\":1", "FailedTests\":0", 1), "second\",\"status\":\"failed", "second\",\"status\":\"passed"),
			"oversize":    "", "merge": jestFixture,
		} {
			t.Run(name, func(t *testing.T) {
				dir := contributionWorkspace(t)
				suffixWrite(t, dir, "broken.json", body)
				if name == "oversize" {
					if err := os.Truncate(filepath.Join(dir, "broken.json"), (16<<20)+1); err != nil {
						t.Fatal(err)
					}
				}
				args := []string{"ingest", "--jest-json", "broken.json", "--output", "old.json", "--json"}
				if name == "merge" {
					args = append(args, "--merge", "empty.json")
				}
				out, _, code := runCLISplit(t, dir, args...)
				if code != 1 || !json.Valid([]byte(out)) || !strings.Contains(out, "jest-json") {
					t.Errorf("exit %d: %s", code, out)
				}
				data, err := os.ReadFile(filepath.Join(dir, "old.json"))
				if err != nil || string(data) != `{"results":[{"spec_id":"parcel","ac_id":"AC-01","status":"passed"}]}` {
					t.Fatalf("previous results changed: %v %s", err, data)
				}
			})
		}
	})
}
