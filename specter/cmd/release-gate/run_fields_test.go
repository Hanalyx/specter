// run_fields_test.go covers spec discovery (C-01) and the structural field
// check (C-02) of `release-gate run`, observed through its stdout lines
// `spec:`, `discovery:`, `field:` and `stage: field check:`.
//
// @spec spec-release-gate
package main_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
)

// complete holds one gate run over completeProject, shared by the tests that
// need the passing case. Stale evidence is seeded at every report path first.
var complete struct {
	once sync.Once
	ok   bool
	def  projectDef
	root string
	res  result
}

func completeRun(t *testing.T) (projectDef, string, result) {
	t.Helper()
	complete.once.Do(func() {
		root, err := os.MkdirTemp(toolDir, "complete-")
		if err != nil {
			setupFatal(t, err)
		}
		def := completeProject()
		def.buildAt(t, root)
		seedStaleEvidence(t, root)
		complete.def, complete.root = def, root
		complete.res = runGate(t, root, gateOpts{})
		complete.ok = true
	})
	if !complete.ok {
		setupFatal(t, "the shared complete-fixture gate run did not finish; see the first test that used it")
	}
	return complete.def, complete.root, complete.res
}

func specFiles(def projectDef) []string {
	var out []string
	for _, s := range def.specs {
		out = append(out, s.file)
	}
	sort.Strings(out)
	return out
}

func wantFieldFailures(t *testing.T, r result, root string, want []fieldFailure) {
	t.Helper()
	got := fieldFailures(t, r, root)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("field failures, in printed order:\n got  %v\n want %v\n%s", got, want, r)
	}
}

// @ac AC-01
func TestFieldCheck_ConcreteSpecsAtEveryTierPass(t *testing.T) {
	t.Run("spec-release-gate/AC-01/tiers-1-2-3-concrete-pass", func(t *testing.T) {
		t.Parallel()
		def, _, r := completeRun(t)
		wantStage(t, r, "field check", "pass")
		if got := withPrefix(r, "field: "); len(got) != 0 {
			t.Errorf("concrete specs reported %d field failures, want 0: %v\n%s", len(got), got, r)
		}
		if got, want := withPrefix(r, "spec: "), specFiles(def); !reflect.DeepEqual(got, want) {
			t.Errorf("enumerated specs %v, want %v (sorted, relative to the project root)\n%s", got, want, r)
		}
	})
}

// @ac AC-02
func TestFieldCheck_InputsAbsentFailsAtEveryTier(t *testing.T) {
	t.Run("spec-release-gate/AC-02/inputs-absent-each-tier", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.specs[0].acs[1].inputs = ""
		// A commented-out key is text, not a YAML node: it must still be absent.
		def.specs[0].acs[1].extra = "      # inputs: {mode: threshold}\n"
		def.specs[1].acs = append(def.specs[1].acs, acDef{id: "AC-02", expected: "{exit_code: 0}"})
		def.goTests = append(def.goTests, binding{spec: "spec-t2", ac: "AC-02"})
		def.specs[2].acs[1].inputs = ""
		root := def.build(t)
		r := runGate(t, root, gateOpts{})

		wantGateFailed(t, r)
		wantStage(t, r, "field check", "fail")
		wantFieldFailures(t, r, root, []fieldFailure{
			{"specs/spec-t1.spec.yaml", "spec-t1/AC-02", "inputs", "absent"},
			{"specs/spec-t2.spec.yaml", "spec-t2/AC-02", "inputs", "absent"},
			{"specs/spec-t3.spec.yaml", "spec-t3/AC-02", "inputs", "absent"},
		})
	})
}

