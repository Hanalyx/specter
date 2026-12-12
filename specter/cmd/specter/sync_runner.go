// @spec spec-sync
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Hanalyx/specter/internal/checker"
	"github.com/Hanalyx/specter/internal/coverage"
)

type observedGoTest struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	Outcome string `json:"outcome"`
	Target  bool   `json:"target"`
}
type expectedGoTest struct {
	ACID string `json:"ac_id"`
	File string `json:"file"`
	Name string `json:"name"`
}
type selectedExecution struct {
	Invocations int              `json:"runner_invocations"`
	Expected    []expectedGoTest `json:"expected,omitempty"`
	TestsRun    int              `json:"tests_run"`
	Tests       []observedGoTest `json:"tests"`
	Complete    bool             `json:"observations_complete"`
	Revision    string           `json:"tested_revision,omitempty"`
}
type selectedGoTest struct{ dir, file, name, ac string }

func selectedGoPlan(spec string, ids []string, annotations []coverage.AnnotationMatch, files map[string]string) ([]selectedGoTest, error) {
	var plan []selectedGoTest
	for _, ac := range ids {
		found := false
		for _, a := range annotations {
			if a.SpecID != spec || !slices.Contains(a.ACIDs, ac) {
				continue
			}
			found = true
			if !strings.HasSuffix(a.File, "_test.go") {
				return nil, fmt.Errorf("%s: unsupported runner for %s:%s", a.File, spec, ac)
			}
			names, err := checker.GoSubtests(a.File, files[a.File], spec, ac)
			if err != nil {
				return nil, err
			}
			for _, name := range names {
				p := selectedGoTest{filepath.Dir(a.File), filepath.Base(a.File), name, ac}
				if !slices.Contains(plan, p) {
					plan = append(plan, p)
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("no linked test for %s:%s", spec, ac)
		}
	}
	if len(plan) == 0 {
		return nil, fmt.Errorf("no linked tests selected")
	}
	return plan, nil
}

type activeGoPackage struct {
	Dir, ImportPath           string
	TestGoFiles, XTestGoFiles []string
	Module                    *struct{ Dir string }
}

func activePackage(ctx context.Context, workspace, dir string) (activeGoPackage, error) {
	var p activeGoPackage
	cmd := exec.CommandContext(ctx, "go", "list", "-mod=readonly", "-json=Dir,ImportPath,Module,TestGoFiles,XTestGoFiles", ".")
	cmd.Dir = filepath.Join(workspace, dir)
	data, err := cmd.Output()
	if err != nil {
		return p, fmt.Errorf("go list in %s: %w", dir, err)
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	if p.ImportPath == "" || p.Module == nil {
		return p, fmt.Errorf("%s has no Go module", dir)
	}
	rel, err := filepath.Rel(workspace, p.Module.Dir)
	if err != nil || (rel != "." && !filepath.IsLocal(rel)) {
		return p, fmt.Errorf("%s has a Go module outside the workspace", dir)
	}
	return p, nil
}

// A package's internal and external test packages can declare the same root.
// Go identifies tests by their runner name, so such a root cannot prove
// which file produced an observed event.
func (pkg activeGoPackage) testOwners() (map[string][]string, error) {
	owners := map[string][]string{}
	for _, name := range slices.Concat(pkg.TestGoFiles, pkg.XTestGoFiles) {
		path := filepath.Join(pkg.Dir, name)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("cannot identify Go tests in %s", path)
		}
		source, err := readBoundedAnnotationInput(path)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, source, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
				owners[fn.Name.Name] = append(owners[fn.Name.Name], name)
			}
		}
	}
	return owners, nil
}

// Validate every source file before launching the first test. Build-tagged
// alternatives can declare the same test name in different files.
func runSelectedGo(ctx context.Context, workspace, specID string, plan []selectedGoTest, execution *selectedExecution) (*coverage.ResultsFile, error) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	workspace, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	packages := map[string]activeGoPackage{}
	owners := map[string]map[string][]string{}
	for _, p := range plan {
		execution.Expected = append(execution.Expected, expectedGoTest{p.ac, filepath.ToSlash(filepath.Join(p.dir, p.file)), p.name})
	}
	for _, p := range plan {
		if _, ok := packages[p.dir]; !ok {
			pkg, err := activePackage(ctx, workspace, p.dir)
			if err != nil {
				return nil, err
			}
			packages[p.dir] = pkg
			owners[p.dir], err = pkg.testOwners()
			if err != nil {
				return nil, err
			}
		}
		root, _, _ := strings.Cut(p.name, "/")
		if !slices.Equal(owners[p.dir][root], []string{p.file}) {
			return nil, fmt.Errorf("%s does not uniquely declare the active Go test", filepath.Join(p.dir, p.file))
		}
	}
	before := cleanRevision(ctx, workspace)
	if before != "" {
		for _, pkg := range packages {
			if !pkg.revisionKnown(ctx) {
				before = ""
				break
			}
		}
	}
	results := &coverage.ResultsFile{}
	for _, p := range plan {
		pkg := packages[p.dir]
		err = runOneGoTest(ctx, pkg, p.name, execution)
		if err != nil {
			break
		}
		results.Results = append(results.Results, coverage.ResultEntry{SpecID: specID, ACID: p.ac, Status: "passed", Passed: true})
	}
	if before != "" && before == cleanRevision(ctx, workspace) {
		execution.Revision = before
	}
	return results, err
}

