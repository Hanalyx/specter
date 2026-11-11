// annotations.go — runner annotation selection under C-03 and C-12.
//
// @spec spec-ingest
package ingest

import (
	"github.com/Hanalyx/specter/internal/annotation"
	"github.com/Hanalyx/specter/internal/runnerannotation"
)

// extractAnnotations selects the first name pair, then classname pair, then
// the first valid body spec and all valid candidates of the first qualifying
// AC record. Parser results preserve candidate order and duplicates.
func extractAnnotations(name, classname, body string) []annotation.Pair {
	return runnerannotation.Select(name, classname, body)
}

// resultsFromAnnotations attaches one test's name and status to every pair.
func resultsFromAnnotations(name, classname, body string, status Status) []TestResult {
	return resultsFromPairs(name, status, extractAnnotations(name, classname, body))
}

func resultsFromPairs(name string, status Status, pairs []annotation.Pair) []TestResult {
	var results []TestResult
	for _, pair := range pairs {
		results = append(results, TestResult{
			SpecID: pair[0],
			ACID:   pair[1],
			Status: status,
			Name:   name,
		})
	}
	return results
}
