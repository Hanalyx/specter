// @spec spec-check
package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

func diagnosticOrderWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, id := range map[string]string{"a.spec.yaml": "zulu", "b.spec.yaml": "beta", "c.spec.yaml": "alpha"} {
		spec := checkParitySpecYAML(id, "draft", 2,
			[]constraintFixture{
				{id: "C-01", desc: "Required.", ctype: "technical"},
				{id: "C-09", desc: "First orphan.", ctype: "technical"},
				{id: "C-02", desc: "Second orphan.", ctype: "technical"},
			}, []acFixture{
				{id: "AC-01", desc: "First case.", refs: []string{"C-01"}, priority: "high"},
				{id: "AC-02", desc: "Second case.", refs: []string{"C-01"}, priority: "high"},
			})
		writeSpec(t, dir, name, spec)
	}
	writeManifest(t, dir, "system: {name: sample}\nsettings:\n  strictness: threshold\n  warn_on_draft: true\n  tier_overrides: {alpha: 1, beta: 1, zulu: 1}\n")
	return dir
}

var wantSpecRows = []string{
	"draft_spec alpha", "draft_spec beta", "draft_spec zulu",
	"orphan_constraint alpha C-09", "orphan_constraint alpha C-02",
	"orphan_constraint beta C-09", "orphan_constraint beta C-02",
	"orphan_constraint zulu C-09", "orphan_constraint zulu C-02",
	"tier_conflict alpha", "tier_conflict beta", "tier_conflict zulu",
}

// Keep the identifying fields in report order. Annotation coordinates and AC
// tokens live in the message in both formats.
var orderTextRow = regexp.MustCompile(`^(?:warn|error|info) \[([^]]+)\] ([^ :]*)(?: ([^ (]+))?(?: \([^)]*\))?: (.+)$`)
var orderLocation = regexp.MustCompile(`(?:^| )([^ ]+_test\.go:[0-9]+) (?:references|declares) @ac (AC-[0-9]+)\b`)

func diagnosticRow(t *testing.T, kind, id, constraint, message string) string {
	t.Helper()
	row := strings.TrimSpace(kind + " " + id + " " + constraint)
	if kind == "domain_tier_conflict" {
		_, rest, found := strings.Cut(message, `domain "`)
		domain, _, closed := strings.Cut(rest, `"`)
		if !found || !closed {
			t.Fatalf("missing domain name in %q", message)
		}
		row += " " + domain
	}
	if kind == "unknown_ac_ref" || kind == "unreachable_annotation_unknown" {
		match := orderLocation.FindStringSubmatch(message)
		if match == nil {
			t.Fatalf("missing annotation coordinates in %q", message)
		}
		row += " " + match[1] + " " + match[2]
	}
	return row
}

func readCheckOrder(t *testing.T, format, stdout string) ([]string, checker.CheckSummary) {
	t.Helper()
	var rows []string
	if format == "json" {
		var result checker.CheckResult
		if err := json.Unmarshal([]byte(stdout), &result); err != nil {
			t.Fatal(err)
		}
		for _, d := range result.Diagnostics {
			rows = append(rows, diagnosticRow(t, d.Kind, d.SpecID, d.ConstraintID, d.Message))
		}
		return rows, result.Summary
	}
	body, summaryLine, ok := strings.Cut(strings.TrimSpace(stdout), "\n\n")
	if !ok {
		t.Fatalf("missing summary in %q", stdout)
	}
	var summary checker.CheckSummary
	if _, err := fmt.Sscanf(summaryLine, "%d error(s), %d warning(s), %d info", &summary.Errors, &summary.Warnings, &summary.Info); err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(body, "\n") {
		m := orderTextRow.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("unrecognized diagnostic %q", line)
		}
		rows = append(rows, diagnosticRow(t, m[1], m[2], m[3], m[4]))
	}
	return rows, summary
}

func checkOrderArgs(format string, flags ...string) []string {
	args := append([]string{"check"}, flags...)
	if format == "json" {
		args = append(args, "--json")
	}
	return args
}

func assertOrder(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("diagnostic order:\n got %v\nwant %v", got, want)
	}
}

