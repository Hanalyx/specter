// annotations.go — runner annotation selection under C-03 and C-12.
//
// @spec spec-ingest
package ingest

import "github.com/Hanalyx/specter/internal/annotation"

// extractAnnotations selects the first name pair, then classname pair, then
// the first valid body spec and all valid candidates of the first qualifying
// AC record. Parser results preserve candidate order and duplicates.
func extractAnnotations(name, classname, body string) []annotation.Pair {
	for _, text := range []string{name, classname} {
		if pairs := annotation.Name(text).Pairs; len(pairs) > 0 {
			return pairs[:1]
		}
	}
	parsed := annotation.Body(body)
	if !parsed.Complete {
		return nil
	}
	specID := parsed.ValidSpecs[0]
	for _, record := range parsed.Records {
		if record.Tag != "ac" {
			continue
		}
		var pairs []annotation.Pair
		for i, token := range record.Raw {
			if record.Valid[i] {
				pairs = append(pairs, annotation.Pair{specID, token})
			}
		}
		if len(pairs) > 0 {
			return pairs
		}
	}
	return nil
}

// resultsFromAnnotations attaches one test's name and status to every pair.
func resultsFromAnnotations(name, classname, body string, status Status) []TestResult {
	pairs := extractAnnotations(name, classname, body)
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
