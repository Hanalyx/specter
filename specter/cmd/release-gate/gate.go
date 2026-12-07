package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Hanalyx/specter/internal/releasegate"
)

// Paths the gate reads and writes, all relative to the project root. They are
// fixed by the command interface.
const (
	goReport    = ".specter-go-results.json"
	jestReport  = "vscode-extension/junit.xml"
	resultsFile = ".specter-results.json"
	jestDir     = "vscode-extension"
)

// Stage names, in the order the gate runs and reports them.
const (
	stageFields   = "field check"
	stageConcrete = "check --concrete --strict"
	stageGo       = "go test"
	stageJest     = "jest"
	stageIngest   = "ingest"
	stageCoverage = "coverage --strict"
)

var stageOrder = []string{stageFields, stageConcrete, stageGo, stageJest, stageIngest, stageCoverage}

// stderrTail is how many trailing stderr lines a failed runner repeats on
// stdout. The full stream is passed through to the gate's stderr live.
const stderrTail = 20

// gate holds one run's state. Every stage records its own outcome, and the
// verdict is taken only after all of them ran (C-05).
type gate struct {
	root   string // resolved, so containment compares like with like
	binary string
	out    io.Writer
	errw   io.Writer
	start  time.Time

	causes map[string][]string

	// C-09 boundary state. blocked is set by the first boundary failure and
	// stops every later child command. reported keeps one boundary line per
	// path. exempt holds the candidate binary's path when it lies under the
	// root, since C-09 places the binary outside the boundary. started is set
	// once a child command has run.
	blocked  bool
	reported map[string]bool
	exempt   map[string]bool
	started  bool
}

func (g *gate) fail(stage, cause string) {
	g.causes[stage] = append(g.causes[stage], cause)
}

func (g *gate) printf(format string, args ...any) {
	fmt.Fprintf(g.out, format+"\n", args...)
}

// boundary prints one `boundary: <path>: <cause>` line per path and blocks
// every child command not yet started.
func (g *gate) boundary(rel, cause string) {
	g.blocked = true
	if g.reported[rel] {
		return
	}
	g.reported[rel] = true
	g.printf("boundary: %s: %s", rel, cause)
}

// Operating limit, accepted as part of the gate's contract: the boundary
// check proves what the tree held when each child command was
// launched. The gate assumes a stable release checkout. A concurrent writer
// that changes the tree between a check and the child's use of a path is not
// detected, and no OS-level confinement is applied to the child.
//
// scan applies the Boundary section's checks: the walk of the whole project
// root, and the rule against a manifest the product would load from a parent
// directory.
func (g *gate) scan() {
	for _, f := range append(scanBoundary(g.root, g.exempt), parentManifest(g.root)...) {
		g.boundary(f.rel, f.cause)
	}
}

// clear repeats the boundary check and reports whether a child command may
// start. It runs before every child command, because an earlier child may
// have created a link. Once a check fails, the run stays blocked.
func (g *gate) clear() bool {
	if !g.blocked {
		g.scan()
	}
	return !g.blocked
}

// mayStart is called at the start of every stage that starts a child
// command, before its first one. A stage blocked there never started
// anything, so it is reported as `not run: boundary` and nothing else,
// whatever was recorded for it before. Later child commands within the same
// stage call clear again.
func (g *gate) mayStart(stage string) bool {
	if !g.clear() {
		g.causes[stage] = []string{"not run: boundary"}
		return false
	}
	g.started = true
	return true
}

// inside resolves rel under the project root (C-09). On a violation it prints
// the boundary line and reports false, and the caller leaves the path alone.
// Before any child has started, the block alone fails the later stages; once
// one has, the owning stage also records the cause.
func (g *gate) inside(rel, stage string) (string, bool) {
	p, err := containedPath(g.root, rel)
	if err != nil {
		g.boundary(rel, boundaryCause(err))
		if g.started {
			g.fail(stage, rel+" "+boundaryCause(err))
		}
		return "", false
	}
	return p, true
}