// @ac AC-76
func TestCheckDiagnosticOrderExact(t *testing.T) {
	t.Run("spec-check/AC-76", func(t *testing.T) {
		dir := diagnosticOrderWorkspace(t)
		for _, format := range []string{"text", "json"} {
			t.Run(format, func(t *testing.T) {
				out, _, code := runCLISplit(t, dir, checkOrderArgs(format)...)
				rows, summary := readCheckOrder(t, format, out)
				t.Run("rows", func(t *testing.T) { assertOrder(t, rows, wantSpecRows) })
				t.Run("verdict", func(t *testing.T) {
					if code != 0 || summary != (checker.CheckSummary{Warnings: 12}) {
						t.Errorf("exit %d, summary %+v", code, summary)
					}
				})
			})
		}
	})
}

// @ac AC-77
func TestCheckDiagnosticOrderRepeat(t *testing.T) {
	t.Run("spec-check/AC-77", func(t *testing.T) {
		dir := diagnosticOrderWorkspace(t)
		for _, format := range []string{"text", "json"} {
			t.Run(format, func(t *testing.T) {
				outputs := map[string]int{}
				for range 20 {
					out, stderr, code := runCLISplit(t, dir, checkOrderArgs(format)...)
					if code != 0 || out == "" {
						t.Fatalf("exit %d, stderr %s", code, stderr)
					}
					outputs[out]++
				}
				if len(outputs) != 1 {
					t.Errorf("20 fresh processes produced %d distinct stdout values", len(outputs))
				}
			})
		}
	})
}

var wantReferenceRows = []string{
	"unknown_ac_ref zulu a_test.go:2 AC-98", "unknown_ac_ref zulu a_test.go:2 AC-97", "unknown_ac_ref zulu a_test.go:10 AC-96",
	"unknown_ac_ref alpha z_test.go:2 AC-98", "unknown_ac_ref alpha z_test.go:2 AC-97",
}
var wantReachabilityRows = []string{
	"unreachable_annotation_unknown a_test.go:2 AC-98", "unreachable_annotation_unknown a_test.go:2 AC-97", "unreachable_annotation_unknown a_test.go:10 AC-96",
	"unreachable_annotation_unknown z_test.go:2 AC-98", "unreachable_annotation_unknown z_test.go:2 AC-97",
}

func rowsOfKind(rows []string, kind string) []string {
	var selected []string
	for _, row := range rows {
		if strings.HasPrefix(row, kind+" ") {
			selected = append(selected, row)
		}
	}
	return selected
}

// @ac AC-78
func TestCheckDiagnosticOrderAnnotations(t *testing.T) {
	t.Run("spec-check/AC-78", func(t *testing.T) {
		dir := diagnosticOrderWorkspace(t)
		writeRawFile(t, dir, "a_test.go", "// @spec zulu\n// @ac AC-98 AC-97\npackage sample\n\n\n\n\n\n\n// @ac AC-96\n")
		writeRawFile(t, dir, "z_test.go", "// @spec alpha\n// @ac AC-98 AC-97\npackage sample\n")
		for _, format := range []string{"text", "json"} {
			t.Run(format, func(t *testing.T) {
				args := checkOrderArgs(format, "--test")
				out, _, code := runCLISplit(t, dir, args...)
				rows, summary := readCheckOrder(t, format, out)
				t.Run("prefix", func(t *testing.T) {
					if len(rows) < len(wantSpecRows) {
						t.Fatalf("only %d rows", len(rows))
					}
					assertOrder(t, rows[:len(wantSpecRows)], wantSpecRows)
				})
				t.Run("verdict", func(t *testing.T) {
					if code != 1 || summary != (checker.CheckSummary{Errors: 5, Warnings: 17}) {
						t.Errorf("exit %d, summary %+v", code, summary)
					}
				})
				t.Run("rule-blocks", func(t *testing.T) {
					want := slices.Concat(wantSpecRows, wantReferenceRows, wantReachabilityRows)
					if len(rows) != len(want) {
						t.Fatalf("got %d rows, want %d", len(rows), len(want))
					}
					for i, row := range rows {
						kind, _, _ := strings.Cut(want[i], " ")
						if !strings.HasPrefix(row, kind+" ") {
							t.Fatalf("row %d: got %q, want rule %s", i, row, kind)
						}
					}
				})
				t.Run("references", func(t *testing.T) { assertOrder(t, rowsOfKind(rows, "unknown_ac_ref"), wantReferenceRows) })
				t.Run("reachability", func(t *testing.T) {
					// A map walk may happen to give the expected order once.
					// Compare only reachability here so unrelated rules cannot kill this check.
					const runs = 64
					orders := map[string]int{}
					for range runs {
						output, _, _ := runCLISplit(t, dir, args...)
						findings, _ := readCheckOrder(t, format, output)
						order := rowsOfKind(findings, "unreachable_annotation_unknown")
						orders[strings.Join(order, " | ")]++
					}
					if orders[strings.Join(wantReachabilityRows, " | ")] != runs {
						t.Errorf("reachability orders in %d processes: %v", runs, orders)
					}
				})
			})
		}
	})
}

