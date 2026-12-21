// @spec spec-ingest
package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type jestReport struct {
	Success       *bool       `json:"success"`
	Interrupted   *bool       `json:"wasInterrupted"`
	RuntimeErrors *int        `json:"numRuntimeErrorTestSuites"`
	Suites        *int        `json:"numTotalTestSuites"`
	FailedSuites  *int        `json:"numFailedTestSuites"`
	Total         *int        `json:"numTotalTests"`
	Failures      *int        `json:"numFailedTests"`
	Tests         []jestSuite `json:"testResults"`
}
type jestSuite struct {
	Status     string `json:"status"`
	Assertions []struct {
		Title     string   `json:"title"`
		Ancestors []string `json:"ancestorTitles"`
		FullName  string   `json:"fullName"`
		Status    string   `json:"status"`
	} `json:"assertionResults"`
}

// ReadJestCases accepts complete Jest 30 JSON reports. Test failures are
// evidence. A suite that failed before running tests has no such evidence.
func ReadJestCases(data []byte) (RunnerFile, error) {
	var report jestReport
	if err := json.Unmarshal(data, &report); err != nil {
		return RunnerFile{}, err
	}
	if report.Success == nil || report.Interrupted == nil || report.RuntimeErrors == nil || report.Total == nil || report.Failures == nil || report.Suites == nil || report.FailedSuites == nil || report.Tests == nil {
		return RunnerFile{}, errors.New("incomplete Jest report")
	}
	if *report.Interrupted || *report.RuntimeErrors != 0 {
		return RunnerFile{}, errors.New("interrupted Jest run or suite runtime error")
	}
	var file RunnerFile
	failedSuites, failedTests := 0, 0
	for i, suite := range report.Tests {
		failures, err := suite.record(&file)
		if err != nil {
			return RunnerFile{}, fmt.Errorf("suite %d: %w", i+1, err)
		}
		if failures > 0 {
			failedSuites++
		}
		failedTests += failures
	}
	if len(report.Tests) != *report.Suites || file.Scanned() != *report.Total || failedSuites != *report.FailedSuites || failedTests != *report.Failures || *report.Success != (failedTests == 0) {
		return RunnerFile{}, errors.New("Jest totals or run outcome disagree with assertions")
	}
	return file, nil
}

func (s jestSuite) record(file *RunnerFile) (int, error) {
	if s.Assertions == nil {
		return 0, errors.New("missing assertionResults")
	}
	failures := 0
	for i, a := range s.Assertions {
		if a.Title == "" || a.FullName == "" || a.Ancestors == nil {
			return 0, fmt.Errorf("incomplete assertion %d", i+1)
		}
		var outcome Status
		switch a.Status {
		case "passed":
			outcome = StatusPassed
		case "failed":
			outcome = StatusFailed
			failures++
		case "pending", "skipped", "disabled", "todo":
			outcome = StatusSkipped
		default:
			return 0, fmt.Errorf("unknown assertion status %q", a.Status)
		}
		// Match the JUnit title first and then its classname. A parent
		// describe block must never override a more specific test title.
		rows := resultsFromAnnotations(a.Title, strings.Join(a.Ancestors, " > "), "", outcome)
		for j := range rows {
			rows[j].Name = a.FullName
		}
		file.record(a.FullName, rows)
	}
	switch s.Status {
	case "failed":
		if failures == 0 {
			return 0, errors.New("failed suite without a failed assertion")
		}
	case "passed", "pending", "skipped":
		if failures != 0 {
			return 0, errors.New("failed assertion in a non-failing suite")
		}
	default:
		return 0, fmt.Errorf("unknown suite status %q", s.Status)
	}
	return failures, nil
}
