// gotest.go — parser for `go test -json` newline-delimited output.
// C-02, C-04.
//
// @spec spec-ingest
package ingest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"strings"

	"github.com/Hanalyx/specter/internal/runnerannotation"
)

// goTestEvent is the subset of `go test -json` event fields we care about.
// See https://pkg.go.dev/cmd/test2json for the full schema.
type goTestEvent struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
	Output  string `json:"Output"`
}

// ParseGoTest consumes newline-delimited go-test-json output and returns one
// TestResult per selected (spec, AC) candidate from each completed test.
// Multiple body ACs share the test's status, and duplicates are preserved.
//
// Annotations can come from (in order of preference):
//  1. The test name itself: `TestXyz/spec-id/AC-NN`.
//  2. Output lines carrying `// @spec <id>` and `// @ac <AC-NN>` — absorbed as
//     context for the current in-flight test.
//
// Tests without annotations are silently dropped (C-04).
func ParseGoTest(data []byte) ([]TestResult, error) {
	results, _, _, err := ParseGoTestStats(data)
	return results, err
}

// ParseGoTestStats is like ParseGoTest but also returns the total number of
// completed testcases (pass/fail/skip actions) and the names of testcases
// dropped for lacking a (spec_id, ac_id) annotation. Powers the CLI summary
// (C-09) and --verbose per-case output (C-10).
func ParseGoTestStats(data []byte) (results []TestResult, scanned int, dropped []string, err error) {
	results, scanned, dropped, _, err = ParseGoTestStreamStats(data)
	return
}

// ParseGoTestStreamStats is ParseGoTestStats plus the count of packages that
// produced zero test events, which C-16 records in the stream block.
func ParseGoTestStreamStats(data []byte) (results []TestResult, scanned int, dropped []string, silent int, err error) {
	file, err := ReadGoTestCases(data)
	return file.Results, file.Scanned(), file.DroppedTests, file.ZeroTestEventPackages, err
}

// ReadGoTestCases records runner names at terminal events, before merging evidence.
func ReadGoTestCases(data []byte) (RunnerFile, error) {
	var file RunnerFile
	// Concatenate output byte-for-byte until this exact test key terminates.
	type testKey struct{ packageName, testName string }
	state := make(map[testKey]*strings.Builder)
	// C-16: packages the runner reported on that produced no test event.
	// pkgHasTest guards against ordering: a terminal package event can arrive
	// before or after its tests depending on the runner's buffering.
	pkgHasTest := make(map[string]bool)
	silentPkgs := make(map[string]bool)

	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var ev goTestEvent
		if jErr := json.Unmarshal(line, &ev); jErr != nil {
			continue
		}
		if ev.Test == "" {
			// C-02: a package-level event is not malformed. It is the only
			// place a runner says anything about a package that emitted no
			// test, and discarding it is why that signal was unavailable.
			// A package is counted once, on its terminal event, and only if
			// no test event ever named it.
			switch ev.Action {
			case "pass", "fail", "skip":
				if !pkgHasTest[ev.Package] {
					silentPkgs[ev.Package] = true
				}
			}
			continue
		}
		pkgHasTest[ev.Package] = true
		delete(silentPkgs, ev.Package)
		key := testKey{ev.Package, ev.Test}
		switch ev.Action {
		case "output":
			if state[key] == nil {
				state[key] = &strings.Builder{}
			}
			state[key].WriteString(ev.Output)

		case "pass", "fail", "skip":
			body := ""
			if pending := state[key]; pending != nil {
				body = pending.String()
			}
			delete(state, key)
			selected := resultsFromPairs(ev.Test, actionToStatus(ev.Action), runnerannotation.SelectGo(ev.Test, body))
			file.record(ev.Test, selected)
		}
	}

	file.ZeroTestEventPackages = len(silentPkgs)
	return file, nil
}

func actionToStatus(action string) Status {
	switch action {
	case "pass":
		return StatusPassed
	case "fail":
		return StatusFailed
	case "skip":
		return StatusSkipped
	default:
		return StatusErrored
	}
}
