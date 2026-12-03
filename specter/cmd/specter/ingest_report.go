// @spec spec-ingest
package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/Hanalyx/specter/internal/ingest"
)

type ingestTotals struct {
	Scanned   int `json:"scanned"`
	Extracted int `json:"extracted"`
	Dropped   int `json:"dropped"`
}

type runnerContribution struct {
	ingestTotals
	ExtractedTests        []string `json:"extracted_tests"`
	DroppedTests          []string `json:"dropped_tests"`
	ZeroTestEventPackages int      `json:"zero_test_event_packages"`
}

type runnerStream struct {
	Name string `json:"name"`
	runnerContribution
}

func runnerStreams(name string, totals ingestTotals, inputs []runnerInputSummary) []runnerStream {
	if name == "" {
		return []runnerStream{}
	}
	row := runnerStream{Name: name, runnerContribution: runnerContribution{
		ingestTotals: totals, ExtractedTests: []string{}, DroppedTests: []string{},
	}}
	for _, input := range inputs {
		row.ExtractedTests = append(row.ExtractedTests, input.ExtractedTests...)
		row.DroppedTests = append(row.DroppedTests, input.DroppedTests...)
		row.ZeroTestEventPackages += input.ZeroTestEventPackages
	}
	return []runnerStream{row}
}

type mergeSource struct {
	File           string `json:"file"`
	CountsRecorded bool   `json:"counts_recorded"`
}

type recordedCounts struct {
	Scanned               int `json:"scanned"`
	Extracted             int `json:"extracted"`
	ZeroTestEventPackages int `json:"zero_test_event_packages"`
}

type mergedStream struct {
	Name           string          `json:"name"`
	EntriesWritten int             `json:"entries_written"`
	Sources        []mergeSource   `json:"sources"`
	RecordedCounts *recordedCounts `json:"recorded_counts"`
	// Results files carry neither dropped counts nor original runner names.
	Dropped        *int     `json:"dropped"`
	ExtractedTests []string `json:"extracted_tests"`
	DroppedTests   []string `json:"dropped_tests"`
}

type streamSources map[string][]mergeSource

// A file can supply entries and declare counts for the same stream. Append
// once for this occurrence, even when the same path appears again later.
func (sources streamSources) addFile(path string, results []ingest.TestResult, block ingest.StreamBlock) {
	declared := make(map[string]bool)
	for _, result := range results {
		declared[result.StreamOf()] = false
	}
	for row := range block.Rows() {
		declared[row.Name] = true
	}
	for name, recorded := range declared {
		sources[name] = append(sources[name], mergeSource{File: path, CountsRecorded: recorded})
	}
}

func (sources streamSources) rows(survivors []ingest.TestResult, block ingest.StreamBlock) []mergedStream {
	written := make(map[string]int)
	for _, result := range survivors {
		written[result.StreamOf()]++
	}
	counts := make(map[string]*recordedCounts)
	// Read the very block passed to the writer. It already counts repeated files.
	for row := range block.Rows() {
		counts[row.Name] = &recordedCounts{Scanned: row.Scanned, Extracted: row.Extracted, ZeroTestEventPackages: row.ZeroTestEventPackages}
	}
	rows := make([]mergedStream, 0, len(sources))
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		rows = append(rows, mergedStream{Name: name, EntriesWritten: written[name], Sources: sources[name], RecordedCounts: counts[name]})
	}
	return rows
}

// The two producer modes share the success header and text renderer. Totals
// and streams describe runner observations or the metadata a merge received.
type ingestReport struct {
	OK             bool                 `json:"ok"`
	Mode           string               `json:"mode"`
	OutputFile     string               `json:"output_file"`
	EntriesWritten int                  `json:"entries_written"`
	Totals         any                  `json:"totals"`
	Inputs         []runnerInputSummary `json:"inputs,omitempty"`
	InputFiles     []string             `json:"input_files,omitempty"`
	Streams        any                  `json:"streams"`
}

func (report ingestReport) render(jsonOutput bool) error {
	if !jsonOutput {
		_, err := fmt.Printf("Wrote %d result entries to %s\n", report.EntriesWritten, report.OutputFile)
		return err
	}
	report.OK = true
	return json.NewEncoder(os.Stdout).Encode(report)
}