// @ac AC-03
func TestFieldCheck_ExpectedOutputAbsentFailsWhereProductCheckPasses(t *testing.T) {
	t.Run("spec-release-gate/AC-03/expected-output-absent-each-tier", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.specs[0].acs[1].expected = ""
		def.specs[1].acs = append(def.specs[1].acs, acDef{id: "AC-02", inputs: "{mode: threshold}"})
		def.goTests = append(def.goTests, binding{spec: "spec-t2", ac: "AC-02"})
		def.specs[2].acs[1].expected = ""
		root := def.build(t)

		// The case the product rule accepts: C-16 is satisfied by either field.
		if p := execute(t, root, nil, specterBin, "check", "--concrete", "--strict"); p.code != 0 {
			setupFatalf(t, "fixture precondition: specter check --concrete --strict exit %d, want 0\n%s", p.code, p)
		}

		r := runGate(t, root, gateOpts{})
		wantGateFailed(t, r)
		wantStage(t, r, "field check", "fail")
		wantStage(t, r, "check --concrete --strict", "pass")
		wantFieldFailures(t, r, root, []fieldFailure{
			{"specs/spec-t1.spec.yaml", "spec-t1/AC-02", "expected_output", "absent"},
			{"specs/spec-t2.spec.yaml", "spec-t2/AC-02", "expected_output", "absent"},
			{"specs/spec-t3.spec.yaml", "spec-t3/AC-02", "expected_output", "absent"},
		})
	})
}

// @ac AC-04
func TestFieldCheck_EachRejectedValueFormFails(t *testing.T) {
	t.Run("spec-release-gate/AC-04/twelve-rejected-forms", func(t *testing.T) {
		t.Parallel()
		forms := []struct{ value, kind string }{
			{"null", "null"},
			{"{}", "empty"},
			{"\"text\"", "scalar"},
			{"3", "scalar"},
			{"true", "scalar"},
			{"[1]", "sequence"},
		}
		var acs []acDef
		var want []fieldFailure
		n := 0
		for _, field := range []string{"inputs", "expected_output"} {
			for _, f := range forms {
				n++
				ac := okAC(acID(n))
				if field == "inputs" {
					ac.inputs = f.value
				} else {
					ac.expected = f.value
				}
				acs = append(acs, ac)
				want = append(want, fieldFailure{"specs/spec-t1.spec.yaml", "spec-t1/" + acID(n), field, f.kind})
			}
		}
		def := completeProject()
		def.specs[0].acs = acs
		def.goTests = []binding{{spec: "spec-t2", ac: "AC-01"}}
		root := def.build(t)
		r := runGate(t, root, gateOpts{})

		wantGateFailed(t, r)
		wantStage(t, r, "field check", "fail")
		wantFieldFailures(t, r, root, want)
	})
}

func acID(n int) string {
	return "AC-" + string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// @ac AC-05
func TestFieldCheck_SpecsDirectoryFailuresAreNotAnEmptyPass(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, root string)
	}{
		{"specs-dir-absent", func(t *testing.T, root string) {
			if err := os.RemoveAll(filepath.Join(root, "specs")); err != nil {
				setupFatal(t, err)
			}
		}},
		{"specs-dir-unreadable", func(t *testing.T, root string) {
			makeUnreadable(t, filepath.Join(root, "specs"))
		}},
		{"zero-spec-files", func(t *testing.T, root string) {
			if err := os.RemoveAll(filepath.Join(root, "specs")); err != nil {
				setupFatal(t, err)
			}
			writeFile(t, filepath.Join(root, "specs", "README.md"), "No specs here.\n")
			writeFile(t, filepath.Join(root, "specs", "notes.yaml"), "spec:\n  id: not-a-spec-file\n")
		}},
	}
	for _, c := range cases {
		t.Run("spec-release-gate/AC-05/"+c.name, func(t *testing.T) {
			t.Parallel()
			root := completeProject().build(t)
			c.setup(t, root)
			r := runGate(t, root, gateOpts{})

			wantGateFailed(t, r)
			wantStage(t, r, "field check", "fail")
			named := false
			for _, d := range discoveryFailures(r, root) {
				if d.path == "specs" && d.cause != "" {
					named = true
				}
			}
			if !named {
				t.Errorf("no `discovery: <specs dir>: <cause>` line naming the specs directory:\n%s", r)
			}
			if got := withPrefix(r, "spec: "); len(got) != 0 {
				t.Errorf("enumerated %v from a directory with no readable spec files:\n%s", got, r)
			}
		})
	}
	// Positive control: the same fixture with its specs present reports no
	// discovery failure and passes the field check.
	t.Run("spec-release-gate/AC-05/control-specs-present", func(t *testing.T) {
		t.Parallel()
		_, _, r := completeRun(t)
		if got := withPrefix(r, "discovery: "); len(got) != 0 {
			t.Errorf("complete fixture reported discovery failures %v:\n%s", got, r)
		}
		wantStage(t, r, "field check", "pass")
	})
}

