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
	PassedSuites  *int        `json:"numPassedTestSuites"`
	PendingSuites *int        `json:"numPendingTestSuites"`
	Passed        *int        `json:"numPassedTests"`
	Pending       *int        `json:"numPendingTests"`
	Todo          *int        `json:"numTodoTests"`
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
	failedSuites, pendingSuites := 0, 0
	var counts jestCounts
	for i, suite := range report.Tests {
		err := suite.record(&file, &counts)
		if err != nil {
			return RunnerFile{}, fmt.Errorf("suite %d: %w", i+1, err)
		}
		switch suite.Status {
		case "failed":
			failedSuites++
		case "pending", "skipped":
			pendingSuites++
		}
	}
	passedSuites := len(report.Tests) - failedSuites - pendingSuites
	if len(report.Tests) != *report.Suites || file.Scanned() != *report.Total ||
		failedSuites != *report.FailedSuites || counts.failed != *report.Failures ||
		*report.Success != (counts.failed == 0) ||
		mismatched(report.PassedSuites, passedSuites) || mismatched(report.PendingSuites, pendingSuites) ||
		mismatched(report.Passed, counts.passed) || mismatched(report.Pending, counts.pending) || mismatched(report.Todo, counts.todo) {
		return RunnerFile{}, errors.New("Jest totals or run outcome disagree with assertions")
	}
	return file, nil
}

func mismatched(reported *int, observed int) bool {
	return reported != nil && *reported != observed
}

type jestCounts struct{ passed, failed, pending, todo int }

func (s jestSuite) record(file *RunnerFile, counts *jestCounts) error {
	if s.Assertions == nil {
		return errors.New("missing assertionResults")
	}
	before := *counts
	for i, a := range s.Assertions {
		if a.Title == "" || a.FullName == "" || a.Ancestors == nil {
			return fmt.Errorf("incomplete assertion %d", i+1)
		}
		var outcome Status
		switch a.Status {
		case "passed":
			counts.passed++
			outcome = StatusPassed
		case "failed":
			outcome = StatusFailed
			counts.failed++
		case "todo":
			counts.todo++
			outcome = StatusSkipped
		case "pending", "skipped", "disabled":
			counts.pending++
			outcome = StatusSkipped
		default:
			return fmt.Errorf("unknown assertion status %q", a.Status)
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
		if counts.failed == before.failed {
			return errors.New("failed suite without a failed assertion")
		}
	case "pending", "skipped":
		if counts.passed != before.passed || counts.failed != before.failed {
			return errors.New("executed assertion in a skipped suite")
		}
	case "passed", "focused":
		if counts.failed != before.failed {
			return errors.New("failed assertion in a non-failing suite")
		}
	default:
		return fmt.Errorf("unknown suite status %q", s.Status)
	}
	return nil
}