// runner is one test runner's evidence after it ran.
type runner struct {
	stage    string
	report   string
	kind     string
	exitCode int
	started  bool
	valid    bool
	path     string // the report's contained path, once it is valid
}

// runGate is `release-gate run`. root must be resolved. It returns the
// process exit code.
func runGate(root, binary string, stdout, stderr io.Writer) int {
	g := &gate{
		root:     root,
		binary:   binary,
		out:      stdout,
		errw:     stderr,
		causes:   map[string][]string{},
		reported: map[string]bool{},
		exempt:   map[string]bool{},
	}
	if rel, err := filepath.Rel(root, binary); err == nil && releasegate.Inside(root, binary) {
		g.exempt[filepath.ToSlash(rel)] = true
	}
	// The newness test compares a report's mtime with this instant. It is
	// truncated to the second so that a filesystem with coarse timestamps
	// does not make a report this run wrote look older than the run.
	g.start = time.Now().Truncate(time.Second)

	g.printf("project root: %s", root)
	g.printf("binary: %s", binary)

	// C-09, the interface's Boundary section: before anything else, every
	// path a child command could read or write is checked. A failure here
	// blocks every child command for the whole run.
	g.scan()

	// C-04: no evidence from an earlier run survives into this one. Every
	// path the gate will read is removed before any runner starts, but only
	// once it is known to resolve inside the project root (C-09).
	g.removeStale(goReport, stageGo)
	g.removeStale(jestReport, stageJest)
	g.removeStale(resultsFile, stageIngest)

	lm := loadManifest(root)
	if !lm.present {
		g.printf("manifest: no %s at the project root; Specter defaults apply", manifestFile)
	}

	fc := g.fieldStage(lm)
	g.concreteStage()

	goRun := g.goStage()
	jestRun := g.jestStage()

	ingestOK := g.ingestStage(goRun, jestRun)
	if ingestOK {
		g.recordedFailures(goRun)
		g.recordedFailures(jestRun)
	}
	g.coverageStage(ingestOK, lm, fc)

	pass := true
	for _, name := range stageOrder {
		if causes := g.causes[name]; len(causes) > 0 {
			pass = false
			g.printf("stage: %s: fail: %s", name, strings.Join(causes, "; "))
		} else {
			g.printf("stage: %s: pass", name)
		}
	}
	if pass {
		g.printf("release-gate: PASS")
		return 0
	}
	g.printf("release-gate: FAIL")
	return 1
}

// removeStale deletes one evidence path. A path that resolves outside the
// root, or that cannot be removed, fails the stage that would read it.
func (g *gate) removeStale(rel, stage string) {
	p, ok := g.inside(rel, stage)
	if !ok {
		return
	}
	err := os.Remove(p)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return
	}
	g.printf("stale evidence: %s: cannot remove: %s", rel, causeOf(err))
	g.fail(stage, fmt.Sprintf("cannot remove stale %s", rel))
}

// fieldStage is C-01 and C-02.
func (g *gate) fieldStage(lm loadedManifest) *fieldCheck {
	fc := runFieldCheck(g.root, lm)
	for _, f := range fc.files {
		g.printf("spec: %s", f)
	}
	for _, d := range fc.discovery {
		g.printf("discovery: %s: %s", d.path, d.cause)
	}
	for _, f := range fc.fields {
		g.printf("field: %s: %s/%s: %s: %s", f.File, f.SpecID, f.ACID, f.Field, f.Kind)
	}
	g.printf("field check: %d spec file(s), %d discovery failure(s), %d field failure(s)",
		len(fc.files), len(fc.discovery), len(fc.fields))
	if len(fc.discovery) > 0 {
		g.fail(stageFields, fmt.Sprintf("%d discovery failure(s)", len(fc.discovery)))
	}
	if len(fc.fields) > 0 {
		g.fail(stageFields, fmt.Sprintf("%d field failure(s)", len(fc.fields)))
	}
	return fc
}

