// project_manifest_permissive_test.go runs the spec-coverage AC-60 and AC-61
// workspace under Specter's own specter.yaml. The release gate's promise that
// every acceptance criterion has a test rests on that manifest declaring
// settings.annotation with permissive false, so the project manifest is one
// more fixture for the missing-test rule of spec-coverage C-38. The cases in
// annotation_model_test.go cover the rule on a manifest written by the test;
// these fail when the project's manifest stops applying it.
//
// @spec spec-coverage
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// projectManifestWorkspace builds the AC-60 workspace under the given
// manifest bytes: one tier 3 spec with AC-01 and AC-02, and a test annotating
// AC-01 with a passing result. With coverAC02 set, AC-02 gets the same.
func projectManifestWorkspace(t *testing.T, manifest []byte, coverAC02 bool) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "specter.yaml"), manifest, 0644); err != nil {
		t.Fatal(err)
	}
	writeSpec(t, dir, "guard-spec.spec.yaml", minimalValidSpec("guard-spec", 3, "AC-01", "AC-02"))
	src := "// @spec guard-spec\n// @ac AC-01\nfunc TestOne(t *testing.T) {}\n"
	results := `{"spec_id": "guard-spec", "ac_id": "AC-01", "status": "passed", "test_name": "TestOne"}`
	if coverAC02 {
		src += "// @ac AC-02\nfunc TestTwo(t *testing.T) {}\n"
		results += `, {"spec_id": "guard-spec", "ac_id": "AC-02", "status": "passed", "test_name": "TestTwo"}`
	}
	if err := os.WriteFile(filepath.Join(dir, "guard_test.go"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".specter-results.json"), []byte(`{"results": [`+results+`]}`), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// yamlMapValue returns the value node stored under key in a mapping node.
func yamlMapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// withPermissive reads settings.annotation.permissive from a manifest as a
// YAML boolean, returns its value, and returns the manifest with only that
// scalar set to want. A value that is not an explicit boolean is an error. Layout, comments and every other key are left to the
// YAML encoder and do not affect the reading.
func withPermissive(manifest []byte, want bool) (current bool, out []byte, err error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(manifest, &doc); err != nil {
		return false, nil, err
	}
	if len(doc.Content) != 1 {
		return false, nil, fmt.Errorf("manifest is not one YAML document")
	}
	node := yamlMapValue(yamlMapValue(yamlMapValue(doc.Content[0], "settings"), "annotation"), "permissive")
	if node == nil {
		return false, nil, fmt.Errorf("settings.annotation.permissive is not declared")
	}
	// A null or blank value decodes into a Go bool as false without error,
	// so the tag is checked first: the key must hold an explicit boolean.
	if node.Kind != yaml.ScalarNode || node.ShortTag() != "!!bool" {
		return false, nil, fmt.Errorf("settings.annotation.permissive is not an explicit YAML boolean (found %s %q)", node.ShortTag(), node.Value)
	}
	if err := node.Decode(&current); err != nil {
		return false, nil, fmt.Errorf("settings.annotation.permissive is not a boolean: %v", err)
	}
	node.Tag, node.Value, node.Style = "!!bool", fmt.Sprintf("%t", want), 0
	out, err = yaml.Marshal(&doc)
	return current, out, err
}

func readProjectManifest(t *testing.T) []byte {
	t.Helper()
	// The test runs in cmd/specter; the project manifest is two levels up.
	manifest, err := os.ReadFile(filepath.Join("..", "..", "specter.yaml"))
	if err != nil {
		t.Fatalf("read the project manifest: %v", err)
	}
	return manifest
}

// @ac AC-60
func TestProjectManifest_MissingTestFails(t *testing.T) {
	manifest := readProjectManifest(t)

	t.Run("spec-coverage/AC-60/project manifest fails a criterion with no test", func(t *testing.T) {
		dir := projectManifestWorkspace(t, manifest, false)
		out, code := runCLI(t, dir, "coverage", "--strict")
		if code != 2 {
			t.Fatalf("coverage --strict exit = %d, want 2. output:\n%s", code, out)
		}
		if !noTestLineNames(out, "AC-02") {
			t.Errorf("AC-02 is not named on a `no test:` line:\n%s", out)
		}
		if noTestLineNames(out, "AC-01") {
			t.Errorf("AC-01 has a test and is named on a `no test:` line:\n%s", out)
		}
		// The manifest must state the value. A null, blank or absent value
		// would give the same exit through the default and is rejected here,
		// so the exit above cannot come from a default.
		if _, _, err := withPermissive(manifest, false); err != nil {
			t.Errorf("project manifest: %v", err)
		}
	})

	t.Run("spec-coverage/AC-60/project manifest passes once the criterion has a test", func(t *testing.T) {
		dir := projectManifestWorkspace(t, manifest, true)
		out, code := runCLI(t, dir, "coverage", "--strict")
		if code != 0 {
			t.Fatalf("coverage --strict exit = %d, want 0. output:\n%s", code, out)
		}
		if noTestLineNames(out, "AC-02") {
			t.Errorf("AC-02 has a test and is named on a `no test:` line:\n%s", out)
		}
	})
}

// @ac AC-61
func TestProjectManifest_PermissiveTrueOnlyWarns(t *testing.T) {
	manifest := readProjectManifest(t)

	t.Run("spec-coverage/AC-61/project manifest with only permissive set to true warns", func(t *testing.T) {
		// Control for the AC-60 case: the project manifest with nothing but
		// the permissive scalar changed. The violation is still reported and
		// the exit is 0, so the AC-60 failure comes from that value.
		current, softened, err := withPermissive(manifest, true)
		if err != nil {
			t.Fatalf("project manifest: %v", err)
		}
		if current {
			t.Fatalf("the project manifest sets settings.annotation.permissive to true; it must be false")
		}
		dir := projectManifestWorkspace(t, softened, false)
		out, code := runCLI(t, dir, "coverage", "--strict")
		if code != 0 {
			t.Fatalf("with permissive true, coverage --strict exit = %d, want 0. output:\n%s", code, out)
		}
		if !noTestLineNames(out, "AC-02") {
			t.Errorf("with permissive true, AC-02 is not named on a `no test:` line:\n%s", out)
		}
	})
}
