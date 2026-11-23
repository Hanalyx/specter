package releasegate

import (
	"encoding/json"
	"strings"
	"testing"
)

// --- C-07: Makefile lines inside conditionals ---

// A gate rule, gate recipe line, .IGNORE or MAKEFLAGS line inside any
// conditional block is a way to skip or ignore the gate that the guard
// rejects; the same lines outside a conditional pass.
//
// @spec spec-release-gate
// @ac AC-23
func TestImplMakefileConditionals(t *testing.T) {
	base := implReadRepo(t, MakefilePath)
	prereq := "prerelease: check test-race vulncheck dogfood release-gate\n"
	without := implMustReplace(t, base, prereq, "prerelease: check test-race vulncheck dogfood\n")
	gateRule := "release-gate: build\n\tgo build -o bin/release-gate ./cmd/release-gate/\n\t./bin/release-gate run\n"
	recipe := "\t./bin/release-gate run\n"

	rejected := map[string]string{
		"prerequisite only in ifeq":    without + "\nifeq (1,0)\nprerelease: release-gate\nendif\n",
		"prerequisite only in else":    without + "\nifeq (1,1)\nelse\nprerelease: release-gate\nendif\n",
		"prerequisite in nested ifdef": without + "\nifdef A\nifndef B\nprerelease: release-gate\nendif\nendif\n",
		"gate rule in ifneq":           implMustReplace(t, base, gateRule, "ifneq (1,1)\n"+gateRule+"endif\n"),
		"gate recipe line in ifeq":     implMustReplace(t, base, recipe, "ifeq (1,0)\n"+recipe+"endif\n"),
		"harmless MAKEFLAGS in ifdef":  base + "\nifdef CI\nMAKEFLAGS += -k\nendif\n",
		"export MAKEFLAGS in ifdef":    base + "\nifdef CI\nexport MAKEFLAGS\nendif\n",
		".IGNORE in ifeq":              base + "\nifeq (1,0)\n.IGNORE: other\nendif\n",
		"prerelease rule in ifeq":      base + "\nifeq (1,0)\nprerelease: other\nendif\n",
	}
	for name, mk := range rejected {
		t.Run("spec-release-gate/AC-23/"+name+" fails", func(t *testing.T) {
			code, out := implGuard(t, implCallerRoot(t, implReadRepo(t, CIWorkflow), implReadRepo(t, PreReleaseWorkflow), mk))
			if code != 1 || !strings.Contains(out, "conditional block") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}

	// Controls: the same lines outside any conditional pass, and an
	// unrelated conditional elsewhere does not taint the file.
	accepted := map[string]string{
		"separate unconditional prerequisite": without + "\nprerelease: release-gate\n",
		"unconditional MAKEFLAGS":             base + "\nMAKEFLAGS += -k\n",
		"unrelated conditional":               base + "\nifeq ($(CI),true)\nFOO := 1\nother: ; @true\nendif\n",
		"prerequisite after a closed block":   without + "\nifdef A\nFOO := 1\nendif\nprerelease: release-gate\n",
	}
	for name, mk := range accepted {
		t.Run("spec-release-gate/AC-23/control "+name+" passes", func(t *testing.T) {
			if code, out := implGuard(t, implCallerRoot(t, implReadRepo(t, CIWorkflow), implReadRepo(t, PreReleaseWorkflow), mk)); code != 0 {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}
}

// --- C-08: exact setup commands ---

// A pre-release setup step counts only in its exact accepted form; any other
// option, command or shell branch leaves the job without that step.
//
// @spec spec-release-gate
// @ac AC-19
func TestImplSetupCommandsAreExact(t *testing.T) {
	ci, mk := implReadRepo(t, CIWorkflow), implReadRepo(t, MakefilePath)
	pre := implReadRepo(t, PreReleaseWorkflow)
	npmStep := "        working-directory: specter/vscode-extension\n        run: npm ci\n"
	buildStep := "        run: make build\n"
	withNpm := func(run string) string { return implMustReplace(t, pre, npmStep, run) }
	withBuild := func(run string) string { return implMustReplace(t, pre, buildStep, run) }

	rejected := map[string]string{
		"npm ci --dry-run":        withNpm("        working-directory: specter/vscode-extension\n        run: npm ci --dry-run\n"),
		"npm ci --ignore-scripts": withNpm("        working-directory: specter/vscode-extension\n        run: npm ci --ignore-scripts\n"),
		"npm ci then masked":      withNpm("        working-directory: specter/vscode-extension\n        run: npm ci || true\n"),
		"npm ci only on failure":  withNpm("        working-directory: specter/vscode-extension\n        run: false || npm ci\n"),
		"npm ci in another dir":   withNpm("        run: npm ci --prefix specter\n"),
		"npm ci twice prefixed":   withNpm("        run: npm ci --prefix vscode-extension --prefix vscode-extension\n"),
		"make -n build":           withBuild("        run: make -n build\n"),
		"make --just-print build": withBuild("        run: make --just-print build\n"),
		"make --recon build":      withBuild("        run: make --recon build\n"),
		"make build lint":         withBuild("        run: make build lint\n"),
		"make build masked":       withBuild("        run: make build || true\n"),
		"env-prefixed make build": withBuild("        run: CI=1 make build\n"),
		"make build elsewhere":    withBuild("        working-directory: .\n        run: make build\n"),
		// C-08 reads the whole run value, so a skipped shell branch, a second
		// line or any other command makes the step something else.
		"npm ci in a skipped branch":     withNpm("        working-directory: specter/vscode-extension\n        run: false && npm ci; true\n"),
		"make build in a skipped branch": withBuild("        run: false && make build; true\n"),
		"npm ci then another line":       withNpm("        working-directory: specter/vscode-extension\n        run: |\n          npm ci\n          echo done\n"),
		"make build after another line":  withBuild("        run: |\n          echo building\n          make build\n"),
		"cd npm ci and more":             withNpm("        run: cd vscode-extension && npm ci && true\n"),
		"npm --prefix DIR ci":            withNpm("        run: npm --prefix vscode-extension ci\n"),
		"make build -C DIR":              withBuild("        working-directory: .\n        run: make build -C specter\n"),
		"npm ci --prefix= empty":         withNpm("        run: npm ci --prefix=\n"),
	}
	for name, p := range rejected {
		t.Run("spec-release-gate/AC-19/"+name+" fails", func(t *testing.T) {
			code, out := implGuard(t, implCallerRoot(t, ci, p, mk))
			if code != 1 || !strings.Contains(out, "caller: "+PreReleaseWorkflow+": ") {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}

	// Controls: the accepted spellings of the same two commands.
	accepted := map[string]string{
		"npm ci in the step directory": pre,
		"cd then npm ci":               withNpm("        run: cd vscode-extension && npm ci\n"),
		"npm ci --prefix DIR":          withNpm("        run: npm ci --prefix vscode-extension\n"),
		"npm ci --prefix=DIR":          withNpm("        run: npm ci --prefix=vscode-extension\n"),
		"npm ci as a block scalar":     withNpm("        working-directory: specter/vscode-extension\n        run: |\n          npm ci\n"),
		"make -C specter build":        withBuild("        working-directory: .\n        run: make -C specter build\n"),
		"make --directory DIR build":   withBuild("        working-directory: .\n        run: make --directory specter build\n"),
		"make --directory=specter":     withBuild("        working-directory: .\n        run: make --directory=specter build\n"),
		"cd DIR && make build":         withBuild("        working-directory: .\n        run: cd specter && make build\n"),
	}
	for name, p := range accepted {
		t.Run("spec-release-gate/AC-19/control "+name+" passes", func(t *testing.T) {
			if code, out := implGuard(t, implCallerRoot(t, ci, p, mk)); code != 0 {
				t.Fatalf("exit %d:\n%s", code, out)
			}
		})
	}
}

// --- C-06: a coverage document must be a measurement ---

func implEntry(spec string, covered, uncovered []string) map[string]any {
	if covered == nil {
		covered = []string{}
	}
	if uncovered == nil {
		uncovered = []string{}
	}
	return map[string]any{
		"spec_id": spec, "tier": 1, "total_acs": len(covered) + len(uncovered),
		"covered_acs": covered, "uncovered_acs": uncovered, "no_test_acs": []string{},
		"coverage_pct": 50, "threshold": 100, "passes_threshold": false, "test_files": []string{"a_test.go"},
		"spec_file": "specs/" + spec + ".spec.yaml",
	}
}

func implDoc(entries any) string {
	b, _ := json.Marshal(map[string]any{"entries": entries, "summary": map[string]any{"total_specs": 2}, "spec_candidates_count": 2})
	return string(b)
}

// ValidateCoverage decides C-06's coverage status from the product's JSON.
// A document that measures the enumerated specs is complete and yields its
// uncovered list (AC-17); any document that is not such a measurement is
// unavailable and yields no list (AC-21).
//
// @spec spec-release-gate
// @ac AC-17 AC-21
func TestImplValidateCoverage(t *testing.T) {
	specs := map[string][]string{"spec-x": {"AC-01", "AC-02"}, "spec-y": {"AC-01", "AC-10", "AC-2"}}
	valid := []any{
		implEntry("spec-x", []string{"AC-02"}, []string{"AC-01"}),
		implEntry("spec-y", []string{"AC-01"}, []string{"AC-10", "AC-2"}),
	}

	t.Run("spec-release-gate/AC-17/complete report lists every uncovered AC", func(t *testing.T) {
		uncovered, cause := ValidateCoverage([]byte(implDoc(valid)), specs)
		if cause != "" || strings.Join(uncovered, ",") != "spec-x/AC-01,spec-y/AC-2,spec-y/AC-10" {
			t.Fatalf("valid report: uncovered=%v cause=%q", uncovered, cause)
		}
		// An empty entries array is complete only for a project with no specs.
		if _, cause := ValidateCoverage([]byte(implDoc([]any{})), map[string][]string{}); cause != "" {
			t.Fatalf("empty project: %q", cause)
		}
	})

	withField := func(key string, v any) string {
		e := implEntry("spec-x", []string{"AC-02"}, []string{"AC-01"})
		if v == nil {
			delete(e, key)
		} else {
			e[key] = v
		}
		return implDoc([]any{e, valid[1]})
	}
	rejected := map[string]string{
		"entries null":           `{"entries":null,"summary":{}}`,
		"entries empty":          implDoc([]any{}),
		"entry empty object":     `{"entries":[{}],"summary":{}}`,
		"empty object":           `{}`,
		"no summary":             `{"entries":[]}`,
		"not json":               `coverage failed`,
		"no output":              ``,
		"array document":         `[]`,
		"entries an object":      `{"entries":{},"summary":{}}`,
		"covered null":           withField("covered_acs", "null-marker"),
		"spec_id missing":        withField("spec_id", nil),
		"tier missing":           withField("tier", nil),
		"total mismatch":         withField("total_acs", 5),
		"wrong AC set":           implDoc([]any{implEntry("spec-x", []string{"AC-02"}, []string{"AC-09"}), valid[1]}),
		"duplicate AC":           implDoc([]any{implEntry("spec-x", []string{"AC-01"}, []string{"AC-01"}), valid[1]}),
		"missing spec":           implDoc(valid[:1]),
		"extra spec":             implDoc(append(append([]any{}, valid...), implEntry("spec-z", nil, []string{"AC-01"}))),
		"duplicate spec":         implDoc(append(append([]any{}, valid...), valid[0])),
		"stop reason":            `{"entries":[],"summary":{},"stop_reason":{"kind":"unmet_precondition","message":"no results"}}`,
		"parse errors":           strings.Replace(implDoc(valid), `"entries"`, `"parse_errors":[{"file":"x"}],"entries"`, 1),
		"passes_threshold wrong": withField("passes_threshold", "yes"),
	}
	for name, doc := range rejected {
		doc = strings.Replace(doc, `"null-marker"`, "null", 1)
		t.Run("spec-release-gate/AC-21/"+name+" is unavailable", func(t *testing.T) {
			uncovered, cause := ValidateCoverage([]byte(doc), specs)
			if cause == "" || uncovered != nil {
				t.Fatalf("accepted: uncovered=%v", uncovered)
			}
		})
	}
}

// C-08: DIR is a literal relative path. From a step in the repository root,
// path.Join(".", "/specter") is "specter", so an absolute operand would be
// credited although npm, make and cd resolve it from the filesystem root.
//
// @spec spec-release-gate
// @ac AC-19
func TestImplSetupDirIsLiteralRelative(t *testing.T) {
	t.Run("spec-release-gate/AC-19/setup DIR must be a literal relative path", implSetupDirIsLiteralRelative)
}

func implSetupDirIsLiteralRelative(t *testing.T) {
	rejected := []string{
		"cd /specter && make build",
		"make -C /specter build",
		"make --directory /specter build",
		"make --directory=/specter build",
		"cd /specter/vscode-extension && npm ci",
		"npm ci --prefix /specter/vscode-extension",
		"npm ci --prefix=/specter/vscode-extension",
		"cd ~/specter && make build",
		"cd $GITHUB_WORKSPACE/specter && make build",
		"make -C 'specter' build",
		"make -C \"specter\" build",
		"make -C spec\\ter build",
		"cd `pwd`/specter && make build",
		// The positive grammar: every component is checked before cleaning,
		// so a pattern that path.Clean would drop still disqualifies the step.
		"cd x*/../specter && make build",
		"npm ci --prefix x*/../specter/vscode-extension",
		"npm ci --prefix=x?/../specter/vscode-extension",
		"make -C [s]pecter build",
		"make -C {specter,x} build",
		"make -C specter/ build",
		"make -C specter//. build",
		"make -C -specter build",
		"make -C specter#x build",
		"make -C !specter build",
		"make -C a=b/../specter build",
		"make -C specter;x build",
		"make -C specter|x build",
		"make -C (specter) build",
		"make -C <specter build",
		"cd specter&&make build",
		"cd specter &&make build",
		// DIR is everything after the first `=`, so a second `=` is part of it.
		"npm ci --prefix==specter/vscode-extension",
		"make --directory==specter build",
	}
	for _, run := range rejected {
		if tool, dir, ok := setupForm(run, "."); ok {
			t.Errorf("%q accepted as %s in %s", run, tool, dir)
		}
	}

	// A DIR that climbs above the repository root cannot be resolved, from
	// the root or from a step directory below it.
	climbing := map[string]string{
		"make -C ../specter build":                          ".",
		"cd .. && make build":                               ".",
		"make --directory=../../specter build":              "specter",
		"npm ci --prefix ../../../specter/vscode-extension": "specter/vscode-extension",
		"cd ../../../specter/vscode-extension && npm ci":    "specter/vscode-extension",
	}
	for run, stepDir := range climbing {
		if tool, dir, ok := setupForm(run, stepDir); ok {
			t.Errorf("%q from %s accepted as %s in %s", run, stepDir, tool, dir)
		}
	}

	// Controls for the same clarifications: runs of blanks between words,
	// a single `.` as DIR, and `..` that stays inside the repository.
	fromStep := map[[2]string]string{
		{"npm   ci \t --prefix  vscode-extension", "specter"}:   "specter/vscode-extension",
		{"cd  specter \t&&  make   build", "."}:                 "specter",
		{"npm ci --prefix .", "specter/vscode-extension"}:       "specter/vscode-extension",
		{"npm ci --prefix=.", "specter/vscode-extension"}:       "specter/vscode-extension",
		{"make -C . build", "specter"}:                          "specter",
		{"cd . && make build", "specter"}:                       "specter",
		{"make -C .. build", "specter/vscode-extension"}:        "specter",
		{"npm ci --prefix ../vscode-extension", "specter/docs"}: "specter/vscode-extension",
	}
	for c, want := range fromStep {
		if _, dir, ok := setupForm(c[0], c[1]); !ok || dir != want {
			t.Errorf("%q from %s: ok=%v dir=%q, want %q", c[0], c[1], ok, dir, want)
		}
	}
	rejected = nil
	for _, run := range rejected {
		if tool, dir, ok := setupForm(run, "."); ok {
			t.Errorf("%q accepted as %s in %s", run, tool, dir)
		}
	}
	// Controls: the same forms with a literal relative DIR are credited with
	// the directory they run in.
	accepted := map[string]string{
		"cd specter && make build":                 "specter",
		"make -C ./specter build":                  "specter",
		"make --directory specter build":           "specter",
		"make -C ./x/../specter build":             "specter",
		"cd specter	&&	make build":                 "specter",
		"make -C spec_ter-1.x/../specter build":    "specter",
		"make --directory=specter build":           "specter",
		"cd specter/vscode-extension && npm ci":    "specter/vscode-extension",
		"npm ci --prefix specter/vscode-extension": "specter/vscode-extension",
		"npm ci --prefix=specter/vscode-extension": "specter/vscode-extension",
	}
	for run, want := range accepted {
		if _, dir, ok := setupForm(run, "."); !ok || dir != want {
			t.Errorf("%q: ok=%v dir=%q, want %q", run, ok, dir, want)
		}
	}

	// End to end through the guard: the real pre-release job with its build
	// step rewritten to an absolute DIR fails, and the relative form passes.
	ci, mk, pre := implReadRepo(t, CIWorkflow), implReadRepo(t, MakefilePath), implReadRepo(t, PreReleaseWorkflow)
	for run, wantPass := range map[string]bool{"cd /specter && make build": false, "cd specter && make build": true} {
		p := implMustReplace(t, pre, "        run: make build\n", "        working-directory: .\n        run: "+run+"\n")
		if code, out := implGuard(t, implCallerRoot(t, ci, p, mk)); (code == 0) != wantPass {
			t.Errorf("%q: exit %d\n%s", run, code, out)
		}
	}
}
