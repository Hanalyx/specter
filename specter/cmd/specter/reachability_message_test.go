// @spec spec-check
package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// @ac AC-68
func TestCheckReachabilityMessages(t *testing.T) {
	cases := []struct {
		name, file, source, kind string
	}{
		{
			name: "python-output-unknown", file: "transport_test.py",
			source: "# @spec transport-spec\n# @ac AC-01\ndef test_neutral():\n    print('// @spec transport-spec')\n    print('// @ac AC-01')\n",
			kind:   "unreachable_annotation_unknown",
		},
		{
			name: "python-no-output", file: "transport_test.py",
			source: "# @spec transport-spec\n# @ac AC-01\ndef test_neutral():\n    pass\n",
			kind:   "unreachable_annotation",
		},
		{
			name: "unsupported-registration", file: "transport.test.ts",
			source: "// @spec transport-spec\n// @ac AC-01\ntest.skip(\"transport-spec/AC-01\", () => {});\n",
			kind:   "unreachable_annotation_unknown",
		},
		{
			name: "supported-title-control", file: "transport.test.ts",
			source: "// @spec transport-spec\n// @ac AC-01\ntest(\"transport-spec/AC-01\", () => {});\n",
		},
	}
	for _, mode := range []string{"threshold", "zero-tolerance"} {
		for _, strict := range []bool{false, true} {
			for _, tc := range cases {
				t.Run(fmt.Sprintf("spec-check/AC-68/%s/%s/strict=%t", tc.name, mode, strict), func(t *testing.T) {
					dir := t.TempDir()
					writeManifestWithStrictness(t, dir, mode)
					writeDefectSpec(t, dir, defectSpec{id: "transport-spec", tier: 3, acIDs: []string{"AC-01"}})
					writeRawFile(t, dir, tc.file, tc.source)
					want, exit := map[string]int{}, 0
					if tc.kind != "" {
						severity := "warning"
						if tc.kind == "unreachable_annotation" && (mode == "zero-tolerance" || strict) {
							severity, exit = "error", 1
						}
						want[tc.kind+"/"+severity] = 1
					}
					// The shared CLI helper checks exact diagnostic counts, JSON fields,
					// final severity, exit codes and text/JSON message parity.
					ds := referenceGrammarCLI(t, dir, strict, want, exit)
					assertReachabilityJSONFields(t, dir, strict)
					args := []string{"check", "--test"}
					if strict {
						args = append(args, "--strict")
					}
					text, _, _ := runCLISplit(t, dir, args...)
					for _, d := range ds {
						if !strings.Contains(d.Message, tc.file+":2") || !strings.Contains(d.Message, "AC-01") {
							t.Errorf("message lost original file:line or source AC: %q", d.Message)
						}
						assertStaticReachabilityMessage(t, d.Kind, d.Message)
						textMessages := 0
						for _, line := range strings.Split(text, "\n") {
							if _, message, ok := strings.Cut(line, "["+d.Kind+"]"); ok {
								textMessages++
								assertStaticReachabilityMessage(t, d.Kind, strings.TrimSpace(message))
							}
						}
						if textMessages != 1 {
							t.Errorf("want one text message for %s, got %d: %s", d.Kind, textMessages, text)
						}
					}
				})
			}
		}
	}
}

// @spec spec-check
// @ac AC-68
func assertStaticReachabilityMessage(t *testing.T, kind, message string) {
	t.Helper()
	lower := strings.ToLower(message)
	for _, stale := range []string{
		"produces no runner-visible", "nor as a runtime print",
	} {
		if strings.Contains(lower, stale) {
			t.Errorf("message claims runtime behavior or a print remedy (%q): %q", stale, message)
		}
	}
	for _, claim := range []string{
		`\b(add|emit|print|log)\b.*\b(print|log|marker|output)`,
		`\b(test|tests)\b.*\b(run|runs|ran|execute|executes|executed|emit|emits|emitted|print|prints|printed|log|logs|logged)\b`,
	} {
		if regexp.MustCompile(claim).MatchString(lower) {
			t.Errorf("message must not offer runtime output as a remedy or claim runtime execution (%q): %q", claim, message)
		}
	}
	if kind == "unreachable_annotation_unknown" {
		for _, concept := range []string{"static", "reachability", "cannot", "determin", "name", "output", "registration"} {
			if !strings.Contains(lower, concept) {
				t.Errorf("unknown message must describe static uncertainty and possible name/output/registration limits; missing %q: %q", concept, message)
			}
		}
		if !regexp.MustCompile(`\b(or|may|might|could)\b`).MatchString(lower) {
			t.Errorf("unknown message must allow alternative limits rather than assign an exact cause: %q", message)
		}
		for _, cause := range []string{
			`\bbecause\s+(the|this|that|it|names?|output|test|registration)\b`,
			`\bso\s+(the|this|that|it|names?|output|test|registration)\b`,
			`\b(test )?shape\s+is\s+(unrecognized|unsupported|not recognized)\b`,
			`\bonly\b[^.;]*\b(unrecognized|unsupported)\s+(test )?shape\b`,
		} {
			if regexp.MustCompile(cause).MatchString(lower) {
				t.Errorf("unknown message must not assign a cause or blame only an unrecognized test shape (%q): %q", cause, message)
			}
		}
		return
	}
	if !strings.Contains(message, "transport-spec/AC-01") {
		t.Errorf("definite negative must name the exact target pair: %q", message)
	}
	if !regexp.MustCompile(`\bno supported static routes?\b.*\bselect`).MatchString(lower) || !strings.Contains(lower, "enclosing test") {
		t.Errorf("definite negative must say no supported static route selects the pair for the enclosing test: %q", message)
	}
}

func assertReachabilityJSONFields(t *testing.T, dir string, strict bool) {
	t.Helper()
	args := []string{"check", "--test", "--json"}
	if strict {
		args = append(args, "--strict")
	}
	stdout, _, _ := runCLISplit(t, dir, args...)
	var doc struct {
		Diagnostics []map[string]json.RawMessage `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("JSON: %v: %s", err, stdout)
	}
	for _, d := range doc.Diagnostics {
		if len(d) != 4 {
			t.Errorf("diagnostic field set changed; want only kind, severity, message, spec_id: %v", d)
		}
		for _, key := range []string{"kind", "severity", "message", "spec_id"} {
			if _, ok := d[key]; !ok {
				t.Errorf("diagnostic missing baseline field %s: %v", key, d)
			}
		}
		var specID *string
		if err := json.Unmarshal(d["spec_id"], &specID); err != nil || specID == nil || *specID != "" {
			t.Errorf("reachability spec_id must preserve baseline empty string, got %s (decode error: %v)", d["spec_id"], err)
		}
	}
}