// binaryProblem reports why the candidate binary cannot run, or "". The
// binary is outside C-09's boundary: it is the candidate under test.
func (g *gate) binaryProblem() string {
	info, err := os.Stat(g.binary)
	if err != nil {
		return fmt.Sprintf("candidate binary %s: %s", g.binary, causeOf(err))
	}
	if info.IsDir() || info.Mode().Perm()&0o111 == 0 {
		return fmt.Sprintf("candidate binary %s is not an executable file", g.binary)
	}
	return ""
}

// product runs the candidate binary in the project root. Its stdout goes to
// the gate's stderr unless capture is given, so the gate's stdout carries
// only the gate's own lines.
func (g *gate) product(capture io.Writer, args ...string) (int, error) {
	g.printf("exec: %s %s", g.binary, strings.Join(args, " "))
	cmd := exec.Command(g.binary, args...)
	cmd.Dir = g.root
	if capture != nil {
		cmd.Stdout = capture
	} else {
		cmd.Stdout = g.errw
	}
	cmd.Stderr = g.errw
	return exitCode(cmd.Run())
}

// concreteStage is C-03.
func (g *gate) concreteStage() {
	if !g.mayStart(stageConcrete) {
		return
	}
	if p := g.binaryProblem(); p != "" {
		g.fail(stageConcrete, p)
		return
	}
	code, err := g.product(nil, "check", "--concrete", "--strict")
	if err != nil {
		g.fail(stageConcrete, "could not run: "+err.Error())
		return
	}
	if code != 0 {
		g.fail(stageConcrete, fmt.Sprintf("exit code %d", code))
	}
}

