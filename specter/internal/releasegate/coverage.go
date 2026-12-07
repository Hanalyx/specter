package releasegate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// coverageEntryKeys are the fields `specter coverage --json` writes on every
// entry (coverage.SpecCoverageEntry), and the JSON kind each must have. The
// list fields are always arrays, never null, per spec-coverage C-14. spec_file
// is omitempty in the product, so it is not required.
var coverageEntryKeys = map[string]string{
	"spec_id":          "string",
	"tier":             "number",
	"total_acs":        "number",
	"covered_acs":      "array",
	"uncovered_acs":    "array",
	"no_test_acs":      "array",
	"coverage_pct":     "number",
	"threshold":        "number",
	"passes_threshold": "bool",
	"test_files":       "array",
}

// ValidateCoverage decides whether a `coverage --json` document is a
// measurement of the specs this run enumerated (C-06). specs maps each
// enumerated spec id to its AC ids. It returns the uncovered ACs as
// spec-id/AC-id, sorted, or a cause when the document does not qualify.
//
// A document qualifies only when it is a JSON object with a summary object
// and an entries array; it carries no stop_reason and no parse_errors; every
// entry has the product's identity and coverage fields with their kinds;
// covered and uncovered ACs partition the entry's ACs and add up to
// total_acs; and the entries name exactly the enumerated specs, each with
// exactly the ACs the gate read. An empty entries array qualifies only for a
// project with no specs.
func ValidateCoverage(data []byte, specs map[string][]string) ([]string, string) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, "coverage produced no report"
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, "coverage report is not a JSON object: " + err.Error()
	}
	if raw, ok := doc["stop_reason"]; ok && kindOf(raw) != "null" {
		var stop struct{ Kind, Message string }
		_ = json.Unmarshal(raw, &stop)
		return nil, fmt.Sprintf("coverage stopped before measuring (%s): %s", stop.Kind, stop.Message)
	}
	if raw, ok := doc["parse_errors"]; ok && kindOf(raw) == "array" {
		var list []json.RawMessage
		_ = json.Unmarshal(raw, &list)
		if len(list) > 0 {
			return nil, fmt.Sprintf("coverage report carries %d spec parse error(s)", len(list))
		}
	}
	if raw, ok := doc["summary"]; !ok || kindOf(raw) != "object" {
		return nil, "coverage report has no summary object"
	}
	raw, ok := doc["entries"]
	if !ok {
		return nil, "coverage report has no entries"
	}
	if k := kindOf(raw); k != "array" {
		return nil, fmt.Sprintf("coverage report entries is %s, not an array", k)
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, "coverage report entries are not all objects"
	}
	if len(entries) == 0 && len(specs) > 0 {
		return nil, fmt.Sprintf("coverage report has no entries for the %d enumerated spec(s)", len(specs))
	}

	seen := map[string]bool{}
	var uncovered []string
	for i, e := range entries {
		for key, want := range coverageEntryKeys {
			v, ok := e[key]
			if !ok {
				return nil, fmt.Sprintf("coverage entry %d has no %s", i+1, key)
			}
			if got := kindOf(v); got != want {
				return nil, fmt.Sprintf("coverage entry %d has %s as %s, not %s", i+1, key, got, want)
			}
		}
		var ent struct {
			SpecID    string   `json:"spec_id"`
			TotalACs  float64  `json:"total_acs"`
			Covered   []string `json:"covered_acs"`
			Uncovered []string `json:"uncovered_acs"`
		}
		if err := json.Unmarshal(mustJSON(e), &ent); err != nil {
			return nil, fmt.Sprintf("coverage entry %d does not decode: %v", i+1, err)
		}
		if ent.SpecID == "" {
			return nil, fmt.Sprintf("coverage entry %d has an empty spec_id", i+1)
		}
		if seen[ent.SpecID] {
			return nil, fmt.Sprintf("coverage report has more than one entry for %s", ent.SpecID)
		}
		seen[ent.SpecID] = true
		want, enumerated := specs[ent.SpecID]
		if !enumerated {
			return nil, fmt.Sprintf("coverage entry for %s, a spec the gate did not enumerate", ent.SpecID)
		}
		if int(ent.TotalACs) != len(ent.Covered)+len(ent.Uncovered) || ent.TotalACs != float64(int(ent.TotalACs)) {
			return nil, fmt.Sprintf("coverage entry for %s: total_acs %v is not covered plus uncovered", ent.SpecID, ent.TotalACs)
		}
		got := map[string]bool{}
		for _, id := range append(append([]string{}, ent.Covered...), ent.Uncovered...) {
			if got[id] {
				return nil, fmt.Sprintf("coverage entry for %s lists %s more than once", ent.SpecID, id)
			}
			got[id] = true
		}
		if !sameSet(got, want) {
			return nil, fmt.Sprintf("coverage entry for %s does not account for exactly the ACs the spec declares", ent.SpecID)
		}
		for _, ac := range ent.Uncovered {
			uncovered = append(uncovered, ent.SpecID+"/"+ac)
		}
	}
	var missing []string
	for id := range specs {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, "coverage report has no entry for " + strings.Join(missing, ", ")
	}
	sort.SliceStable(uncovered, func(i, j int) bool { return NaturalLess(uncovered[i], uncovered[j]) })
	return uncovered, ""
}

// kindOf names the JSON kind of a raw value.
func kindOf(raw json.RawMessage) string {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return "empty"
	}
	switch t[0] {
	case '{':
		return "object"
	case '[':
		return "array"
	case '"':
		return "string"
	case 't', 'f':
		return "bool"
	case 'n':
		return "null"
	}
	return "number"
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func sameSet(got map[string]bool, want []string) bool {
	w := map[string]bool{}
	for _, id := range want {
		w[id] = true
	}
	if len(w) != len(got) {
		return false
	}
	for id := range w {
		if !got[id] {
			return false
		}
	}
	return true
}