// Flags, active Go workspaces and local module replacements may select source
// outside the checkout. The invocation still reports its events without a SHA.
func (pkg activeGoPackage) revisionKnown(ctx context.Context) bool {
	cmd := exec.CommandContext(ctx, "go", "env", "-json", "GOFLAGS", "GOWORK")
	cmd.Dir = pkg.Dir
	data, err := cmd.Output()
	var env struct{ GOFLAGS, GOWORK string }
	if err != nil || json.Unmarshal(data, &env) != nil || env.GOFLAGS != "" || (env.GOWORK != "" && env.GOWORK != "off") {
		return false
	}
	cmd = exec.CommandContext(ctx, "go", "mod", "edit", "-json")
	cmd.Dir = pkg.Dir
	data, err = cmd.Output()
	var module struct {
		Replace []struct{ New struct{ Version string } }
	}
	if err != nil || json.Unmarshal(data, &module) != nil {
		return false
	}
	for _, r := range module.Replace {
		if r.New.Version == "" {
			return false
		}
	}
	return true
}
func cleanRevision(ctx context.Context, root string) string {
	status := exec.CommandContext(ctx, "git", "--no-optional-locks", "status", "--porcelain", "--untracked-files=normal", "--ignored", "--ignore-submodules=none")
	status.Dir = root
	changed, err := status.Output()
	if err != nil || len(changed) != 0 {
		return ""
	}
	revision := exec.CommandContext(ctx, "git", "rev-parse", "--verify", "HEAD")
	revision.Dir = root
	hash, err := revision.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(hash))
}

type goSyncEvent struct{ Action, Package, Test string }

func runOneGoTest(ctx context.Context, pkg activeGoPackage, name string, execution *selectedExecution) error {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "go", "test", "-mod=readonly", "-json", "-count=1", "-timeout=2m", "-run", strings.Join(parts, "/"), ".")
	cmd.Dir = pkg.Dir
	configureGoCancellation(cmd)
	cmd.WaitDelay = 2 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	stopRead := context.AfterFunc(runCtx, func() { _ = stdout.Close() })
	defer stopRead()
	execution.Invocations++
	reader := &io.LimitedReader{R: stdout, N: 32 << 20}
	dec := json.NewDecoder(reader)
	started := map[string]int{}
	matched := false
	packageOutcome := ""
	var eventErr error
	for {
		var e goSyncEvent
		err = dec.Decode(&e)
		if err == io.EOF {
			break
		}
		if err != nil || reader.N == 0 {
			eventErr = fmt.Errorf("Go event stream incomplete or over limit")
			break
		}
		if e.Package != pkg.ImportPath {
			continue
		}
		if e.Test == "" {
			if e.Action == "pass" || e.Action == "fail" || e.Action == "skip" {
				packageOutcome = e.Action
			}
			continue
		}
		switch e.Action {
		case "run":
			if _, seen := started[e.Test]; seen {
				eventErr = fmt.Errorf("duplicate Go test start for %s", e.Test)
				break
			}
			started[e.Test] = len(execution.Tests)
			execution.Tests = append(execution.Tests, observedGoTest{pkg.ImportPath, e.Test, "unknown", e.Test == name})
			execution.TestsRun++
		case "pass", "fail", "skip":
			if index, ok := started[e.Test]; ok {
				test := &execution.Tests[index]
				if test.Outcome != "unknown" {
					eventErr = fmt.Errorf("duplicate Go test outcome for %s", e.Test)
					break
				}
				test.Outcome = map[string]string{"pass": "passed", "fail": "failed", "skip": "skipped"}[e.Action]
				if test.Target && e.Action == "pass" {
					matched = true
				}
			}
		}
		if eventErr != nil {
			break
		}
	}
	if reader.N == 0 && eventErr == nil {
		eventErr = fmt.Errorf("Go event stream exceeded limit")
	}
	if eventErr != nil {
		cancel()
		_ = stdout.Close()
	}
	waitErr := cmd.Wait()
	for _, index := range started {
		if execution.Tests[index].Outcome == "unknown" {
			execution.Complete = false
		}
	}
	if eventErr != nil || packageOutcome == "" || ctx.Err() != nil {
		execution.Complete = false
	}
	if ctx.Err() != nil {
		return fmt.Errorf("Go runner interrupted: %w", ctx.Err())
	}
	if eventErr != nil {
		return eventErr
	}
	if !execution.Complete {
		return fmt.Errorf("Go runner interrupted or missing terminal events for %s", name)
	}
	if waitErr != nil {
		return fmt.Errorf("Go runner failed for %s: %w", name, waitErr)
	}
	if packageOutcome != "pass" {
		return fmt.Errorf("Go package did not pass for %s", name)
	}
	for _, i := range started {
		if execution.Tests[i].Outcome == "failed" {
			return fmt.Errorf("Go test failed: %s", execution.Tests[i].Name)
		}
	}
	if !matched {
		return fmt.Errorf("no matching observed pass for %s", name)
	}
	return nil
}
