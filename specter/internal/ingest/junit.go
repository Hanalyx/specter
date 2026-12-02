// junit.go — JUnit XML parser (Surefire schema), supports vitest, jest,
// pytest, playwright outputs.
//
// @spec spec-ingest
package ingest

import (
	"encoding/xml"
	"fmt"
)

// junitRoot wraps the optional <testsuites> top-level and a possibly-bare
// <testsuite>. Surefire-style XMLs sometimes omit the <testsuites> envelope.
type junitRoot struct {
	XMLName    xml.Name
	Suites     []junitSuite `xml:"testsuite"`
	Nested     []junitRoot  `xml:"testsuites"` // rarely nested, but seen in the wild
	Standalone junitSuite   `xml:",chardata"`  // ignored; placeholder to silence decoder
}

type junitSuite struct {
	Name      string    `xml:"name,attr"`
	TestCase  []junitTC `xml:"testcase"`
	Nested    []junitTS `xml:"testsuite"` // nested suites are valid JUnit
	SystemOut string    `xml:"system-out"`
}

type junitTS struct {
	Name     string    `xml:"name,attr"`
	TestCase []junitTC `xml:"testcase"`
}

type junitTC struct {
	Name      string       `xml:"name,attr"`
	Classname string       `xml:"classname,attr"`
	Failure   *junitResult `xml:"failure"`
	Errored   *junitResult `xml:"error"`
	Skipped   *junitResult `xml:"skipped"`
	SystemOut string       `xml:"system-out"`
}

type junitResult struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

// ParseJUnit parses a JUnit XML document and returns TestResults for every
// testcase that carries a recognizable (spec, AC) annotation. C-01, C-03, C-04.
func ParseJUnit(data []byte) ([]TestResult, error) {
	results, _, _, err := ParseJUnitStats(data)
	return results, err
}

// ParseJUnitStats is like ParseJUnit but also returns the total number of
// testcases scanned and the names of testcases dropped for lacking a
// (spec_id, ac_id) annotation. Powers `Scanned N; extracted M; dropped K`
// summary (C-09) and --verbose per-case output (C-10).
func ParseJUnitStats(data []byte) (results []TestResult, scanned int, dropped []string, err error) {
	file, err := ReadJUnitCases(data)
	return file.Results, file.Scanned(), file.DroppedTests, err
}

// ReadJUnitCases records the accepted and dropped names while selecting each case's pairs.
func ReadJUnitCases(data []byte) (RunnerFile, error) {
	var root struct {
		XMLName xml.Name
		Suites  []junitSuite `xml:"testsuite"`
	}
	if err := xml.Unmarshal(data, &root); err == nil && len(root.Suites) > 0 {
		return collectJUnitCases(root.Suites), nil
	}
	var single junitSuite
	if err := xml.Unmarshal(data, &single); err != nil {
		return RunnerFile{}, fmt.Errorf("parse junit: %w", err)
	}
	if len(single.TestCase) == 0 {
		return RunnerFile{}, nil
	}
	return collectJUnitCases([]junitSuite{single}), nil
}

func collectJUnitCases(suites []junitSuite) RunnerFile {
	var file RunnerFile
	for _, suite := range suites {
		for _, tc := range suite.TestCase {
			file.record(tc.Name, testResultsFromCase(tc))
		}
		for _, nested := range suite.Nested {
			for _, tc := range nested.TestCase {
				file.record(tc.Name, testResultsFromCase(tc))
			}
		}
	}
	return file
}

func testResultsFromCase(tc junitTC) []TestResult {
	status := StatusPassed
	switch {
	case tc.Errored != nil:
		status = StatusErrored
	case tc.Failure != nil:
		status = StatusFailed
	case tc.Skipped != nil:
		status = StatusSkipped
	}

	return resultsFromAnnotations(tc.Name, tc.Classname, tc.SystemOut, status)
}
