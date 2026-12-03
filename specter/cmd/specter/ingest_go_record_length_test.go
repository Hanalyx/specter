// @spec spec-ingest
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @ac AC-47
func TestIngestGoRecordLength(t *testing.T) {
	for _, size := range []int{180, 4194384} {
		for _, mode := range []string{"text", "json"} {
			t.Run(fmt.Sprintf("spec-ingest/AC-47/%d/%s", size, mode), func(t *testing.T) {
				dir := t.TempDir()
				const prefix = `{"Action":"output","Package":"b","Test":"TestSecond","Output":"`
				const suffix = `\n// @spec parcel\n// @ac AC-01\n"}`
				record := prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
				lines := []string{
					`{"Action":"pass","Package":"a","Test":"TestFirst/parcel/AC-01"}`,
					"malformed json",
					record,
					`{"Action":"fail","Package":"b","Test":"TestSecond"}`,
				}
				suffixWrite(t, dir, "events.jsonl", strings.Join(lines, "\n"))
				out, stderr := contributionRun(t, dir, "--go-test events.jsonl", mode == "json")
				suffixEqual(t, "stderr", stderr, "Scanned 2 test cases; extracted 1 (spec_id, ac_id) pairs; dropped 0 with no runner-visible annotation.\n")
				if mode == "json" {
					report := evidenceDoc(t, out)
					contributionFields(t, report, `{"ok":true,"entries_written":1}`)
					contributionFields(t, contributionObject(t, report, "totals"), `{"scanned":2,"extracted":1,"dropped":0}`)
				} else {
					suffixEqual(t, "stdout", out, "Wrote 1 result entries to .specter-results.json\n")
				}
				data, err := os.ReadFile(filepath.Join(dir, ".specter-results.json"))
				if err != nil {
					t.Fatal(err)
				}
				rows := jsonObjects(t, evidenceDoc(t, string(data)), "results", 1)
				contributionFields(t, rows[0], `{"spec_id":"parcel","ac_id":"AC-01","status":"failed","passed":false}`)
			})
		}
	}
}
