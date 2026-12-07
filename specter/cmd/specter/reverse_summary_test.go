// CLI integration tests for `specter reverse` summary + handoff
// (v0.13 C5+C6 / spec-reverse 1.3.0 AC-17/AC-18/AC-19).
//
// @spec spec-reverse
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/parser"
)

// AC-17 + AC-18: non-JSON mode emits a one-line summary AFTER the
// per-spec output, followed by a one-line handoff pointing at
// `specter explain <first-spec-id>` for gap triage.
//
// @ac AC-17
func TestReverseSummary_NonJsonEmitsSummaryAndHandoff(t *testing.T) {
	t.Run("spec-reverse/AC-17/non-JSON reverse emits summary line + handoff", func(t *testing.T) {
		dir := t.TempDir()

		// A minimal TS source file with a zod-style schema. The TS
		// adapter extracts constraints from it.
		tsContent := `import { z } from 'zod';
export const UserSchema = z.object({
  email: z.string().email(),
  age: z.number().int().min(18),
});
`
		if err := os.WriteFile(filepath.Join(dir, "user.ts"), []byte(tsContent), 0644); err != nil {
			t.Fatal(err)
		}

		out, code := runCLI(t, dir, "reverse", "--dry-run")
		if code != 0 {
			t.Fatalf("expected reverse --dry-run exit 0, got %d. output:\n%s", code, out)
		}

		// Summary line per C-13: "Found N constraints, M assertions,
		// K gaps across P file(s)." Allow singular/plural via pluralize.
		reSummary := regexp.MustCompile(`Found \d+ constraints?, \d+ assertions?, \d+ gaps? across \d+ files?\.`)
		if !reSummary.MatchString(out) {
			t.Errorf("expected C-13 summary line in output, got:\n%s", out)
		}

		// Handoff line per C-14: "Run `specter explain <id>` to review the
		// criteria in each generated draft."
		if !strings.Contains(out, "Run `specter explain") || !strings.Contains(out, "to review the criteria") {
			t.Errorf("expected C-14 handoff line in output, got:\n%s", out)
		}
	})
}

