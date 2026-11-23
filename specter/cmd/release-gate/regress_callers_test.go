// regress_callers_test.go holds regressions for `release-gate check-callers`:
// caller forms that look accepted on a line-by-line read but skip the gate
// (C-07), and pre-release setup steps that look right but do no work (C-08).
//
// @spec spec-release-gate
package main_test

import (
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// --- Makefile conditionals (C-07) -------------------------------------------

// conditionalForm wraps the rule line `prerelease: release-gate` in a make
// conditional. runs says whether make reads the wrapped line.
type conditionalForm struct {
	name   string
	before []string // lines before the wrapped rule line
	after  []string // lines after it
	runs   bool
}

func conditionalForms() []conditionalForm {
	return []conditionalForm{
		{"ifeq_false", []string{"ifeq (1,0)"}, []string{"endif"}, false},
		{"ifneq_false", []string{"ifneq (a,a)"}, []string{"endif"}, false},
		{"ifdef_undefined", []string{"ifdef RG_REGRESS_NEVER_DEFINED"}, []string{"endif"}, false},
		{"ifndef_defined", []string{"RG_REGRESS_DEFINED := 1", "ifndef RG_REGRESS_DEFINED"}, []string{"endif"}, false},
		{"else_of_true", []string{"ifeq (1,1)", "else"}, []string{"endif"}, false},
		{"ifeq_true", []string{"ifeq (1,1)"}, []string{"endif"}, true},
	}
}

// conditionalMutation removes release-gate from every prerelease rule line and
// appends the prerequisite again inside the conditional.
func conditionalMutation(c conditionalForm) mutation {
	return textMutation("conditional_"+c.name, func(t *testing.T, lines []string) []string {
		for _, i := range prereqLines(t, lines) {
			targets, prereqs, _ := rule(lines[i])
			var kept []string
			for _, p := range prereqs {
				if p != "release-gate" {
					kept = append(kept, p)
				}
			}
			lines[i] = strings.TrimSpace(strings.Join(targets, " ") + ": " + strings.Join(kept, " "))
		}
		lines = append(lines, "")
		lines = append(lines, c.before...)
		lines = append(lines, "prerelease: release-gate")
		lines = append(lines, c.after...)
		return append(lines, "")
	})
}

// wantCallersVerdict accepts either verdict, but requires the documented exit
// code, final line and, on FAIL, a violation naming only file.
func wantCallersVerdict(t *testing.T, r result, root, file string) {
	t.Helper()
	switch {
	case r.code == 0 && lastLine(r) == "check-callers: PASS":
		wantCallersPass(t, r)
	case r.code == 1 && lastLine(r) == "check-callers: FAIL":
		wantCallersFail(t, r, root, file)
	default:
		t.Errorf("want exit 0 with `check-callers: PASS` or exit 1 with `check-callers: FAIL`:\n%s", r)
	}
}

// @ac AC-23
func TestRegress_MakefileGateRuleInsideAConditional(t *testing.T) {
	bases := []struct {
		name string
		text func(t *testing.T) string
	}{
		{"fixture", func(t *testing.T) string { return testdata(t, "callers/Makefile") }},
		{"minimal", func(t *testing.T) string { return testdata(t, "make/Makefile") }},
		{"real-copy", func(t *testing.T) string { return readFile(t, filepath.Join(realProjectRoot, "Makefile")) }},
	}
	// Control: an unrelated conditional elsewhere does not change how the
	// Makefile calls the gate, so the accepted form with one still passes.
	// The negative cases below fail because of where the gate rule sits, not
	// because a conditional appears.
	unrelated := appendLine("unrelated_conditional", "ifeq ($(RG_REGRESS_VERBOSE),1)\nRG_REGRESS_FLAGS := -v\nendif")
	for _, b := range bases {
		t.Run("spec-release-gate/AC-23/regress/"+b.name+"/control-unrelated-conditional-passes", func(t *testing.T) {
			t.Parallel()
			text := b.text(t)
			prereqLines(t, strings.Split(text, "\n")) // the base must be in the accepted form
			wantCallersPass(t, runCallers(t, fixtureCallers(t).with(makefilePath, unrelated.apply(t, text)).root(t)))
		})
		for _, c := range conditionalForms() {
			m := conditionalMutation(c)
			t.Run("spec-release-gate/AC-23/regress/"+b.name+"/"+m.name, func(t *testing.T) {
				t.Parallel()
				root := fixtureCallers(t).with(makefilePath, m.apply(t, b.text(t))).root(t)
				r := runCallers(t, root)
				if c.runs {
					// Make reads this rule line, so the gate runs. The guard
					// need not evaluate conditionals: either verdict is
					// accepted, but it must be a well-formed one.
					wantCallersVerdict(t, r, root, makefilePath)
					return
				}
				wantCallersFail(t, r, root, makefilePath)
			})
		}
	}

	// Executable proof on the minimal form, whose release-gate recipe is
	// `false`: each false conditional lets make prerelease succeed without
	// the gate, and the true one still runs it. The unconditional accepted
	// form and the unrelated conditional are the controls.
	t.Run("spec-release-gate/AC-23/regress/minimal/conditional-make-prerelease-exits", func(t *testing.T) {
		t.Parallel()
		accepted := testdata(t, "make/Makefile")
		if code := makePrerelease(t, accepted); code == 0 {
			t.Fatal("make prerelease exit 0 on the accepted form; the failing gate recipe did not run")
		}
		if code := makePrerelease(t, unrelated.apply(t, accepted)); code == 0 {
			t.Error("make prerelease exit 0 with an unrelated conditional; the failing gate recipe did not run")
		}
		for _, c := range conditionalForms() {
			code := makePrerelease(t, conditionalMutation(c).apply(t, accepted))
			switch {
			case c.runs && code == 0:
				t.Errorf("%s: make prerelease exit 0, want non-zero: make should read the wrapped rule", c.name)
			case !c.runs && code != 0:
				t.Errorf("%s: make prerelease exit %d, want 0: the conditional does not skip the gate", c.name, code)
			}
		}
	})
}

// --- pre-release setup that does no work (C-08) ----------------------------

// setRunOf replaces the run of the gate job step that match selects.
func setRunOf(name, what string, match func(*yaml.Node) bool, run string) mutation {
	return nodeMutation(name, func(t *testing.T, doc *yaml.Node) {
		setKey(gateJobStep(t, doc, what, match), "run", strNode(run))
	})
}

// noOpSetupMutations keep each setup step in place but make it do no work: a
// dry run installs nothing, and make with -n, -q or -t builds no binary.
func noOpSetupMutations() []mutation {
	npm := runContains("npm ci")
	mk := runContains("make build")
	return []mutation{
		setRunOf("npm_ci_dry_run", "npm ci", npm, "npm ci --dry-run"),
		setRunOf("make_n_build", "make build", mk, "make -n build"),
		setRunOf("make_dry_run_build", "make build", mk, "make --dry-run build"),
		setRunOf("make_just_print_build", "make build", mk, "make --just-print build"),
		setRunOf("make_recon_build", "make build", mk, "make --recon build"),
		setRunOf("make_question_build", "make build", mk, "make -q build"),
		setRunOf("make_touch_build", "make build", mk, "make -t build"),
	}
}

// @ac AC-19
func TestRegress_PreReleaseSetupStepsThatDoNoWork(t *testing.T) {
	// Control: the unmutated fixture, the base of every case below, passes.
	t.Run("spec-release-gate/AC-19/regress/control-fixture-unmutated-passes", func(t *testing.T) {
		t.Parallel()
		wantCallersPass(t, runCallers(t, fixtureCallers(t).root(t)))
	})
	for _, m := range noOpSetupMutations() {
		t.Run("spec-release-gate/AC-19/regress/fixture/"+m.name, func(t *testing.T) {
			t.Parallel()
			files := fixtureCallers(t)
			root := files.with(prePath, m.apply(t, files[prePath])).root(t)
			wantCallersFail(t, runCallers(t, root), root, prePath)
		})
		t.Run("spec-release-gate/AC-19/regress/real-copy/"+m.name, func(t *testing.T) {
			t.Parallel()
			files := realCallers(t)
			root := files.with(prePath, m.apply(t, files[prePath])).root(t)
			wantCallersFail(t, runCallers(t, root), root, prePath)
		})
	}
}
