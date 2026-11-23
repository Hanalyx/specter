// regress_literal_dir_test.go holds regressions for the DIR grammar of the
// pre-release setup steps that `release-gate check-callers` checks (C-08,
// interface section "Files check-callers reads"). DIR is one or more
// components joined by single `/`. Each component is `.`, `..` or characters
// from `A-Za-z0-9._-` not starting with `-`, and each is validated before the
// path is cleaned. Words are separated by spaces or tabs, and `&&` is a word
// of its own.
//
// Every negative operand cleans, joined to the step's effective working
// directory, to the directory the step must set up. So a guard that cleans
// first, or checks only what survives cleaning, credits it; only the grammar
// rejects it. A setup check confirms that for each case with a DIR operand.
//
// Cases reuse setupRun, dirCase, setupRunMutation, dirOperand and
// intendedDir from regress_setup_test.go.
//
// @spec spec-release-gate
package main_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// literalForm builds one accepted form around a DIR.
type literalForm struct {
	name, tool string
	run        func(dir string) string
}

func npmDirForms() []literalForm {
	return []literalForm{
		{"npm_prefix", "npm", func(d string) string { return "npm ci --prefix " + d }},
		{"npm_prefix_equals", "npm", func(d string) string { return "npm ci --prefix=" + d }},
		{"npm_cd", "npm", func(d string) string { return "cd " + d + " && npm ci" }},
	}
}

func makeDirForms() []literalForm {
	return []literalForm{
		{"make_C", "make", func(d string) string { return "make -C " + d + " build" }},
		{"make_directory", "make", func(d string) string { return "make --directory " + d + " build" }},
		{"make_directory_equals", "make", func(d string) string { return "make --directory=" + d + " build" }},
		{"make_cd", "make", func(d string) string { return "cd " + d + " && make build" }},
	}
}

// dirFrom is a working directory for the setup step: the setupRunMutation
// token, the effective directory relative to the repository root, and the
// operand that names the required directory from there.
type dirFrom struct {
	label, wd, eff string
}

var (
	npmFromSpecter = dirFrom{"from-specter", "-", "specter"}
	npmFromRoot    = dirFrom{"from-root", ".", "."}
	npmFromOwn     = dirFrom{"from-own-wd", "", "specter/vscode-extension"}
	makeFromRoot   = dirFrom{"from-root", ".", "."}
	makeFromOwn    = dirFrom{"from-own-wd", "", "specter"}
)

func literalCase(f literalForm, from dirFrom, tag, dir string) dirCase {
	return dirCase{setupRun{f.name + "/" + from.label + "/" + tag, f.tool, f.run(dir)}, from.wd, from.eff}
}

// wantOperandCleansToTarget fails through setupFatal when the case's operand,
// joined to its effective working directory and cleaned, is not the required
// directory. Such a case would fail for the wrong reason.
func wantOperandCleansToTarget(t *testing.T, c dirCase) {
	t.Helper()
	op := dirOperand(c.run)
	if op == "" {
		setupFatalf(t, "case %s: no DIR operand in %q", c.name, c.run)
	}
	if got := filepath.ToSlash(filepath.Join(c.eff, op)); got != intendedDir(c.tool) {
		setupFatalf(t, "case %s: operand %q from %s cleans to %s, want %s", c.name, op, c.eff, got, intendedDir(c.tool))
	}
}

// patternCases put a glob or brace pattern in a component that cleaning
// removes, in every DIR form.
func patternCases() []dirCase {
	patterns := []struct{ tag, comp string }{
		{"star", "x*"},
		{"question", "x?"},
		{"bracket", "x[ab]"},
		{"brace", "x{a,b}"},
	}
	var out []dirCase
	for _, p := range patterns {
		for _, f := range npmDirForms() {
			out = append(out, literalCase(f, npmFromSpecter, "pattern-"+p.tag, p.comp+"/../vscode-extension"))
		}
		out = append(out, literalCase(npmDirForms()[0], npmFromRoot, "pattern-"+p.tag, "specter/"+p.comp+"/../vscode-extension"))
		for _, f := range makeDirForms() {
			out = append(out, literalCase(f, makeFromRoot, "pattern-"+p.tag, p.comp+"/../specter"))
		}
	}
	return out
}

// characterCases use other operands the grammar excludes. Each still cleans
// to the required directory.
func characterCases() []dirCase {
	operands := []struct{ tag, npm, make string }{
		{"semicolon", "x;/../vscode-extension", "x;/../specter"},
		{"pipe", "x|/../vscode-extension", "x|/../specter"},
		{"ampersand", "x&/../vscode-extension", "x&/../specter"},
		{"hash", "x#/../vscode-extension", "x#/../specter"},
		{"bang", "x!/../vscode-extension", "x!/../specter"},
		{"equals", "x=/../vscode-extension", "x=/../specter"},
		{"single-quote", "x'/../vscode-extension", "x'/../specter"},
		{"backslash", "x\\/../vscode-extension", "x\\/../specter"},
		{"leading-dash-component", "-x/../vscode-extension", "-x/../specter"},
		{"inner-dash-component", "vscode-extension/-x/..", "specter/-x/.."},
		{"empty-component", "x//../vscode-extension", "x//../specter"},
		{"trailing-slash", "vscode-extension/", "specter/"},
	}
	var out []dirCase
	for _, o := range operands {
		for _, f := range npmDirForms() {
			out = append(out, literalCase(f, npmFromSpecter, o.tag, o.npm))
		}
		for _, f := range makeDirForms() {
			out = append(out, literalCase(f, makeFromRoot, o.tag, o.make))
		}
	}
	return out
}

