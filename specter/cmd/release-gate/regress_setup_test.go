// regress_setup_test.go holds regressions for the pre-release job setup that
// `release-gate check-callers` checks (C-08). A setup step counts only when its
// whole `run` value, trimmed, is one of the single-line forms the interface
// lists. A `run` value that names the setup command inside a shell branch
// that never runs, or after a line that exits, does no setup.
//
// The executable proof runs each `run` value the way GitHub runs a bash step,
// with stand-in npm and make on PATH that write a marker when called.
//
// @spec spec-release-gate
package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// setupRun is one `run` value for the npm or the make setup step.
type setupRun struct {
	name, tool, run string
}

// skippedSetupRuns name the setup command but never run it under bash -e.
func skippedSetupRuns() []setupRun {
	return []setupRun{
		{"npm_false_and_semicolon_true", "npm", "false && npm ci; true"},
		{"npm_true_or", "npm", "true || npm ci"},
		{"npm_if_false", "npm", "if false; then npm ci; fi"},
		{"npm_exit_0_then_line", "npm", "exit 0\nnpm ci"},
		{"make_false_and_semicolon_true", "make", "false && make build; true"},
		{"make_true_or", "make", "true || make build"},
		{"make_if_false", "make", "if false; then make build; fi"},
		{"make_exit_0_then_line", "make", "exit 0\nmake build"},
	}
}

// acceptedSetupRuns are the interface's accepted forms. DIR is relative to
// the working directory the guard controls below give each step.
func acceptedSetupRuns() []setupRun {
	return []setupRun{
		{"npm_ci", "npm", "npm ci"},
		{"npm_ci_prefix", "npm", "npm ci --prefix vscode-extension"},
		{"npm_ci_prefix_equals", "npm", "npm ci --prefix=vscode-extension"},
		{"npm_cd_and_ci", "npm", "cd vscode-extension && npm ci"},
		{"make_build", "make", "make build"},
		{"make_C", "make", "make -C specter build"},
		{"make_directory", "make", "make --directory specter build"},
		{"make_directory_equals", "make", "make --directory=specter build"},
		{"make_cd_and_build", "make", "cd specter && make build"},
	}
}

// setupStepMatch selects the gate job's npm or make setup step.
func setupStepMatch(tool string) (string, func(*yaml.Node) bool) {
	if tool == "npm" {
		return "npm ci", runContains("npm ci")
	}
	return "make build", runContains("make build")
}

// setupRunMutation replaces the run of the setup step. With wd set, it also
// sets the step's working-directory; with wd "-", it removes the key, so the
// workflow default (specter) applies.
func setupRunMutation(s setupRun, wd string) mutation {
	what, match := setupStepMatch(s.tool)
	return nodeMutation(s.name, func(t *testing.T, doc *yaml.Node) {
		st := gateJobStep(t, doc, what, match)
		switch wd {
		case "":
		case "-":
			deleteKey(st, "working-directory")
		default:
			setKey(st, "working-directory", strNode(wd))
		}
		setKey(st, "run", strNode(s.run))
	})
}

// bashStep runs one run value as GitHub runs a bash step, with stand-in npm
// and make first on PATH. It returns the exit code and the marker lines.
func bashStep(t *testing.T, run string) (int, []string) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		setupFatalf(t, "bash is required for this proof: %v", err)
	}
	tools, work := t.TempDir(), t.TempDir()
	marker := filepath.Join(t.TempDir(), "marker.log")
	for _, name := range []string{"npm", "make"} {
		script := "#!/bin/sh\nprintf '" + name + " %s\\n' \"$*\" >> '" + marker + "'\n"
		if err := os.WriteFile(filepath.Join(tools, name), []byte(script), 0o755); err != nil {
			setupFatal(t, err)
		}
	}
	for _, d := range []string{"vscode-extension", "specter"} {
		if err := os.MkdirAll(filepath.Join(work, d), 0o755); err != nil {
			setupFatal(t, err)
		}
	}
	env := append(os.Environ(), "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	r := execute(t, work, env, bash, "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", run)
	return r.code, readLog(t, marker)
}

// @ac AC-19
func TestRegress_PreReleaseSetupInsideASkippedShellBranch(t *testing.T) {
	for _, s := range skippedSetupRuns() {
		m := setupRunMutation(s, "")
		t.Run("spec-release-gate/AC-19/regress/shell-skip/fixture/"+s.name, func(t *testing.T) {
			t.Parallel()
			files := fixtureCallers(t)
			root := files.with(prePath, m.apply(t, files[prePath])).root(t)
			wantCallersFail(t, runCallers(t, root), root, prePath)
		})
		t.Run("spec-release-gate/AC-19/regress/shell-skip/real-copy/"+s.name, func(t *testing.T) {
			t.Parallel()
			files := realCallers(t)
			root := files.with(prePath, m.apply(t, files[prePath])).root(t)
			wantCallersFail(t, runCallers(t, root), root, prePath)
		})
	}

	// Controls: each accepted form the fixture can express passes. The npm
	// step's DIR forms take the workflow default working directory
	// (specter); the make step's DIR forms take the repository root.
	for _, s := range acceptedSetupRuns() {
		wd := ""
		switch s.name {
		case "npm_ci_prefix", "npm_ci_prefix_equals", "npm_cd_and_ci":
			wd = "-"
		case "make_C", "make_directory", "make_directory_equals", "make_cd_and_build":
			wd = "."
		}
		m := setupRunMutation(s, wd)
		t.Run("spec-release-gate/AC-19/regress/shell-skip/control-accepted/"+s.name, func(t *testing.T) {
			t.Parallel()
			files := fixtureCallers(t)
			text := files[prePath]
			if s.name != "npm_ci" && s.name != "make_build" {
				text = m.apply(t, text)
			}
			wantCallersPass(t, runCallers(t, files.with(prePath, text).root(t)))
		})
	}

	// Executable proof: under bash -e each skipped form exits 0 and calls
	// neither npm nor make, and each accepted form calls its tool. The
	// accepted forms show the stand-ins and the marker work.
	t.Run("spec-release-gate/AC-19/regress/shell-skip/bash-proof", func(t *testing.T) {
		t.Parallel()
		for _, s := range skippedSetupRuns() {
			if code, marks := bashStep(t, s.run); code != 0 || len(marks) != 0 {
				t.Errorf("%s: bash exit %d, calls %v; want exit 0 and no call to %s", s.name, code, marks, s.tool)
			}
		}
		for _, s := range acceptedSetupRuns() {
			code, marks := bashStep(t, s.run)
			if code != 0 || len(marks) != 1 || !strings.HasPrefix(marks[0], s.tool+" ") {
				t.Errorf("%s: bash exit %d, calls %v; want exit 0 and one call to %s", s.name, code, marks, s.tool)
			}
		}
	})
}
