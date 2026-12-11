// @spec spec-check
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

func checkTargetWorkspace(t *testing.T) string {
	t.Helper()
	return concreteWorkspace(t, bareCriterionSpec("alpha", 1)+`      expected_output: {value: 3}
    - id: AC-02
      description: A vague sibling.
      references_constraints: [C-01]
`)
}

func checkTargetResult(t *testing.T, dir, scope string, wantExit int, args ...string) checker.CheckResult {
	t.Helper()
	cmd := append([]string{"check"}, args...)
	out, stderr, code := runCLISplit(t, dir, cmd...)
	if code != wantExit || (scope != "" && !strings.Contains(out+stderr, scope)) {
		t.Errorf("%v: exit %d, want %d with scope %q; stdout %q stderr %q", cmd, code, wantExit, scope, out, stderr)
	}
	out, stderr, code = runCLISplit(t, dir, append(cmd, "--json")...)
	var doc struct {
		Scope *string `json:"scope"`
		checker.CheckResult
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v --json: %v; stdout %q stderr %q", cmd, err, out, stderr)
	}
	if code != wantExit || (scope == "" && doc.Scope != nil) || (scope != "" && (doc.Scope == nil || *doc.Scope != scope)) {
		t.Errorf("%v --json: exit %d, scope %v; stdout %s stderr %s", cmd, code, doc.Scope, out, stderr)
	}
	return doc.CheckResult
}

func withMissingDependency(id, dep string) string {
	return bareCriterionSpec(id, 1) + "  depends_on:\n    - spec_id: " + dep + "\n      relationship: requires\n"
}

// @ac AC-88
func TestCheckSelectedScope(t *testing.T) {
	t.Run("spec-check/AC-88/select only the relevant diagnostics", func(t *testing.T) {
		dir := checkTargetWorkspace(t)
		writeRawFile(t, dir, "beta.spec.yaml", withMissingDependency("beta", "elsewhere"))
		for _, s := range []string{"alpha", "alpha:AC-02"} {
			doc := checkTargetResult(t, dir, s, 1, s, "--concrete")
			if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Kind != "vague_criterion" || !strings.Contains(doc.Diagnostics[0].Message, "AC-02") || doc.Summary.Errors != 1 {
				t.Errorf("selected scope %s: %+v", s, doc)
			}
		}
		ok := checkTargetResult(t, dir, "alpha:AC-01", 0, "--concrete", "alpha:AC-01")
		if len(ok.Diagnostics) != 0 || ok.Summary.Errors != 0 {
			t.Errorf("healthy AC: %+v", ok)
		}
		all := checkTargetResult(t, dir, "", 1, "--concrete")
		if len(all.Diagnostics) != 1 || all.Diagnostics[0].Kind != "dangling_reference" || !strings.Contains(all.Diagnostics[0].Message, "elsewhere") {
			t.Errorf("workspace diagnostics: %+v", all)
		}
	})
}

// @ac AC-89
func TestCheckSelectedDependency(t *testing.T) {
	t.Run("spec-check/AC-89/transitive error belongs to the current target", func(t *testing.T) {
		dir := concreteWorkspace(t, withMissingDependency("alpha", "middle"))
		writeRawFile(t, dir, "middle.spec.yaml", withMissingDependency("middle", "absent"))
		writeRawFile(t, dir, "other.spec.yaml", withMissingDependency("other", "elsewhere"))
		doc := checkTargetResult(t, dir, "alpha:AC-01", 1, "alpha:AC-01")
		if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Kind != "dangling_reference" || !strings.Contains(doc.Diagnostics[0].Message, "middle") || !strings.Contains(doc.Diagnostics[0].Message, "absent") {
			t.Errorf("wrong dependency: %+v", doc)
		}
	})
}

// @ac AC-90
func TestCheckSelectedInvalid(t *testing.T) {
	t.Run("spec-check/AC-90/invalid operands or incomplete parse", func(t *testing.T) {
		dir := checkTargetWorkspace(t)
		for _, args := range [][]string{{"missing-spec"}, {"alpha:AC-99"}, {"alpha:"}, {"alpha:AC-1"}, {"alpha:AC-01:extra"}, {"alpha", "alpha"}} {
			doc := checkTargetResult(t, dir, strings.Join(args, " "), 1, args...)
			if len(doc.Diagnostics) != 1 || doc.Summary.Errors != 1 || doc.Diagnostics[0].Kind != "unknown_scope" {
				t.Errorf("%v diagnostics: %+v", args, doc)
			}
		}
		writeRawFile(t, dir, "broken.spec.yaml", "spec: [\n")
		doc := checkTargetResult(t, dir, "alpha:AC-01", 1, "alpha:AC-01")
		if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Kind != "parse_error" {
			t.Errorf("incomplete parse: %+v", doc)
		}
		writeRawFile(t, dir, "specter.yaml", "settings: [\n")
		doc = checkTargetResult(t, dir, "alpha:AC-01", 1, "alpha:AC-01")
		if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Kind != "manifest_error" {
			t.Errorf("invalid discovery settings: %+v", doc)
		}
	})
}

// @ac AC-91
func TestCheckSelectedAnnotations(t *testing.T) {
	t.Run("spec-check/AC-91/shared AC names in different specs", func(t *testing.T) {
		// A project may itself have a name normally excluded below the root.
		dir := filepath.Join(t.TempDir(), "dist")
		const settings = "schema_version: 1\nsystem:\n  name: fixture\nsettings:\n  specs_dir: specs\n"
		writeRawFile(t, dir, "specter.yaml", settings)
		writeRawFile(t, dir, "specs/alpha.spec.yaml", bareCriterionSpec("alpha", 1))
		writeRawFile(t, dir, "specs/beta.spec.yaml", bareCriterionSpec("beta", 1))
		writeRawFile(t, dir, "beta_test.go", "package beta\nimport \"testing\"\n// @spec beta\n// @ac AC-01\nfunc TestBeta(t *testing.T) {}\n")
		alpha := checkTargetResult(t, dir, "alpha:AC-01", 0, "alpha:AC-01", "--test", "--strict")
		if len(alpha.Diagnostics) != 0 {
			t.Errorf("alpha: %+v", alpha)
		}
		beta := checkTargetResult(t, dir, "beta:AC-01", 1, "beta:AC-01", "--test", "--strict")
		if len(beta.Diagnostics) != 1 || beta.Diagnostics[0].Kind != "unreachable_annotation" || beta.Summary.Errors != 1 {
			t.Errorf("beta: %+v", beta)
		}
		nested := filepath.Join(dir, "cmd")
		if err := os.Mkdir(nested, 0755); err != nil {
			t.Fatal(err)
		}
		for _, globs := range []string{"", "  tests_glob: ['*_test.go']\n"} {
			writeRawFile(t, dir, "specter.yaml", settings+globs)
			doc := checkTargetResult(t, nested, "beta:AC-01", 1, "beta:AC-01", "--test", "--strict")
			if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Kind != "unreachable_annotation" {
				t.Errorf("from nested directory with tests_glob %q: %+v", globs, doc)
			}
		}
	})
}
