// doctor_fix_test.go -- CLI tests for `specter doctor --fix`.
//
// @spec spec-doctor
package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/manifest"
)

// legacySpecWithTrustLevel returns spec YAML carrying a trust_level key that
// will fail schema parse — the scenario doctor --fix is built for.
const legacySpecWithTrustLevel = `spec:
  id: legacy-spec
  version: "1.0.0"
  status: draft
  tier: 3
  trust_level: high
  context:
    system: test
    feature: test
  objective:
    summary: test
  constraints:
    - id: C-01
      description: "MUST something"
      type: technical
      enforcement: error
  acceptance_criteria:
    - id: AC-01
      description: "test"
      references_constraints: ["C-01"]
      priority: high
`

// @ac AC-12
// doctor --fix strips trust_level and the file parses cleanly afterwards.
func TestDoctor_Fix_StripsTrustLevel(t *testing.T) {
	t.Run("spec-doctor/AC-12/fix strips trust_level and file parses cleanly", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
		_ = os.MkdirAll(filepath.Dir(specPath), 0755)
		_ = os.WriteFile(specPath, []byte(legacySpecWithTrustLevel), 0644)

		out, _ := runCLI(t, dir, "doctor", "--fix", "--yes")
		// Post-fix: the file must parse, and the trust_level line must be gone.
		after, err := os.ReadFile(specPath)
		if err != nil {
			t.Fatalf("read after fix: %v", err)
		}
		if strings.Contains(string(after), "trust_level") {
			t.Errorf("trust_level not stripped; file:\n%s", after)
		}

		// Summary should name the file.
		if !strings.Contains(out, "legacy.spec.yaml") {
			t.Errorf("summary must name the rewritten file; got:\n%s", out)
		}
		// Verify the file now parses.
		_, code := runCLI(t, dir, "parse", specPath)
		if code != 0 {
			t.Errorf("expected clean parse after doctor --fix; exit=%d", code)
		}
	})
}

// @ac AC-13
// doctor --fix --dry-run prints the plan but writes nothing.
func TestDoctor_Fix_DryRun_DoesNotWrite(t *testing.T) {
	t.Run("spec-doctor/AC-13/dry-run prints plan and leaves file byte-identical", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
		_ = os.MkdirAll(filepath.Dir(specPath), 0755)
		_ = os.WriteFile(specPath, []byte(legacySpecWithTrustLevel), 0644)

		out, code := runCLI(t, dir, "doctor", "--fix", "--dry-run")
		if code != 0 {
			t.Fatalf("dry-run expected exit 0, got %d. output:\n%s", code, out)
		}
		if !strings.Contains(out, "would rewrite") && !strings.Contains(out, "would be rewritten") {
			t.Errorf("dry-run output must indicate `would rewrite`; got:\n%s", out)
		}
		// File must be byte-identical.
		after, _ := os.ReadFile(specPath)
		if string(after) != legacySpecWithTrustLevel {
			t.Errorf("dry-run must not modify the file; diff detected")
		}
	})
}

// @ac AC-14
// doctor (no --fix) must never write, even when drift is detected.
// Regression guard for C-07 — drift surfaces in the parse-error pattern
// analysis, but the filesystem stays untouched.
func TestDoctor_NoFix_DoesNotWrite(t *testing.T) {
	t.Run("spec-doctor/AC-14/plain doctor does not modify any files", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
		_ = os.MkdirAll(filepath.Dir(specPath), 0755)
		_ = os.WriteFile(specPath, []byte(legacySpecWithTrustLevel), 0644)

		_, _ = runCLI(t, dir, "doctor")
		after, _ := os.ReadFile(specPath)
		if string(after) != legacySpecWithTrustLevel {
			t.Errorf("plain doctor must not modify specs; file changed")
		}
	})
}

// @ac AC-15
// doctor --fix on a clean workspace (all specs parse) prints "no changes".
func TestDoctor_Fix_NoChanges_Exits0(t *testing.T) {
	t.Run("spec-doctor/AC-15/fix on clean workspace prints no changes", func(t *testing.T) {
		dir := t.TempDir()
		writeSpec(t, dir, "clean.spec.yaml", minimalValidSpec("clean", 3, "AC-01"))

		out, code := runCLI(t, dir, "doctor", "--fix", "--yes")
		if code != 0 {
			t.Errorf("expected exit 0 on clean workspace, got %d. output:\n%s", code, out)
		}
		if !strings.Contains(out, "no changes") {
			t.Errorf("expected `no changes` in output; got:\n%s", out)
		}
	})
}

