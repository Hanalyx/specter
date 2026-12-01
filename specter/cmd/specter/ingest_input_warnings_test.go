// @spec spec-ingest
package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestIngestInputWarnings(t *testing.T) {
	const (
		emptyWarning = "warn: input \"a-empty.xml\" scanned 0 test cases; extracted 0 results\n"
		plainWarning = "warn: input \"z-none.jsonl\" scanned 2 test cases; extracted 0 results\n"
		fixture      = "../../testdata/ingest-input-warnings"
	)
	type invocation struct {
		name                        string
		args                        []string
		scanned, extracted, dropped int
		warnings                    string
		golden                      string
	}
	twoJUnit := invocation{"two-junit", []string{"--junit", "live.xml", "--junit", "a-empty.xml"}, 1, 1, 0, emptyWarning, "one-pair.golden"}
	glob := invocation{"glob", []string{"--junit", "*.xml"}, 1, 1, 0, emptyWarning, "one-pair.golden"}
	mixedPair := invocation{"mixed-pair", []string{"--go-test", "z-none.jsonl", "--junit", "live.xml"}, 3, 1, 2, plainWarning, "one-pair.golden"}
	bothLive := invocation{"both-live", []string{"--junit", "live.xml", "--go-test", "live.jsonl"}, 2, 1, 0, "", "one-pair.golden"}
	single := invocation{"single", []string{"--junit", "a-empty.xml"}, 0, 0, 0, "", "empty.golden"}
	forward := invocation{"forward", []string{"--go-test", "z-none.jsonl", "--junit", "live.xml", "--junit", "a-empty.xml"}, 3, 1, 2, plainWarning + emptyWarning, "one-pair.golden"}
	reverse := invocation{"reverse", []string{"--junit", "a-empty.xml", "--junit", "live.xml", "--go-test", "z-none.jsonl"}, 3, 1, 2, emptyWarning + plainWarning, "one-pair.golden"}
	named := invocation{"named-ci", append([]string{"--stream", "ci"}, forward.args...), 3, 1, 2, "", "named-ci.golden"}

	checkRun := func(t *testing.T, tc invocation, verbose bool) {
		name := tc.name
		args := append([]string{"ingest"}, tc.args...)
		wantStderr := fmt.Sprintf("Scanned %d test cases; extracted %d (spec_id, ac_id) pairs; dropped %d with no runner-visible annotation.\n", tc.scanned, tc.extracted, tc.dropped)
		if verbose {
			name += "-verbose"
			args = append(args, "--verbose")
			for _, dropped := range []string{"TestPlainOne", "TestPlainTwo"} {
				wantStderr += "  dropped: " + dropped + " — no (spec_id, ac_id) pair found in name, classname, or output\n"
			}
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for _, file := range []string{"live.xml", "a-empty.xml", "live.jsonl", "z-none.jsonl"} {
				suffixWrite(t, dir, file, suffixRead(t, filepath.Join(fixture, file)))
			}
			out, stderr, code := runCLISplit(t, dir, args...)
			if code != 0 {
				t.Fatalf("exit %d, want 0; stderr %q", code, stderr)
			}
			suffixEqual(t, "stdout", out, fmt.Sprintf("Wrote %d result entries to .specter-results.json\n", tc.extracted))
			suffixEqual(t, "results file", suffixRead(t, filepath.Join(dir, ".specter-results.json")), suffixRead(t, filepath.Join(fixture, tc.golden)))

			// The contract orders input warnings relative to one another.
			// Existing stderr lines must also retain their original bytes and order.
			var warnings, other strings.Builder
			for line := range strings.SplitAfterSeq(stderr, "\n") {
				if strings.HasPrefix(line, "warn: input ") {
					warnings.WriteString(line)
				} else {
					other.WriteString(line)
				}
			}
			suffixEqual(t, "input warnings", warnings.String(), tc.warnings)
			suffixEqual(t, "other stderr", other.String(), wantStderr)
		})
	}

	// @ac AC-36
	t.Run("spec-ingest/AC-36/name each dead input", func(t *testing.T) {
		for _, tc := range []invocation{twoJUnit, glob, mixedPair} {
			checkRun(t, tc, false)
		}
	})
	// @ac AC-37
	t.Run("spec-ingest/AC-37/both files contribute the same pair", func(t *testing.T) {
		checkRun(t, bothLive, false)
	})
	// @ac AC-38
	t.Run("spec-ingest/AC-38/only a second input enables the warning", func(t *testing.T) {
		checkRun(t, single, false)
		checkRun(t, twoJUnit, false)
	})
	// @ac AC-39
	t.Run("spec-ingest/AC-39/warnings follow argument order", func(t *testing.T) {
		for _, tc := range []invocation{forward, reverse} {
			checkRun(t, tc, false)
			checkRun(t, tc, true)
		}
	})
	// @ac AC-40
	t.Run("spec-ingest/AC-40/preserve base artifacts across modes", func(t *testing.T) {
		for _, tc := range []invocation{twoJUnit, glob, mixedPair, bothLive, single, forward, reverse, named} {
			checkRun(t, tc, false)
		}
		checkRun(t, forward, true)
		checkRun(t, reverse, true)
	})
}