// Extract the id and filenames so a wording change still satisfies AC-79.
var duplicateIdentity = regexp.MustCompile(`\b(?:[a-z0-9_-]+\.spec\.yaml|alpha|zulu)\b`)

func duplicateRow(message string) string {
	return strings.Join(duplicateIdentity.FindAllString(message, -1), " ")
}

// @ac AC-79
func TestCheckDiagnosticOrderForwarding(t *testing.T) {
	t.Run("spec-check/AC-79", func(t *testing.T) {
		dir := t.TempDir()
		for name, id := range map[string]string{"a.spec.yaml": "zulu", "b.spec.yaml": "alpha", "c.spec.yaml": "zulu", "d.spec.yaml": "alpha"} {
			writeSpec(t, dir, name, minimalValidSpec(id, 2, "AC-01"))
		}
		want := []string{
			"zulu a.spec.yaml c.spec.yaml",
			"alpha b.spec.yaml d.spec.yaml",
		}
		for _, args := range [][]string{{"resolve"}, {"check"}, {"check", "--json"}} {
			t.Run(strings.Join(args, "-"), func(t *testing.T) {
				out, stderr, code := runCLISplit(t, dir, args...)
				if code != 1 {
					t.Errorf("exit %d, want 1", code)
				}
				var messages []string
				for line := range strings.SplitSeq(stderr, "\n") {
					if msg, ok := strings.CutPrefix(line, "error [duplicate_id] "); ok {
						messages = append(messages, duplicateRow(msg))
					}
				}
				assertOrder(t, messages, want)
				if args[0] != "check" {
					return
				}
				if len(args) == 1 {
					if out != "" {
						t.Errorf("check stdout %q, want empty", out)
					}
					return
				}
				var result checker.CheckResult
				if err := json.Unmarshal([]byte(out), &result); err != nil {
					t.Fatal(err)
				}
				if result.Summary != (checker.CheckSummary{Errors: 2}) {
					t.Errorf("summary %+v", result.Summary)
				}
				messages = nil
				for _, d := range result.Diagnostics {
					if d.Kind != "duplicate_id" {
						t.Errorf("unexpected diagnostic %+v", d)
					}
					messages = append(messages, duplicateRow(d.Message))
				}
				assertOrder(t, messages, want)
			})
		}
	})
}

// @ac AC-80
func TestCheckDomainWarningOrder(t *testing.T) {
	t.Run("spec-check/AC-80", func(t *testing.T) {
		dir := t.TempDir()
		for _, id := range []string{"alpha", "zulu"} {
			writeSpec(t, dir, id+".spec.yaml", minimalValidSpec(id, 2, "AC-01"))
		}
		writeManifest(t, dir, `system: {name: sample}
domains:
  core: {tier: 1, specs: [zulu, alpha]}
  extra: {tier: 3, specs: [alpha, zulu]}
`)
		want := []string{
			"domain_tier_conflict alpha core", "domain_tier_conflict alpha extra",
			"domain_tier_conflict zulu core", "domain_tier_conflict zulu extra",
		}
		for _, format := range []string{"text", "json"} {
			t.Run(format, func(t *testing.T) {
				out, stderr, code := runCLISplit(t, dir, checkOrderArgs(format)...)
				if code != 0 {
					t.Fatalf("exit %d, stderr %s", code, stderr)
				}
				rows, _ := readCheckOrder(t, format, out)
				assertOrder(t, rowsOfKind(rows, "domain_tier_conflict"), want)
			})
		}
	})
}