// manifestWithoutSchemaVersion is the pre-v0.12 specter.yaml shape (no
// schema_version line). doctor --fix should canonicalize it.
const manifestWithoutSchemaVersion = `system:
  name: demo
  tier: 2
domains:
  default:
    tier: 2
    specs: []
`

// @ac AC-16
// doctor --fix on a workspace whose specter.yaml lacks schema_version adds
// schema_version: 1 at the top. ParseManifest then reports SchemaVersion=1
// and original content is byte-preserved after the new line.
func TestDoctor_Fix_Manifest_AddsSchemaVersion(t *testing.T) {
	t.Run("spec-doctor/AC-16/fix prepends schema_version to manifest lacking it", func(t *testing.T) {
		dir := t.TempDir()
		manifestPath := filepath.Join(dir, "specter.yaml")
		if err := os.WriteFile(manifestPath, []byte(manifestWithoutSchemaVersion), 0644); err != nil {
			t.Fatal(err)
		}

		out, _ := runCLI(t, dir, "doctor", "--fix", "--yes")

		after, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatalf("read after: %v", err)
		}
		// First non-empty line must be schema_version: 1.
		lines := strings.Split(string(after), "\n")
		var first string
		for _, l := range lines {
			if t := strings.TrimSpace(l); t != "" {
				first = t
				break
			}
		}
		if first != "schema_version: 1" {
			t.Errorf("first non-empty line = %q, want %q\nfile:\n%s", first, "schema_version: 1", after)
		}
		// Original content must still be present after the schema_version line.
		if !strings.Contains(string(after), "system:") || !strings.Contains(string(after), "name: demo") {
			t.Errorf("original manifest content not preserved; got:\n%s", after)
		}
		// Summary must mention the rewrite name.
		if !strings.Contains(out, "add-schema-version") {
			t.Errorf("summary must reference `add-schema-version` rewrite; got:\n%s", out)
		}
		// AC-16 spec text: "ParseManifest on the file reports SchemaVersion=1".
		// Enforce that downstream consumers actually see the value the rewrite
		// added — first-line literal check alone leaves the parser-side claim
		// unverified.
		m, err := manifest.ParseManifest(string(after))
		if err != nil {
			t.Fatalf("ParseManifest after --fix: %v\nfile:\n%s", err, after)
		}
		if m.SchemaVersion != 1 {
			t.Errorf("ParseManifest reports SchemaVersion=%d, want 1", m.SchemaVersion)
		}
	})
}

// @ac AC-17
// doctor --fix on a manifest that already declares schema_version leaves
// the file byte-unchanged.
func TestDoctor_Fix_Manifest_AlreadyCanonical_IsNoOp(t *testing.T) {
	t.Run("spec-doctor/AC-17/fix on already-canonical manifest is byte no-op", func(t *testing.T) {
		dir := t.TempDir()
		canonical := "schema_version: 1\n" + manifestWithoutSchemaVersion
		manifestPath := filepath.Join(dir, "specter.yaml")
		if err := os.WriteFile(manifestPath, []byte(canonical), 0644); err != nil {
			t.Fatal(err)
		}
		writeSpec(t, dir, "clean.spec.yaml", minimalValidSpec("clean", 3, "AC-01"))

		out, _ := runCLI(t, dir, "doctor", "--fix", "--yes")

		after, _ := os.ReadFile(manifestPath)
		if string(after) != canonical {
			t.Errorf("already-canonical manifest must be byte-unchanged; got:\n%s\nwant:\n%s", after, canonical)
		}
		// Should not name the manifest as rewritten in the summary.
		if strings.Contains(out, "add-schema-version") {
			t.Errorf("must not report add-schema-version when manifest already has schema_version; got:\n%s", out)
		}
	})
}

// legacySpecBlockScalarTrustLevel is a spec where trust_level uses the
// literal-style block scalar (`|`). doctor --fix must refuse to rewrite
// this shape (per AC-19) — line-based deletion would orphan the
// continuation lines and corrupt the file.
const legacySpecBlockScalarTrustLevel = `spec:
  id: legacy-spec
  version: "1.0.0"
  status: draft
  tier: 3
  trust_level: |
    high
    confidence
  context:
    system: test
    feature: test
  objective:
    summary: test
  constraints:
    - id: C-01
      description: "MUST something"
      type: technical
      enforcement: error
  acceptance_criteria:
    - id: AC-01
      description: "test"
      references_constraints: ["C-01"]
      priority: high
`