// AC-18: when specs were generated and the output is not JSON, the handoff
// line points at `specter explain <id>`, and <id> is the id of a spec this
// run generated. Two source files give two generated specs (the AC inputs).
// The generated ids are read back from the files the run wrote, not from the
// line under test, so a handoff naming an id the run never produced fails.
//
// @ac AC-18
func TestReverseSummary_HandoffNamesAGeneratedSpecID(t *testing.T) {
	t.Run("spec-reverse/AC-18/handoff names the id of a generated spec", func(t *testing.T) {
		dir := t.TempDir()
		sources := map[string]string{
			"auth.ts": `import { z } from 'zod';
export const AuthSchema = z.object({
  token: z.string().min(10),
});
`,
			"users.ts": `import { z } from 'zod';
export const UserSchema = z.object({
  email: z.string().email(),
  age: z.number().int().min(18),
});
`,
		}
		for name, content := range sources {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}

		out, code := runCLI(t, dir, "reverse")
		if code != 0 {
			t.Fatalf("expected reverse exit 0, got %d. output:\n%s", code, out)
		}

		// What this run generated, from disk.
		written, err := filepath.Glob(filepath.Join(dir, "specs", "*.spec.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if len(written) != 2 {
			t.Fatalf("expected 2 generated spec files (one per source file), got %d: %v\noutput:\n%s", len(written), written, out)
		}
		generated := map[string]bool{}
		for _, path := range written {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			pr := parser.ParseSpec(string(data))
			if !pr.OK {
				t.Fatalf("generated spec %s does not parse: %v", path, pr.Errors)
			}
			generated[pr.Value.ID] = true
		}
		if len(generated) != 2 {
			t.Fatalf("expected 2 distinct generated spec ids, got %v", generated)
		}

		// The handoff line, exactly once, in the form C-14 gives.
		reHandoff := regexp.MustCompile("(?m)^Run `specter explain ([^`\\s]+)` to review the criteria in each generated draft\\.$")
		matches := reHandoff.FindAllStringSubmatch(out, -1)
		if len(matches) != 1 {
			t.Fatalf("expected exactly one C-14 handoff line, found %d. output:\n%s", len(matches), out)
		}
		named := matches[0][1]
		if !generated[named] {
			t.Errorf("the handoff names %q, which is not the id of a spec this run generated (%v). output:\n%s", named, generated, out)
		}

		// C-14 places the handoff after the C-13 summary line.
		summaryAt := strings.Index(out, "\nFound ")
		if summaryAt < 0 || summaryAt > strings.Index(out, matches[0][0]) {
			t.Errorf("expected the handoff after the summary line. output:\n%s", out)
		}

		// The step the line hands the operator works: `specter explain`
		// resolves the named id in the workspace this run left behind.
		explainOut, explainCode := runCLI(t, dir, "explain", named)
		if explainCode != 0 {
			t.Errorf("`specter explain %s` exit %d, want 0. output:\n%s", named, explainCode, explainOut)
		}
	})
}

// AC-19: --json mode suppresses BOTH the summary line and the handoff.
// Machine-readable consumers get only the structured payload.
//
// @ac AC-19
func TestReverseSummary_JsonSuppressesSummaryAndHandoff(t *testing.T) {
	t.Run("spec-reverse/AC-19/--json suppresses summary + handoff lines", func(t *testing.T) {
		dir := t.TempDir()

		tsContent := `import { z } from 'zod';
export const PaymentSchema = z.object({
  amount: z.number().positive(),
});
`
		if err := os.WriteFile(filepath.Join(dir, "payment.ts"), []byte(tsContent), 0644); err != nil {
			t.Fatal(err)
		}

		// Streams split, not combined. AC-19 is a claim about stdout, and
		// CombinedOutput cannot express it: it would pass while prose went to
		// stdout as long as the bytes happened to parse, and fail while stdout
		// was correct as soon as anything reached stderr.
		out, _, code := runCLISplit(t, dir, "reverse", "--dry-run", "--json")
		if code != 0 {
			t.Fatalf("expected reverse --dry-run --json exit 0, got %d. output:\n%s", code, out)
		}

		// JSON output should be parseable and not contain prose lines.
		if strings.Contains(out, "Found ") && strings.Contains(out, "across") {
			t.Errorf("expected --json mode to suppress C-13 summary line, got:\n%s", out)
		}
		if strings.Contains(out, "to review the criteria in each generated draft") {
			t.Errorf("expected --json mode to suppress C-14 handoff line, got:\n%s", out)
		}

		// Verify the JSON itself parses (downstream contract).
		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(out), &parsed); err != nil {
			t.Errorf("expected --json output to be valid JSON, got parse error: %v\noutput:\n%s", err, out)
		}
	})
}

// @ac AC-30
// C-14 requires the handoff to name something `specter explain` can do. It
// said "to triage gaps" for three releases while internal/explain had no gap
// handling at all, so the mandated next step did not exist.
func TestReverseSummary_HandoffNamesSomethingExplainDoes(t *testing.T) {
	t.Run("spec-reverse/AC-30/handoff names something explain does", func(t *testing.T) {
		dir := t.TempDir()
		tsContent := `import { z } from 'zod';
export const OrderSchema = z.object({
  total: z.number().positive(),
});
`
		if err := os.WriteFile(filepath.Join(dir, "order.ts"), []byte(tsContent), 0644); err != nil {
			t.Fatal(err)
		}

		out, code := runCLI(t, dir, "reverse", "--dry-run")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d. output:\n%s", code, out)
		}
		if !strings.Contains(out, "Run `specter explain") {
			t.Fatalf("no handoff line at all, so there is nothing to check:\n%s", out)
		}
		if strings.Contains(out, "triage gaps") {
			t.Errorf("the handoff tells the operator to triage gaps, and `specter explain` " +
				"has no gap handling. C-14 requires the line to name a capability the " +
				"command it points at actually has.")
		}
	})
}
