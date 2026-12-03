// @spec spec-manifest
package main

import "testing"

const parcelPythonTest = "tests/test_parcel.py"
const parcelGoTest = "parcel_test.go"

func selectionWorkspace(t *testing.T, annotated string) string {
	t.Helper()
	dir := surfaceWorkspace(t)
	writeManifest(t, dir, "system: {name: parcel}\nsettings:\n  specs_dir: specs\n  strictness: threshold\n  coverage: {tier2: 100}\n  tests_glob: 'tests/**/*.py'\n")
	surfaceResults(t, dir, "passed", "passed", "passed")
	python := "def test_parcel():\n    pass\n"
	if annotated == parcelPythonTest {
		python = "# @spec parcel\n# @ac AC-01\n# @ac AC-02\n# @ac AC-03\n" + python
		writeRawFile(t, dir, parcelGoTest, "package parcel\n")
	}
	writeRawFile(t, dir, parcelPythonTest, python)
	return dir
}

// Check each measured row before using coverage as the reference for another command.
func selectionRows(t *testing.T, dir, selectedAnnotation string, flags ...string) []map[string]any {
	t.Helper()
	exit, status := 0, "covered"
	var files []string
	if selectedAnnotation == "" {
		exit, status = 1, "uncovered"
	} else {
		files = []string{selectedAnnotation}
	}
	out := surfaceRun(t, dir, exit, append([]string{"coverage", "--json"}, flags...)...)
	entry := jsonObjects(t, evidenceDoc(t, out), "entries", 1)[0]
	var want []map[string]any
	for _, id := range []string{"AC-01", "AC-02", "AC-03"} {
		want = append(want, wantRow(id, status, "passed", files...))
	}
	return checkRows(t, entry, want...)
}

// @ac AC-89
func TestManifestSyncTestSelection(t *testing.T) {
	for _, tc := range []struct {
		name, annotated, selected string
		flags                     []string
	}{
		{"glob includes annotations", parcelPythonTest, parcelPythonTest, nil},
		{"glob excludes annotations", parcelGoTest, "", nil},
		{"override excludes annotations", parcelPythonTest, "", []string{"--tests", parcelGoTest}},
		{"override includes annotations", parcelGoTest, parcelGoTest, []string{"--tests", parcelGoTest}},
	} {
		t.Run("spec-manifest/AC-89/"+tc.name, func(t *testing.T) {
			dir := selectionWorkspace(t, tc.annotated)
			selectionRows(t, dir, tc.selected, tc.flags...)
			pass := tc.selected != ""
			exit, message := 0, "1 spec(s) meet coverage thresholds"
			if !pass {
				exit, message = 1, "1 spec(s) below coverage threshold"
			}
			out := surfaceRun(t, dir, exit, append([]string{"sync", "--json"}, tc.flags...)...)
			checkSyncPhase(t, out, pass, message)
		})
	}
}