// @ac AC-19
// CLI integration: doctor --fix on a spec whose trust_level is a block
// scalar emits the `needs manual edit` summary block, leaves the file
// byte-unchanged, and does NOT include the file in the rewritten count.
func TestDoctor_Fix_BlockScalar_PrintsManualEditSummary(t *testing.T) {
	t.Run("spec-doctor/AC-19/block scalar trust_level produces manual-edit summary", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
		_ = os.MkdirAll(filepath.Dir(specPath), 0755)
		_ = os.WriteFile(specPath, []byte(legacySpecBlockScalarTrustLevel), 0644)

		out, _ := runCLI(t, dir, "doctor", "--fix", "--yes")

		// File must be byte-unchanged after refusal.
		after, err := os.ReadFile(specPath)
		if err != nil {
			t.Fatalf("read after: %v", err)
		}
		if string(after) != legacySpecBlockScalarTrustLevel {
			t.Errorf("file must be byte-unchanged when --fix refuses; got:\n%s", after)
		}

		// Summary must include the manual-edit block.
		if !strings.Contains(out, "need manual edit") {
			t.Errorf("expected `need manual edit` summary block; got:\n%s", out)
		}
		// Block-scalar reason must surface.
		if !strings.Contains(strings.ToLower(out), "block scalar") {
			t.Errorf("expected reason naming `block scalar`; got:\n%s", out)
		}
		// File name must appear in the manual-edit listing.
		if !strings.Contains(out, "legacy.spec.yaml") {
			t.Errorf("expected manual-edit entry to name legacy.spec.yaml; got:\n%s", out)
		}
		// Must NOT appear under the rewritten block — search for the
		// "rewritten" header that would only appear if at least one
		// successful rewrite happened.
		if strings.Contains(out, "doctor --fix: 1 file(s) rewritten") ||
			strings.Contains(out, "doctor --fix: 2 file(s) rewritten") {
			t.Errorf("file must not be counted as rewritten when refused; got:\n%s", out)
		}
	})
}

// @ac AC-18
// doctor --fix in a workspace with NO specter.yaml does not create one.
// The manifest canonicalization is a silent no-op when no manifest exists.
func TestDoctor_Fix_NoManifest_DoesNotCreate(t *testing.T) {
	t.Run("spec-doctor/AC-18/fix without manifest does not create one", func(t *testing.T) {
		dir := t.TempDir()
		writeSpec(t, dir, "clean.spec.yaml", minimalValidSpec("clean", 3, "AC-01"))

		out, _ := runCLI(t, dir, "doctor", "--fix", "--yes")

		if _, err := os.Stat(filepath.Join(dir, "specter.yaml")); err == nil {
			t.Errorf("doctor --fix must not create specter.yaml when one does not exist")
		}
		if strings.Contains(out, "add-schema-version") {
			t.Errorf("must not report add-schema-version when no manifest exists; got:\n%s", out)
		}
	})
}

// @ac AC-24
// confirmFixWithUser with TTY stdin and operator entering an affirmative
// answer ("y", "Y", "yes", "YES") → returns proceed=true, prints BETA
// warning and the prompt to stderr.
//
// Direct unit test of the helper rather than an exec.Cmd subprocess: a
// Go test process spawning a child via exec.Cmd cannot present a real
// pty to the child, so any subprocess test of "interactive y proceeds"
// is fundamentally a non-TTY test. The helper takes an isTTY bool and
// an io.Reader, so the unit-test path injects both directly.
func TestDoctor_Fix_BetaGate_YesProceeds(t *testing.T) {
	cases := []struct {
		name  string
		stdin string
	}{
		{"y", "y\n"},
		{"Y", "Y\n"},
		{"yes", "yes\n"},
		{"YES", "YES\n"},
	}
	for _, tc := range cases {
		t.Run("spec-doctor/AC-24/interactive "+tc.name+" proceeds", func(t *testing.T) {
			var stderr bytes.Buffer
			proceed, err := confirmFixWithUser(strings.NewReader(tc.stdin), true, &stderr)
			if err != nil {
				t.Fatalf("unexpected error from helper with TTY+%s: %v", tc.name, err)
			}
			if !proceed {
				t.Errorf("expected proceed=true for affirmative %q, got false", tc.stdin)
			}
			if !strings.Contains(stderr.String(), "[BETA]") {
				t.Errorf("expected [BETA] warning in stderr; got:\n%s", stderr.String())
			}
			// v0.13 D1 / spec-doctor 1.9.0: the warning's recommendation
			// block survives (commit-first / --dry-run / --yes). The
			// "known limitation" paragraph was dropped because C-17
			// closed the string-literal corruption gap.
			if !strings.Contains(stderr.String(), "Commit your spec files BEFORE running") {
				t.Errorf("expected warning to name the commit-first recommendation; got:\n%s", stderr.String())
			}
			if !strings.Contains(stderr.String(), "--dry-run") {
				t.Errorf("expected warning to name --dry-run as preview path; got:\n%s", stderr.String())
			}
			if !strings.Contains(stderr.String(), "Continue? (y/N)") {
				t.Errorf("expected `Continue? (y/N)` prompt; got:\n%s", stderr.String())
			}
		})
	}
}

