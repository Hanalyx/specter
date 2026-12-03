// @spec spec-check
package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/checker"
)

// @ac AC-83
func TestCheckManifestTestSelection(t *testing.T) {
	const contents = "# @spec parcel\n# @ac AC-99\ndef test_parcel():\n    pass\n"
	for _, tc := range []struct {
		path string
		exit int
	}{
		{parcelPythonTest, 1},
		{"other/test_parcel.py", 0},
		{"other/parcel_test.py", 0}, // The default walk recognizes this suffix.
	} {
		t.Run("spec-check/AC-83/"+tc.path, func(t *testing.T) {
			dir := surfaceWorkspace(t)
			surfaceRemove(t, dir, parcelGoTest)
			writeManifest(t, dir, "system: {name: parcel}\nsettings: {specs_dir: specs, strictness: threshold, tests_glob: 'tests/**/*.py'}\n")
			writeRawFile(t, dir, tc.path, contents)

			pass := "All 1 specs passed structural checks."
			oneLine(t, surfaceRun(t, dir, 0, "check", "--strict"), pass)
			text := surfaceRun(t, dir, tc.exit, "check", "--test", "--strict")
			wire := surfaceRun(t, dir, tc.exit, "check", "--test", "--strict", "--json")
			report := readWalkDocument[checker.CheckResult](t, wire)
			if tc.exit == 0 {
				if strings.TrimSpace(text) != pass {
					t.Errorf("unselected file changed check output: %s", text)
				}
				if len(report.Diagnostics) != 0 || report.Summary.Errors != 0 {
					t.Fatalf("unselected file produced diagnostics: %s", wire)
				}
				return
			}

			kinds := []string{"unknown_ac_ref", "unreachable_annotation"}
			if len(report.Diagnostics) != len(kinds) || report.Summary.Errors != len(kinds) {
				t.Fatalf("want both scans to report an error: %s", wire)
			}
			for i, kind := range kinds {
				d := report.Diagnostics[i]
				if d.Kind != kind || d.Severity != "error" ||
					!strings.Contains(filepath.ToSlash(d.Message), tc.path+":2") || !strings.Contains(d.Message, "AC-99") {
					t.Errorf("wrong %s diagnostic: %+v", kind, d)
				}
				if !strings.Contains(text, "error ["+kind+"]") || !strings.Contains(text, d.Message) {
					t.Errorf("text missing %s diagnostic: %s", kind, text)
				}
			}
		})
	}
}
