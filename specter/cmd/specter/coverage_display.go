package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Hanalyx/specter/internal/coverage"
	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/Hanalyx/specter/internal/schema"
)

func readCoverageResults() (*coverage.ResultsFile, error) {
	data, err := os.ReadFile(".specter-results.json")
	if err != nil {
		return nil, nil
	}
	return coverage.ParseResultsFile(data)
}

func loadCoverageResults() *coverage.ResultsFile {
	results, err := readCoverageResults()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: could not parse .specter-results.json: %v\n", err)
	}
	return results
}

func resolveDisplayCoverage(m *manifest.Manifest, specs []schema.SpecAST, annotations []coverage.AnnotationMatch) coverage.Resolution {
	return coverage.Resolve(m, "", nil, specs, annotations, m.CoverageThresholds(), loadCoverageResults())
}

func explainStatus(status string) string {
	return strings.ToUpper(strings.ReplaceAll(status, "_", " "))
}

func coverageCounts(report *coverage.CoverageReport) (covered, total int) {
	for _, entry := range report.Entries {
		covered += len(entry.CoveredACs)
		total += entry.TotalACs
	}
	return covered, total
}