// Only the CLI child for a typed-answer case overrides the descriptor check.
// It still reads the supplied bytes and takes the normal doctor --fix path.
func init() {
	if os.Getenv("SPECTER_TEST") == "1" && os.Getenv("SPECTER_TEST_DOCTOR_TTY") == "1" {
		stdinIsTTY = func() bool { return true }
	}
}

func doctorPromptWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeSpec(t, dir, "legacy.spec.yaml", legacySpecWithTrustLevel)
	writeFixture(t, dir, "sentinel.txt", "keep this file\n")
	return dir
}

func doctorWorkspaceFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := os.DirFS(dir)
	files := make(map[string]string)
	err := fs.WalkDir(tree, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(tree, path)
		if err == nil {
			files[path] = string(data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func doctorNullInput(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func runDoctorFixPrompt(t *testing.T, dir string, stdin io.Reader, typedAnswer bool, flags ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"doctor", "--fix"}, flags...)...)
	cmd.Dir = dir
	tty := "0"
	if typedAnswer {
		tty = "1"
	}
	cmd.Env = append(os.Environ(), "SPECTER_TEST=1", "SPECTER_TEST_DOCTOR_TTY="+tty)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var exitErr *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

// @ac AC-25
func TestDoctor_Fix_BetaGate_DeclineAborts(t *testing.T) {
	declineInputs := []struct {
		name  string
		stdin string
	}{
		{"empty (Enter)", "\n"},
		{"n then EOF", "n"},
		{"n", "n\n"},
		{"N", "N\n"},
		{"no", "no\n"},
		{"NO", "NO\n"},
		{"unrecognized", "maybe later\n"},
	}
	for _, tc := range declineInputs {
		t.Run("spec-doctor/AC-25/decline aborts ("+tc.name+")", func(t *testing.T) {
			var stderr bytes.Buffer
			proceed, err := confirmFixWithUser(strings.NewReader(tc.stdin), true, &stderr)
			if err != nil {
				t.Errorf("unexpected error from helper with TTY+%q: %v", tc.stdin, err)
			}
			if proceed {
				t.Errorf("expected proceed=false for non-affirmative %q, got true", tc.stdin)
			}

			dir := doctorPromptWorkspace(t)
			before := doctorWorkspaceFiles(t, dir)
			out, stderrCLI, code := runDoctorFixPrompt(t, dir, strings.NewReader(tc.stdin), true)
			if code != 0 || !slices.Contains(strings.Split(out, "\n"), "Aborted. No files modified.") {
				t.Errorf("typed %q: exit %d, stdout %q, stderr %q", tc.stdin, code, out, stderrCLI)
			}
			if after := doctorWorkspaceFiles(t, dir); !maps.Equal(before, after) {
				t.Errorf("typed %q: workspace changed: before %q, after %q", tc.stdin, before, after)
			}
		})
	}
}

// @ac AC-26
// `--yes` (and `-y`) bypass the warning AND prompt; rewrite proceeds.
func TestDoctor_Fix_BetaGate_YesFlagBypasses(t *testing.T) {
	for _, tc := range []struct{ flag, source string }{
		{"--yes", "null device"}, {"--yes", "pipe"}, {"-y", "pipe"},
	} {
		t.Run("spec-doctor/AC-26/"+tc.flag+" with "+tc.source, func(t *testing.T) {
			dir := doctorPromptWorkspace(t)
			want := doctorWorkspaceFiles(t, dir)
			const path = "specs/legacy.spec.yaml"
			want[path] = strings.Replace(want[path], "  trust_level: high\n", "", 1)

			var stdin io.Reader = strings.NewReader("n\n")
			if tc.source == "null device" {
				stdin = doctorNullInput(t)
			}
			out, stderr, code := runDoctorFixPrompt(t, dir, stdin, false, tc.flag)
			if code != 0 || strings.Contains(out+stderr, "[BETA]") || strings.Contains(out+stderr, "Continue? (y/N)") {
				t.Errorf("exit %d, stdout %q, stderr %q", code, out, stderr)
			}
			if got := doctorWorkspaceFiles(t, dir); !maps.Equal(got, want) {
				t.Errorf("workspace after repair: got %q, want %q", got, want)
			}
		})
	}
}

// @ac AC-27
func TestDoctor_Fix_BetaGate_NullInput(t *testing.T) {
	t.Run("spec-doctor/AC-27/EOF on null device refuses repair", func(t *testing.T) {
		dir := doctorPromptWorkspace(t)
		before := doctorWorkspaceFiles(t, dir)
		out, stderr, code := runDoctorFixPrompt(t, dir, doctorNullInput(t), false)
		if code != 1 {
			t.Errorf("exit %d, want 1", code)
		}
		const refusal = "--fix requires interactive confirmation; run with --yes (or -y) for non-interactive use, or run interactively"
		if !strings.Contains(stderr, refusal) {
			t.Errorf("missing refusal %q in stderr %q", refusal, stderr)
		}
		if slices.Contains(strings.Split(out, "\n"), "Aborted. No files modified.") {
			t.Errorf("unexpected decline line in stdout %q", out)
		}
		if after := doctorWorkspaceFiles(t, dir); !maps.Equal(before, after) {
			t.Errorf("workspace changed: before %q, after %q", before, after)
		}
	})
}

// @ac AC-27
// Keep the empty-pipe control alongside the real null-device case.
func TestDoctor_Fix_BetaGate_NonTTY_WithoutYes_Errors(t *testing.T) {
	t.Run("spec-doctor/AC-27/non-tty stdin without --yes errors with guidance", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
		_ = os.MkdirAll(filepath.Dir(specPath), 0755)
		_ = os.WriteFile(specPath, []byte(legacySpecWithTrustLevel), 0644)

		out, code := runCLIWithStdin(t, dir, "", "doctor", "--fix")

		if code == 0 {
			t.Errorf("expected non-zero exit when --fix with non-tty stdin and no --yes; got 0:\n%s", out)
		}
		if !strings.Contains(out, "--yes") {
			t.Errorf("expected error message naming --yes flag; got:\n%s", out)
		}
		after, _ := os.ReadFile(specPath)
		if string(after) != legacySpecWithTrustLevel {
			t.Errorf("file must be byte-unchanged on non-tty refusal; got:\n%s", after)
		}
	})
}

// @ac AC-28
// `--fix --dry-run` skips the BETA warning and prompt entirely (preview
// mode is read-only). Summary still prints.
func TestDoctor_Fix_BetaGate_DryRun_SkipsPrompt(t *testing.T) {
	t.Run("spec-doctor/AC-28/dry-run skips warning and prompt", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
		_ = os.MkdirAll(filepath.Dir(specPath), 0755)
		_ = os.WriteFile(specPath, []byte(legacySpecWithTrustLevel), 0644)

		out, code := runCLI(t, dir, "doctor", "--fix", "--dry-run")

		if code != 0 {
			t.Errorf("expected exit 0 on --dry-run; got %d", code)
		}
		if strings.Contains(out, "[BETA]") {
			t.Errorf("--dry-run must suppress [BETA] warning; got:\n%s", out)
		}
		if strings.Contains(out, "Continue? (y/N)") {
			t.Errorf("--dry-run must suppress prompt; got:\n%s", out)
		}
		if !strings.Contains(out, "would be rewritten") && !strings.Contains(out, "would rewrite") {
			t.Errorf("expected dry-run summary; got:\n%s", out)
		}
		after, _ := os.ReadFile(specPath)
		if string(after) != legacySpecWithTrustLevel {
			t.Errorf("--dry-run must not modify the file; got:\n%s", after)
		}
	})
}

