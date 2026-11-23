package releasegate

import (
	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/ingest"
)

// Report kinds for FailureRecorded.
const (
	ReportGoTest = "go-test"
	ReportJUnit  = "junit"
)

// FailureRecorded reports whether a results file records a failure that came
// from a runner's report: some (spec, AC) pair is failed or errored in the
// report, parsed with the product's ingest parser, and failed or errored in
// the results file, read with the product's results reader. It is the data
// half of the `runner failure recorded:` condition; whether the runner failed
// and ingest succeeded is the caller's to know.
func FailureRecorded(kind string, report, results []byte) bool {
	var parsed []ingest.TestResult
	var err error
	switch kind {
	case ReportGoTest:
		parsed, _, _, _, err = ingest.ParseGoTestStreamStats(report)
	case ReportJUnit:
		parsed, _, _, err = ingest.ParseJUnitStats(report)
	default:
		return false
	}
	if err != nil {
		return false
	}
	failed := map[string]bool{}
	for _, t := range parsed {
		if t.Status == ingest.StatusFailed || t.Status == ingest.StatusErrored {
			failed[t.SpecID+"/"+t.ACID] = true
		}
	}
	if len(failed) == 0 {
		return false
	}
	rf, err := coverage.ParseResultsFile(results)
	if err != nil {
		return false
	}
	for _, e := range rf.Results {
		if entryFailed(e) && failed[e.SpecID+"/"+e.ACID] {
			return true
		}
	}
	return false
}

func entryFailed(e coverage.ResultEntry) bool {
	switch e.Status {
	case "failed", "errored":
		return true
	case "":
		return !e.Passed
	}
	return false
}