// wordCases join `&&` to a neighboring word. The DIR is literal, so only the
// word rule rejects them.
func wordCases() []dirCase {
	return []dirCase{
		{setupRun{"npm_cd/from-specter/and-no-blanks", "npm", "cd vscode-extension&&npm ci"}, "-", "specter"},
		{setupRun{"npm_cd/from-specter/and-no-blank-before", "npm", "cd vscode-extension&& npm ci"}, "-", "specter"},
		{setupRun{"npm_cd/from-specter/and-no-blank-after", "npm", "cd vscode-extension &&npm ci"}, "-", "specter"},
		{setupRun{"make_cd/from-root/and-no-blanks", "make", "cd specter&&make build"}, ".", "."},
		{setupRun{"make_cd/from-root/and-no-blank-before", "make", "cd specter&& make build"}, ".", "."},
		{setupRun{"make_cd/from-root/and-no-blank-after", "make", "cd specter &&make build"}, ".", "."},
	}
}

// literalControls are accepted forms with plain literal DIRs, including `.`
// and `..` components that clean to the required directory.
func literalControls() []dirCase {
	var out []dirCase
	for _, d := range []struct{ tag, dir string }{
		{"plain", "vscode-extension"},
		{"dot-first", "./vscode-extension"},
		{"dotdot-up-and-back", "../specter/vscode-extension"},
		{"dot-last", "vscode-extension/."},
	} {
		for _, f := range npmDirForms() {
			out = append(out, literalCase(f, npmFromSpecter, d.tag, d.dir))
		}
	}
	for _, d := range []struct{ tag, dir string }{
		{"plain", "specter/vscode-extension"},
		{"dots-inside", "./specter/./vscode-extension"},
	} {
		for _, f := range npmDirForms() {
			out = append(out, literalCase(f, npmFromRoot, d.tag, d.dir))
		}
	}
	for _, f := range npmDirForms() {
		out = append(out, literalCase(f, npmFromOwn, "dot", "."))
	}
	for _, d := range []struct{ tag, dir string }{
		{"plain", "specter"},
		{"dot-first", "./specter"},
		{"dotdot-down-and-back", "specter/../specter"},
	} {
		for _, f := range makeDirForms() {
			out = append(out, literalCase(f, makeFromRoot, d.tag, d.dir))
		}
	}
	for _, f := range makeDirForms() {
		out = append(out, literalCase(f, makeFromOwn, "dot", "."))
	}
	return out
}

// tabControls separate words with tabs.
func tabControls() []dirCase {
	return []dirCase{
		{setupRun{"npm_prefix/from-specter/tabs", "npm", "npm\tci\t--prefix\tvscode-extension"}, "-", "specter"},
		{setupRun{"npm_cd/from-specter/tabs", "npm", "cd\tvscode-extension\t&&\tnpm\tci"}, "-", "specter"},
		{setupRun{"make_C/from-root/tabs", "make", "make\t-C\tspecter\tbuild"}, ".", "."},
		{setupRun{"make_cd/from-root/tabs", "make", "cd\tspecter\t&&\tmake\tbuild"}, ".", "."},
	}
}

func runLiteralCase(t *testing.T, c dirCase, checkOperand, wantPass bool) {
	t.Helper()
	if checkOperand {
		wantOperandCleansToTarget(t, c)
	}
	files := fixtureCallers(t)
	root := files.with(prePath, setupRunMutation(c.setupRun, c.wd).apply(t, files[prePath])).root(t)
	r := runCallers(t, root)
	if wantPass {
		wantCallersPass(t, r)
		return
	}
	wantCallersFail(t, r, root, prePath)
}

// @ac AC-19
func TestRegress_PreReleaseSetupDirGrammar(t *testing.T) {
	for _, group := range []struct {
		prefix string
		cases  []dirCase
	}{
		{"pattern", patternCases()},
		{"character", characterCases()},
	} {
		for _, c := range group.cases {
			t.Run("spec-release-gate/AC-19/regress/dir-grammar/"+group.prefix+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				runLiteralCase(t, c, true, false)
			})
		}
	}
	for _, c := range wordCases() {
		t.Run("spec-release-gate/AC-19/regress/dir-grammar/word/"+c.name, func(t *testing.T) {
			t.Parallel()
			runLiteralCase(t, c, false, false)
		})
	}

	// Controls: the same forms with literal DIRs pass.
	for _, c := range literalControls() {
		t.Run("spec-release-gate/AC-19/regress/dir-grammar-control/"+c.name, func(t *testing.T) {
			t.Parallel()
			runLiteralCase(t, c, true, true)
		})
	}
	for _, c := range tabControls() {
		t.Run("spec-release-gate/AC-19/regress/dir-grammar-control/"+c.name, func(t *testing.T) {
			t.Parallel()
			if strings.ContainsAny(c.run, " ") {
				setupFatalf(t, "case %s: tab control holds a space: %q", c.name, c.run)
			}
			runLiteralCase(t, c, false, true)
		})
	}
}
