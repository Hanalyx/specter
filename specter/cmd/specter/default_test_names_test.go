// @spec spec-check
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkDefaultNames(t *testing.T, content string, names []string, want map[string]int, exit int) string {
	t.Helper()
	dir := t.TempDir()
	writeSpec(t, dir, "example.spec.yaml", minimalValidSpec("example", 3, "AC-01"))
	writeManifest(t, dir, "system: {name: sample}\nsettings: {strictness: threshold}\n")
	tree := watchTree{dirs: map[string]watchDirectory{}}
	for i, name := range names {
		path := filepath.FromSlash(name)
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(path)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		tree.dirs[filepath.Dir(path)] = watchDirectory{tests: []testSelection{{}}}
		if tree.selectedFile(path) != (i < 2) {
			t.Errorf("wrong watch selection for %s", name)
		}
	}
	rows := referenceGrammarCLI(t, dir, false, want, exit)
	for _, name := range names[:2] {
		found := false
		for _, row := range rows {
			if strings.Contains(filepath.ToSlash(row.Message), name+":2") {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s:2 in %+v", name, rows)
		}
	}
	return dir
}

// @ac AC-93
func TestDefaultTSXNames(t *testing.T) {
	t.Run("spec-check/AC-93/TSX forecast matches TS", func(t *testing.T) {
		checkDefaultNames(t, "// @spec example\n// @ac AC-01\nit('quiet', () => {})\n", []string{"a.test.ts", "b.test.tsx", "plain.tsx"}, map[string]int{"unreachable_annotation/warning": 2}, 0)
	})
}

// @ac AC-94
func TestDefaultPytestNames(t *testing.T) {
	t.Run("spec-check/AC-94/pytest defaults and manifest selection", func(t *testing.T) {
		dir := checkDefaultNames(t, "# @spec example\n# @ac AC-3\ndef test_probe(): pass\n", []string{"tests/test_probe.py", "tests/probe_test.py", "tests/probe.py", "test_data/helper.py"}, map[string]int{"malformed_ac_id/error": 2}, 1)
		writeManifest(t, dir, "system: {name: sample}\nsettings: {tests_glob: ['**/test_*.py']}\n")
		rows := referenceGrammarCLI(t, dir, false, map[string]int{"malformed_ac_id/error": 1}, 1)
		if len(rows) != 1 || !strings.Contains(filepath.ToSlash(rows[0].Message), "tests/test_probe.py:2") {
			t.Errorf("unexpected configured selection: %+v", rows)
		}
	})
}