// goStage runs the Go suite. The flags are C-04's: -count=1 so a cached
// result is never replayed, -json so ingest has an event stream. The gate
// writes the runner's stdout to the report itself, at a path it has checked
// is inside the root; when it is not, the runner does not start.
func (g *gate) goStage() *runner {
	r := &runner{stage: stageGo, report: goReport, kind: releasegate.ReportGoTest}
	if !g.mayStart(stageGo) {
		return r
	}
	argv := []string{"go", "test", "-count=1", "-json", "./..."}
	g.printf("run: %s", strings.Join(argv, " "))

	path, ok := g.inside(goReport, stageGo)
	if !ok {
		g.printf("exit: %s: not started", r.stage)
		g.printf("missing report: %s", goReport)
		return r
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		g.fail(stageGo, "cannot create report: "+causeOf(err))
		g.validateReport(r)
		return r
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = g.root
	cmd.Stdout = f
	g.runRunner(r, cmd)
	if cerr := f.Close(); cerr != nil {
		g.fail(stageGo, "cannot write report: "+cerr.Error())
	}
	g.validateReport(r)
	return r
}

// jestStage runs the extension suite through its own `npm test`, which runs
// jest with the jest-junit reporter that writes junit.xml. The extension
// directory and the report path must both resolve inside the root before npm
// starts.
func (g *gate) jestStage() *runner {
	r := &runner{stage: stageJest, report: jestReport, kind: releasegate.ReportJUnit}
	if !g.mayStart(stageJest) {
		return r
	}
	argv := []string{"npm", "test"}
	g.printf("run: %s", strings.Join(argv, " "))

	dir, okDir := g.inside(jestDir, stageJest)
	_, okReport := g.inside(jestReport, stageJest)
	if !okDir || !okReport {
		g.printf("exit: %s: not started", r.stage)
		g.printf("missing report: %s", jestReport)
		return r
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout = g.errw
	g.runRunner(r, cmd)
	g.validateReport(r)
	return r
}

// runRunner starts one runner, passes its stderr through, and records the
// exit code and the stderr tail (C-04).
func (g *gate) runRunner(r *runner, cmd *exec.Cmd) {
	var tail bytes.Buffer
	cmd.Stderr = io.MultiWriter(g.errw, &tail)
	code, err := exitCode(cmd.Run())
	if err != nil {
		g.printf("exit: %s: did not run: %s", r.stage, err.Error())
		g.fail(r.stage, "runner did not start: "+err.Error())
		r.exitCode = -1
		return
	}
	r.started = true
	r.exitCode = code
	g.printf("exit: %s: %d", r.stage, code)
	if code != 0 {
		for _, line := range lastLines(tail.String(), stderrTail) {
			g.printf("stderr: %s: %s", r.stage, line)
		}
		g.fail(r.stage, fmt.Sprintf("exit code %d", code))
	}
}

// validateReport applies C-04 to a runner's report: it resolves inside the
// root, exists, is a regular file this run wrote, is non-empty and can be
// read. Containment is checked again because the runner ran in between.
func (g *gate) validateReport(r *runner) {
	path, problem := g.reportProblem(r.report)
	if problem == "" {
		r.valid = true
		r.path = path
		return
	}
	g.printf("missing report: %s", r.report)
	g.printf("report: %s: %s", r.report, problem)
	g.fail(r.stage, fmt.Sprintf("report %s %s", r.report, problem))
}

func (g *gate) reportProblem(rel string) (string, string) {
	path, err := containedPath(g.root, rel)
	if err != nil {
		g.boundary(rel, boundaryCause(err))
		return "", "is not inside the project root: " + boundaryCause(err)
	}
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "was not written"
	}
	if err != nil {
		return "", "cannot be read: " + causeOf(err)
	}
	if !info.Mode().IsRegular() {
		return "", "is not a regular file"
	}
	if info.Size() == 0 {
		return "", "is empty"
	}
	if info.ModTime().Before(g.start) {
		return "", "was not written by this run"
	}
	f, err := os.Open(path)
	if err != nil {
		return "", "cannot be read: " + causeOf(err)
	}
	defer f.Close()
	if _, err := f.Read(make([]byte, 1)); err != nil {
		return "", "cannot be read: " + err.Error()
	}
	return path, ""
}

// ingestStage feeds this run's valid reports, and nothing else, to ingest. A
// runner that failed still has its report ingested so the failure shows in
// the results (C-05). It reports whether a new results file exists.
func (g *gate) ingestStage(runs ...*runner) bool {
	if !g.mayStart(stageIngest) {
		return false
	}
	if p := g.binaryProblem(); p != "" {
		g.fail(stageIngest, p)
		return false
	}
	resultsPath, ok := g.inside(resultsFile, stageIngest)
	if !ok {
		return false
	}
	args := []string{"ingest"}
	for _, r := range runs {
		if !r.valid {
			continue
		}
		switch r.kind {
		case releasegate.ReportGoTest:
			args = append(args, "--go-test", r.report)
		case releasegate.ReportJUnit:
			args = append(args, "--junit", r.report)
		}
	}
	if len(args) == 1 {
		g.fail(stageIngest, "not run: no valid runner report")
		return false
	}
	args = append(args, "--output", resultsFile)

	code, err := g.product(nil, args...)
	if err != nil {
		g.fail(stageIngest, "could not run: "+err.Error())
		return false
	}
	if code != 0 {
		g.fail(stageIngest, fmt.Sprintf("exit code %d", code))
		// A results file a failed ingest left behind is not evidence. It is
		// removed only if it still resolves inside the root.
		if p, err := containedPath(g.root, resultsFile); err == nil && p == resultsPath {
			if rmErr := os.Remove(p); rmErr == nil {
				g.printf("removed %s left by the failed ingest", resultsFile)
			}
		}
		return false
	}
	if _, problem := g.reportProblem(resultsFile); problem != "" {
		g.printf("missing report: %s", resultsFile)
		g.printf("report: %s: %s", resultsFile, problem)
		g.fail(stageIngest, fmt.Sprintf("results file %s %s", resultsFile, problem))
		return false
	}
	return true
}

// recordedFailures prints `runner failure recorded:` only when all three of
// the interface's conditions hold: the runner failed, ingest succeeded (the
// caller's check), and this run's results file holds a failed entry for a
// (spec, AC) pair the runner's own report marks failed.
func (g *gate) recordedFailures(r *runner) {
	if !r.started || r.exitCode == 0 || !r.valid {
		return
	}
	report, err := os.ReadFile(r.path)
	if err != nil {
		return
	}
	resultsPath, problem := g.reportProblem(resultsFile)
	if problem != "" {
		return
	}
	results, err := os.ReadFile(resultsPath)
	if err != nil {
		return
	}
	if releasegate.FailureRecorded(r.kind, report, results) {
		g.printf("runner failure recorded: %s", r.report)
	}
}

// coverageStage is C-05's last stage and C-06's report. The verdict comes
// from `coverage --strict`; the uncovered list comes from the product's own
// JSON report of the same inputs, accepted only when it measures exactly the
// specs this run enumerated; mode and permissive come from the product's
// manifest loader.
func (g *gate) coverageStage(ingestOK bool, lm loadedManifest, fc *fieldCheck) {
	unavailable := func(cause string) {
		g.fail(stageCoverage, "coverage report unavailable")
		g.printf("coverage: unavailable: %s", cause)
	}
	if !g.mayStart(stageCoverage) {
		g.printf("coverage: unavailable: not run: boundary")
		return
	}
	if !ingestOK {
		g.fail(stageCoverage, "not run: ingest did not produce a results file this run")
		g.printf("coverage: unavailable: ingest did not produce a results file this run")
		return
	}
	if p := g.binaryProblem(); p != "" {
		g.fail(stageCoverage, p)
		g.printf("coverage: unavailable: %s", p)
		return
	}
	if _, problem := g.reportProblem(resultsFile); problem != "" {
		g.fail(stageCoverage, "results file "+problem)
		g.printf("coverage: unavailable: results file %s", problem)
		return
	}

	textCode, err := g.product(nil, "coverage", "--strict")
	if err != nil {
		g.fail(stageCoverage, "could not run: "+err.Error())
		g.printf("coverage: unavailable: coverage could not run: %s", err.Error())
		return
	}
	if textCode != 0 {
		g.fail(stageCoverage, fmt.Sprintf("exit code %d", textCode))
	}

	// The JSON call is a second child command, so it has its own check. A
	// block here means the run has no report to read, so coverage is
	// unavailable and the stage fails, whatever the text call returned.
	if !g.clear() {
		g.fail(stageCoverage, "coverage report not run: boundary")
		g.printf("coverage: unavailable: not run: boundary")
		return
	}
	var doc bytes.Buffer
	jsonCode, err := g.product(&doc, "coverage", "--strict", "--json")
	if err != nil {
		unavailable("coverage report could not run: " + err.Error())
		return
	}
	if (jsonCode == 0) != (textCode == 0) {
		g.fail(stageCoverage, fmt.Sprintf("coverage --strict exited %d but its JSON run exited %d", textCode, jsonCode))
	}
	uncovered, cause := releasegate.ValidateCoverage(doc.Bytes(), fc.specs)
	if cause != "" {
		unavailable(cause)
		return
	}

	g.printf("coverage: complete")
	g.printf("mode: %s", resolvedMode(lm))
	g.printf("permissive: %t", permissive(lm))
	for _, id := range uncovered {
		g.printf("uncovered: %s", id)
	}
	if len(uncovered) == 0 {
		g.printf("all ACs covered")
	}
}

// resolvedMode is the strictness `coverage --strict` runs at. The product
// resolves it in cmd/specter/main.go as GoverningStrictness(), no flag
// override, and `threshold` for an empty value.
func resolvedMode(lm loadedManifest) string {
	mode := lm.m.GoverningStrictness()
	if mode == "" {
		mode = "threshold"
	}
	return mode
}

func permissive(lm loadedManifest) bool {
	a := lm.m.Settings.Annotation
	return a != nil && a.Permissive
}

// exitCode turns a Run error into an exit code. A process that started and
// exited non-zero returns its code and a nil error; a process that could not
// start returns the start error.
func exitCode(err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			return code, nil
		}
		// Killed by a signal: no exit code, and certainly not a pass.
		return 128, nil
	}
	return -1, err
}

func lastLines(s string, n int) []string {
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, strings.TrimRight(l, "\r"))
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