// @ac AC-06
func TestFieldCheck_UnusableSpecFileFailsNamingIt(t *testing.T) {
	cases := []struct {
		name    string
		content string
		mode    func(t *testing.T, path string)
	}{
		{"unreadable-file", specDef{id: "spec-bad", tier: 1, acs: []acDef{okAC("AC-01")}}.yaml(), makeUnreadable},
		{"invalid-yaml", "spec:\n  id: [unclosed\n  tier: 1\n", nil},
		{"no-spec-mapping", "other:\n  id: spec-bad\n  tier: 1\n", nil},
		{"spec-is-scalar", "spec: just-text\n", nil},
	}
	t.Run("spec-release-gate/AC-06/unusable-spec-file", func(t *testing.T) {
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				root := completeProject().build(t)
				bad := filepath.Join(root, "specs", "bad.spec.yaml")
				writeFile(t, bad, c.content)
				if c.mode != nil {
					c.mode(t, bad)
				}
				r := runGate(t, root, gateOpts{})

				wantGateFailed(t, r)
				wantStage(t, r, "field check", "fail")
				named := false
				for _, d := range discoveryFailures(r, root) {
					if d.path == "specs/bad.spec.yaml" && d.cause != "" {
						named = true
					}
				}
				if !named {
					t.Errorf("no `discovery: specs/bad.spec.yaml: <cause>` line:\n%s", r)
				}
			})
		}
	})
}

// @ac AC-07
func TestFieldCheck_EnumeratesWhatSpecterDiscovers(t *testing.T) {
	t.Run("spec-release-gate/AC-07/exclusions-and-outside-specs-dir", func(t *testing.T) {
		t.Parallel()
		def := completeProject()
		def.manifest = defaultManifest + "  exclude: [drafts, node_modules]\n"
		gap := []acDef{{id: "AC-01"}}
		def.specs = append(def.specs,
			specDef{file: "specs/drafts/spec-gap.spec.yaml", id: "spec-gap", tier: 1, acs: gap},
			specDef{file: "other/spec-outside.spec.yaml", id: "spec-outside", tier: 1, acs: gap},
		)
		root := def.build(t)
		// Not a *.spec.yaml file, so not a spec file.
		writeFile(t, filepath.Join(root, "specs", "notes.yaml"), specDef{id: "spec-notes", tier: 1, acs: gap}.yaml())
		r := runGate(t, root, gateOpts{})

		wantStage(t, r, "field check", "pass")
		if got := withPrefix(r, "field: "); len(got) != 0 {
			t.Errorf("excluded or outside specs were checked: %v\n%s", got, r)
		}
		want := []string{"specs/spec-t1.spec.yaml", "specs/spec-t2.spec.yaml", "specs/spec-t3.spec.yaml"}
		got := withPrefix(r, "spec: ")
		if !reflect.DeepEqual(got, want) {
			t.Errorf("enumerated %v, want %v\n%s", got, want, r)
		}

		// The same set Specter itself discovers for this manifest.
		p := execute(t, root, nil, specterBin, "coverage", "--json", "--strictness", "annotation")
		var report struct {
			Entries []struct {
				SpecFile string `json:"spec_file"`
			} `json:"entries"`
		}
		if err := json.Unmarshal([]byte(p.stdout), &report); err != nil {
			setupFatalf(t, "parse specter coverage --json: %v\n%s", err, p)
		}
		var discovered []string
		for _, e := range report.Entries {
			discovered = append(discovered, filepath.ToSlash(e.SpecFile))
		}
		sort.Strings(discovered)
		if !reflect.DeepEqual(discovered, want) {
			setupFatalf(t, "fixture precondition: Specter discovers %v, want %v", discovered, want)
		}
		if !reflect.DeepEqual(got, discovered) {
			t.Errorf("gate enumerated %v, Specter discovers %v", got, discovered)
		}
	})
}
