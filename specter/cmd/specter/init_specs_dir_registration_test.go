// init_specs_dir_registration_test.go -- `specter init` registers only spec
// files under settings.specs_dir and names every other spec file it finds.
//
// @spec spec-manifest
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// tierTwoSpec returns a valid Tier 2 spec with the given id and one criterion.
func tierTwoSpec(id string) string {
	return fmt.Sprintf(`spec:
  id: %s
  version: "1.0.0"
  status: approved
  tier: 2
  context:
    system: Fixture
  objective:
    summary: Fixture.
  constraints:
    - id: C-01
      description: The system MUST work.
  acceptance_criteria:
    - id: AC-01
      description: The system works.
      references_constraints: ["C-01"]
`, id)
}

// outsideWarning is the C-45 stderr line for a spec file outside specs/. The
// path is shown as a Go double-quoted string; callers pass plain ASCII paths
// that need no escapes, so the quotes are written literally here.
func outsideWarning(path string) string {
	return "warn: \"" + path + "\" is outside specs/ and was not registered; move it into specs/ to include it"
}

// outputLines splits command output into lines, dropping the final newline.
func outputLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return []string{}
	}
	return strings.Split(s, "\n")
}

// defaultDomain returns domains.default from the workspace manifest.
func defaultDomain(t *testing.T, dir string) map[string]any {
	t.Helper()
	m := parseManifestMap(t, readManifest(t, dir))
	return yamlMapping(t, yamlMapping(t, m, "domains"), "default")
}

// newWorkspace returns an empty directory with a readable base name. It sits
// under t.TempDir(), outside any tree that holds a specter.yaml.
func newWorkspace(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir workspace: %v", err)
	}
	return dir
}