// @ac AC-29
// Non-TTY stdin with piped affirmative content (echo y | specter doctor
// --fix) without --yes MUST refuse with the same error and exit code as
// AC-27. The TTY check fires BEFORE stdin is read, so what the pipe
// contains is irrelevant.
//
// Two layers cover this: (a) the helper unit-test path verifies that
// confirmFixWithUser with isTTY=false refuses regardless of the reader
// content; (b) the exec.Cmd integration test verifies the wiring
// produces the same error message + non-zero exit + byte-unchanged file.
func TestDoctor_Fix_BetaGate_NonTTY_WithContent_Errors(t *testing.T) {
	t.Run("spec-doctor/AC-29/helper non-tty with piped content refuses", func(t *testing.T) {
		piped := []string{"y\n", "yes\n", "Y\n", "arbitrary content from CI\n"}
		for _, content := range piped {
			var stderr bytes.Buffer
			proceed, err := confirmFixWithUser(strings.NewReader(content), false, &stderr)
			if err == nil {
				t.Errorf("expected refusal error for non-tty with content %q, got nil", content)
			}
			if proceed {
				t.Errorf("expected proceed=false for non-tty with content %q, got true", content)
			}
			if !strings.Contains(err.Error(), "--yes") {
				t.Errorf("expected error to name --yes flag; got %q", err.Error())
			}
		}
	})

	t.Run("spec-doctor/AC-29/cli non-tty with piped y refuses", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
		_ = os.MkdirAll(filepath.Dir(specPath), 0755)
		_ = os.WriteFile(specPath, []byte(legacySpecWithTrustLevel), 0644)

		out, code := runCLIWithStdin(t, dir, "y\n", "doctor", "--fix")

		if code == 0 {
			t.Errorf("expected non-zero exit when --fix with non-tty stdin (piped y) and no --yes; got 0:\n%s", out)
		}
		if !strings.Contains(out, "--yes") {
			t.Errorf("expected error message naming --yes flag; got:\n%s", out)
		}
		after, _ := os.ReadFile(specPath)
		if string(after) != legacySpecWithTrustLevel {
			t.Errorf("file must be byte-unchanged on non-tty refusal regardless of pipe content; got:\n%s", after)
		}
	})
}

