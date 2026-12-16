// junit.go — JUnit XML parser (Surefire schema), supports vitest, jest,
// pytest, playwright outputs.
//
// @spec spec-ingest
package ingest

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/Hanalyx/specter/internal/annotation"
)

type junitCases struct {
	TestCase   []junitTC
	Properties []junitProperty
}

type junitProperty struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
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

// junitTokens folds element names after the XML decoder has validated the
// original start/end pair. Attributes and annotation text keep their case.
type junitTokens struct{ source *xml.Decoder }

func (j junitTokens) Token() (xml.Token, error) {
	token, err := j.source.Token()
	switch el := token.(type) {
	case xml.StartElement:
		el.Name.Local = strings.ToLower(el.Name.Local)
		return el, nil
	case xml.EndElement:
		el.Name.Local = strings.ToLower(el.Name.Local)
		return el, nil
	}
	return token, err
}

// ReadJUnitCases records the accepted and dropped names while selecting each case's pairs.
func ReadJUnitCases(data []byte) (RunnerFile, error) {
	decoder := xml.NewTokenDecoder(junitTokens{xml.NewDecoder(bytes.NewReader(data))})
	suites, err := readJUnitSuites(decoder)
	if err != nil {
		return RunnerFile{}, fmt.Errorf("parse junit: %w", err)
	}
	var file RunnerFile
	for _, suite := range suites {
		suite.record(&file)
	}
	return file, nil
}

// Store suites in opening order for parent-first reporting. Only the active
// suite receives a case or property, even when a parent continues after a
// child closes. Walk the XML iteratively so depth never consumes call frames.
func readJUnitSuites(decoder *xml.Decoder) ([]*junitCases, error) {
	var suites, active []*junitCases
	for {
		token, err := decoder.Token()
		if err == io.EOF && len(suites) > 0 && len(active) == 0 {
			return suites, nil
		}
		if err != nil {
			return nil, err
		}
		switch el := token.(type) {
		case xml.StartElement:
			if el.Name.Local == "testsuite" || el.Name.Local == "testsuites" {
				suite := new(junitCases)
				suites = append(suites, suite)
				active = append(active, suite)
				continue
			}
			if len(active) == 0 {
				return nil, fmt.Errorf("unexpected root element %q", el.Name.Local)
			}
			if err := active[len(active)-1].readChild(decoder, el); err != nil {
				return nil, err
			}
		case xml.EndElement:
			active = active[:len(active)-1]
		}
	}
}

func (s *junitCases) readChild(decoder *xml.Decoder, start xml.StartElement) error {
	switch start.Name.Local {
	case "testcase":
		var tc junitTC
		if err := decoder.DecodeElement(&tc, &start); err != nil {
			return err
		}
		s.TestCase = append(s.TestCase, tc)
	case "properties":
		var props struct {
			Items []junitProperty `xml:"property"`
		}
		if err := decoder.DecodeElement(&props, &start); err != nil {
			return err
		}
		s.Properties = append(s.Properties, props.Items...)
	default:
		// Ignore suite-level output and other metadata, including embedded tags.
		return decoder.Skip()
	}
	return nil
}

type junitIdentity struct {
	class, name string
}

func (s *junitCases) linkedSiblings() map[junitIdentity]annotation.Pair {
	for _, property := range s.Properties {
		if property.Name != "go.version" || strings.TrimSpace(property.Value) == "" {
			continue
		}
		linked := make(map[junitIdentity]annotation.Pair)
		for _, tc := range s.TestCase {
			if tc.Classname == "" {
				continue
			}
			if pairs := annotation.Name(tc.Name).Pairs; len(pairs) > 0 {
				linked[junitIdentity{tc.Classname, tc.Name}] = pairs[0]
			}
		}
		return linked
	}
	return nil
}

func (s *junitCases) record(file *RunnerFile) {
	// The original sibling may follow a failed duplicate in gotestsum output.
	linked := s.linkedSiblings()
	for _, tc := range s.TestCase {
		status := tc.status()
		rows := resultsFromAnnotations(tc.Name, tc.Classname, tc.SystemOut, status)
		if len(rows) == 0 && len(linked) > 0 && (status == StatusFailed || status == StatusErrored) {
			key := junitIdentity{tc.Classname, annotation.GoBaseName(tc.Name)}
			if pair, ok := linked[key]; ok {
				rows = []TestResult{{SpecID: pair[0], ACID: pair[1], Status: status, Name: tc.Name}}
			}
		}
		file.record(tc.Name, rows)
	}
}

func (tc *junitTC) status() Status {
	switch {
	case tc.Errored != nil:
		return StatusErrored
	case tc.Failure != nil:
		return StatusFailed
	case tc.Skipped != nil:
		return StatusSkipped
	default:
		return StatusPassed
	}
}
