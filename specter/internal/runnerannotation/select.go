// Package runnerannotation selects runner evidence shared by ingest and static forecasts.
package runnerannotation

import "github.com/Hanalyx/specter/internal/annotation"

// Select prefers the first valid name pair, then classname pair; otherwise it
// pairs the first valid body spec with all valid ACs of the first qualifying
// body AC record, preserving candidate order and duplicates.
func Select(name, classname, body string) []annotation.Pair {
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
