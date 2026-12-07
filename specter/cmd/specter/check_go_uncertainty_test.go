// @spec spec-check
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func uncertaintyWrite(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func uncertaintyCheck(t *testing.T, dir, kind string) {
	t.Helper()
	for _, mode := range []string{"threshold", "zero-tolerance"} {
		t.Run(mode, func(t *testing.T) {
			writeManifestWithStrictness(t, dir, mode)
			out, code := runCLI(t, dir, "check", "--test", "--json")
			wantCode, severity := 0, "warning"
			if kind == "unreachable_annotation" && mode == "zero-tolerance" {
				wantCode, severity = 1, "error"
			}
			if code != wantCode {
				t.Errorf("check exit=%d want %d: %s", code, wantCode, out)
			}
			doc := decodeSoleJSONDocument(t, out)
			diags := jsonDiagnosticObjects(doc)
			wantCount := 1
			if kind == "" {
				wantCount = 0
			}
			if len(diags) != wantCount {
				t.Errorf("diagnostics=%v want exactly %d", diags, wantCount)
			}
			for _, d := range diags {
				if d["kind"] != kind || d["severity"] != severity {
					t.Errorf("diagnostic=%v want %s/%s", d, kind, severity)
				}
			}
		})
	}
}

func uncertaintyRunner(t *testing.T, dir, terminal string, selected bool) {
	t.Helper()
	uncertaintyWrite(t, dir, "go.mod", "module fixture\n\ngo 1.23\n")
	cmd := exec.Command("go", "test", "-json", "-count=1", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("runner must exit 0: %v\n%s\n%s", err, stderr.String(), raw)
	}
	terminals := map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	for dec.More() {
		var event struct{ Action, Test string }
		if err := dec.Decode(&event); err != nil {
			t.Fatal(err)
		}
		if event.Test != "" && (event.Action == "pass" || event.Action == "fail" || event.Action == "skip") {
			terminals[event.Test] = event.Action
		}
	}
	wantTerminals := map[string]string{"TestActual": "pass", terminal: "pass"}
	if !reflect.DeepEqual(terminals, wantTerminals) {
		t.Errorf("terminal names=%v want %v", terminals, wantTerminals)
	}
	input, artifact := filepath.Join(dir, "runner.json"), filepath.Join(dir, "results.json")
	uncertaintyWrite(t, dir, "runner.json", string(raw))
	out, code := runCLI(t, dir, "ingest", "--go-test", input, "--output", artifact)
	if code != 0 {
		t.Fatalf("ingest exit=%d want 0: %s", code, out)
	}
	saved, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Results []struct {
			SpecID string `json:"spec_id"`
			ACID   string `json:"ac_id"`
		} `json:"results"`
	}
	if err := json.Unmarshal(saved, &result); err != nil {
		t.Fatal(err)
	}
	pairs := []string{}
	for _, r := range result.Results {
		pairs = append(pairs, r.SpecID+"/"+r.ACID)
	}
	want := []string{}
	if selected {
		want = []string{"user-create/AC-03"}
	}
	if !reflect.DeepEqual(pairs, want) {
		t.Errorf("ingest pairs=%v want %v; artifact=%s", pairs, want, saved)
	}
}

// @ac AC-62
func TestCheckGoHelperUncertainty(t *testing.T) {
	cases := []struct {
		label, argument, kind, terminal string
		selected                        bool
	}{
		{"canonical_suffix", `"user-create/AC-03#01"`, "unreachable_annotation_unknown", "TestActual/user-create/AC-03#01", true},
		{"unsuffixed", `"user-create/AC-03"`, "unreachable_annotation_unknown", "TestActual/user-create/AC-03", true},
		{"leading_zero", `"user-create/AC-03#001"`, "unreachable_annotation", "TestActual/user-create/AC-03#001", false},
		{"trailing_letter", `"user-create/AC-03#01x"`, "unreachable_annotation", "TestActual/user-create/AC-03#01x", false},
		{"ordinary", `"ordinary"`, "unreachable_annotation", "TestActual/ordinary", false},
		{"body_markers", `"// @spec user-create\n// @ac AC-03"`, "unreachable_annotation_unknown", "TestActual///_@spec_user-create_//_@ac_AC-03", false},
	}
	for _, c := range cases {
		t.Run("spec-check/AC-62/"+c.label, func(t *testing.T) {
			dir := t.TempDir()
			writeSpec(t, dir, "user.spec.yaml", minimalValidSpec("user-create", 1, "AC-03"))
			uncertaintyWrite(t, dir, "fixture_test.go", fmt.Sprintf(`package fixture
import "testing"
func helper(t *testing.T, name string) {
 t.Run(name, func(t *testing.T) { t.Log("ordinary") })
}
func TestActual(t *testing.T) {
 // @spec user-create
 // @ac AC-03
 helper(t, %s)
}
`, c.argument))
			uncertaintyCheck(t, dir, c.kind)
			uncertaintyRunner(t, dir, c.terminal, c.selected)
		})
	}
	for _, c := range []struct{ label, argument, kind string }{
		{"script_suffix", "user-create/AC-03#01", "unreachable_annotation"},
		{"script_unsuffixed", "user-create/AC-03", "unreachable_annotation_unknown"},
	} {
		t.Run("spec-check/AC-62/"+c.label, func(t *testing.T) {
			dir := t.TempDir()
			writeSpec(t, dir, "user.spec.yaml", minimalValidSpec("user-create", 1, "AC-03"))
			uncertaintyWrite(t, dir, "fixture.test.ts", fmt.Sprintf("test(\"ordinary\", () => {\n // @spec user-create\n // @ac AC-03\n helper(%q);\n});\n", c.argument))
			uncertaintyCheck(t, dir, c.kind)
		})
	}
}

// @ac AC-63
func TestCheckGoReservedNameUncertainOutput(t *testing.T) {
	for _, c := range []struct {
		name, kind string
		selected   bool
	}{
		{"user-create/AC-03#01", "", true},
		{"user-create/AC-03#001", "unreachable_annotation_unknown", false},
	} {
		t.Run("spec-check/AC-63/"+strings.ReplaceAll(c.name, "/", "_"), func(t *testing.T) {
			dir := t.TempDir()
			writeSpec(t, dir, "user.spec.yaml", minimalValidSpec("user-create", 1, "AC-03"))
			uncertaintyWrite(t, dir, "fixture_test.go", fmt.Sprintf(`package fixture
import "testing"
func TestActual(t *testing.T) {
 t.Run(%q, func(t *testing.T) {
  // @spec user-create
  // @ac AC-03
  t.Logf("%%s", "ordinary")
 })
}
`, c.name))
			uncertaintyCheck(t, dir, c.kind)
			uncertaintyRunner(t, dir, "TestActual/"+c.name, c.selected)
		})
	}
}