// checkStructural runs check and asserts exit 0 and the summary line.
func checkStructural(t *testing.T, dir, wantLine string) {
	t.Helper()
	out, errOut, code := runCLISplit(t, dir, "check")
	if code != 0 {
		t.Errorf("check exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	oneLine(t, out, wantLine)
}

// @ac AC-92
func TestInitSkipsRootSpecAndNamesIt(t *testing.T) {
	t.Run("spec-manifest/AC-92/root spec is named, not registered", func(t *testing.T) {
		dir := newWorkspace(t, "rootspec")
		writeRawFile(t, dir, "pay.spec.yaml", tierTwoSpec("pay"))

		out, errOut, code := runCLISplit(t, dir, "init")
		if code != 0 {
			t.Fatalf("init exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		wantFirst := `Created specter.yaml with 0 spec(s) in system "rootspec"`
		if lines := outputLines(out); len(lines) == 0 || lines[0] != wantFirst {
			t.Errorf("init stdout first line: got %q, want %q", lines, wantFirst)
		}
		wantErr := []string{outsideWarning("pay.spec.yaml")}
		if got := outputLines(errOut); !reflect.DeepEqual(got, wantErr) {
			t.Errorf("init stderr lines = %q, want %q", got, wantErr)
		}

		def := defaultDomain(t, dir)
		if specs := def["specs"]; specs != nil && !reflect.DeepEqual(specs, []any{}) {
			t.Errorf("domains.default.specs after init = %#v, want absent or empty", specs)
		}
		desc, _ := def["description"].(string)
		if !strings.Contains(desc, "Add spec IDs") {
			t.Errorf("domains.default.description = %q, want it to contain %q", desc, "Add spec IDs")
		}
		if strings.Contains(desc, "could not be parsed") {
			t.Errorf("domains.default.description = %q, must not mention unparsed files", desc)
		}
		if _, err := os.Stat(filepath.Join(dir, "pay.spec.yaml")); err != nil {
			t.Errorf("pay.spec.yaml must stay at the root after init: %v", err)
		}
		if info, err := os.Stat(filepath.Join(dir, "specs")); err != nil || !info.IsDir() {
			t.Errorf("init must create specs/: %v", err)
		}

		checkStructural(t, dir, "All 0 specs passed structural checks.")

		if err := os.Rename(filepath.Join(dir, "pay.spec.yaml"), filepath.Join(dir, "specs", "pay.spec.yaml")); err != nil {
			t.Fatalf("move pay.spec.yaml into specs/: %v", err)
		}
		out, errOut, code = runCLISplit(t, dir, "init", "--refresh")
		if code != 0 {
			t.Fatalf("init --refresh exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		if specs := defaultDomain(t, dir)["specs"]; !reflect.DeepEqual(specs, []any{"pay"}) {
			t.Errorf("domains.default.specs after refresh = %#v, want [pay]", specs)
		}

		checkStructural(t, dir, "All 1 specs passed structural checks.")
	})
}

// @ac AC-93
func TestInitRegistersOnlySpecsDir(t *testing.T) {
	t.Run("spec-manifest/AC-93/mixed workspace registers only specs/", func(t *testing.T) {
		dir := newWorkspace(t, "mixed")
		for path, content := range map[string]string{
			"specs/pay.spec.yaml":         tierTwoSpec("pay"),
			"ship.spec.yaml":              tierTwoSpec("ship"),
			"docs/docs.spec.yaml":         tierTwoSpec("docs-spec"),
			"broken.spec.yaml":            "not: [valid\n",
			"node_modules/x/nm.spec.yaml": tierTwoSpec("nm-spec"),
			"vendor/v.spec.yaml":          tierTwoSpec("vend-spec"),
			"testdata/td.spec.yaml":       tierTwoSpec("td-spec"),
		} {
			writeRawFile(t, dir, path, content)
		}

		out, errOut, code := runCLISplit(t, dir, "init")
		if code != 0 {
			t.Fatalf("init exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		wantFirst := `Created specter.yaml with 1 spec(s) in system "mixed"`
		if lines := outputLines(out); len(lines) == 0 || lines[0] != wantFirst {
			t.Errorf("init stdout first line: got %q, want %q", lines, wantFirst)
		}
		if strings.Contains(out, "could not be parsed") {
			t.Errorf("init stdout reports unparsed files, but none are under specs/:\n%s", out)
		}
		wantErr := []string{
			outsideWarning("broken.spec.yaml"),
			outsideWarning("docs/docs.spec.yaml"),
			outsideWarning("ship.spec.yaml"),
		}
		if got := outputLines(errOut); !reflect.DeepEqual(got, wantErr) {
			t.Errorf("init stderr lines =\n%q\nwant\n%q", got, wantErr)
		}
		if specs := defaultDomain(t, dir)["specs"]; !reflect.DeepEqual(specs, []any{"pay"}) {
			t.Errorf("domains.default.specs after init = %#v, want [pay]", specs)
		}

		checkStructural(t, dir, "All 1 specs passed structural checks.")
	})

	t.Run("spec-manifest/AC-93/control only specs/ is silent", func(t *testing.T) {
		dir := newWorkspace(t, "control")
		writeRawFile(t, dir, "specs/pay.spec.yaml", tierTwoSpec("pay"))

		out, errOut, code := runCLISplit(t, dir, "init")
		if code != 0 {
			t.Fatalf("init exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
		}
		if errOut != "" {
			t.Errorf("init stderr = %q, want empty", errOut)
		}
		if specs := defaultDomain(t, dir)["specs"]; !reflect.DeepEqual(specs, []any{"pay"}) {
			t.Errorf("domains.default.specs after init = %#v, want [pay]", specs)
		}
	})
}

// @ac AC-95
func TestInitQuotesOutsidePaths(t *testing.T) {
	t.Run("spec-manifest/AC-95/quoted paths, one line each, byte order, sibling dir", func(t *testing.T) {
		dir := newWorkspace(t, "names")
		for _, path := range []string{
			"specs/pay.spec.yaml",
			"a/x.spec.yaml",
			"a-b.spec.yaml",
			"specs-old/y.spec.yaml",
			"nl\nwarn: fake.spec.yaml",
			"esc\x1b[2J.spec.yaml",
		} {
			writeRawFile(t, dir, path, tierTwoSpec("pay"))
		}

		out, errOut, code := runCLISplit(t, dir, "init")
		if code != 0 {
			t.Fatalf("init exit %d, want 0\nstdout:\n%s\nstderr:\n%q", code, out, errOut)
		}
		wantFirst := `Created specter.yaml with 1 spec(s) in system "names"`
		if lines := outputLines(out); len(lines) == 0 || lines[0] != wantFirst {
			t.Errorf("init stdout first line: got %q, want %q", lines, wantFirst)
		}
		const tail = " is outside specs/ and was not registered; move it into specs/ to include it"
		wantErr := []string{
			`warn: "a-b.spec.yaml"` + tail,
			`warn: "a/x.spec.yaml"` + tail,
			`warn: "esc\x1b[2J.spec.yaml"` + tail,
			`warn: "nl\nwarn: fake.spec.yaml"` + tail,
			`warn: "specs-old/y.spec.yaml"` + tail,
		}
		got := outputLines(errOut)
		if !reflect.DeepEqual(got, wantErr) {
			t.Errorf("init stderr lines =\n%q\nwant\n%q", got, wantErr)
		}
		if len(got) != 5 {
			t.Errorf("init stderr has %d lines, want 5", len(got))
		}
		if strings.ContainsRune(errOut, 0x1b) {
			t.Errorf("init stderr holds a raw ESC byte: %q", errOut)
		}
		if specs := defaultDomain(t, dir)["specs"]; !reflect.DeepEqual(specs, []any{"pay"}) {
			t.Errorf("domains.default.specs after init = %#v, want [pay]", specs)
		}
	})
}