// legacySpecWithTrustLevelAndOwner carries trust_level beside a second
// unknown field under spec:, the shape the report on unknown field ordering measured.
const legacySpecWithTrustLevelAndOwner = `spec:
  id: legacy-spec
  version: "1.0.0"
  status: draft
  tier: 3
  trust_level: high
  legacy_owner: payments-team
  context:
    system: test
  objective:
    summary: test
  constraints:
    - id: C-01
      description: "MUST something"
  acceptance_criteria:
    - id: AC-01
      description: "test"
      references_constraints: ["C-01"]
`

// @ac AC-34
// Every run reports and applies strip-trust-level, the other unknown field
// stays, and parse still reports it. Each run is a fresh process, so Go map
// order differs between runs. Before the fix, parse named one of the two
// fields at random, and 20 runs all applying the rewrite had odds near one
// in a million.
func TestDoctor_Fix_StripsTrustLevelBesideAnotherUnknownField(t *testing.T) {
	t.Run("spec-doctor/AC-34/rewrite applies on every run beside another unknown field", func(t *testing.T) {
		const runs = 20
		var dryMissed, fixMissed, ownerLost, ownerUnreported int
		for i := 0; i < runs; i++ {
			dir := t.TempDir()
			specPath := filepath.Join(dir, "specs", "legacy.spec.yaml")
			_ = os.MkdirAll(filepath.Dir(specPath), 0755)
			_ = os.WriteFile(specPath, []byte(legacySpecWithTrustLevelAndOwner), 0644)

			dry, _ := runCLI(t, dir, "doctor", "--fix", "--dry-run")
			if !strings.Contains(dry, "legacy.spec.yaml (strip-trust-level)") {
				dryMissed++
			}

			_, _ = runCLI(t, dir, "doctor", "--fix", "--yes")
			after, err := os.ReadFile(specPath)
			if err != nil {
				t.Fatalf("run %d: read after fix: %v", i+1, err)
			}
			if strings.Contains(string(after), "trust_level") {
				fixMissed++
			}
			if !strings.Contains(string(after), "legacy_owner: payments-team") {
				ownerLost++
			}

			parsed, code := runCLI(t, dir, "parse", specPath)
			if code == 0 || !strings.Contains(parsed, "Unknown field 'legacy_owner'") {
				ownerUnreported++
			}
		}
		if dryMissed != 0 {
			t.Errorf("dry run omitted strip-trust-level in %d of %d runs", dryMissed, runs)
		}
		if fixMissed != 0 {
			t.Errorf("--fix --yes left trust_level in place in %d of %d runs", fixMissed, runs)
		}
		if ownerLost != 0 {
			t.Errorf("legacy_owner was removed in %d of %d runs", ownerLost, runs)
		}
		if ownerUnreported != 0 {
			t.Errorf("parse did not report legacy_owner after the fix in %d of %d runs", ownerUnreported, runs)
		}
	})
}
