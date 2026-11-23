// helpers_test.go builds the release-gate command and the Specter binary once,
// and runs them as subprocesses. Every test in this package is black-box: it
// observes exit codes, stdout lines and files, never the command's packages.
//
// The tests live in package main_test so that no helper name here can collide
// with a name the implementation declares in package main.
//
// C-09: the only entry point that runs `release-gate run` is runGate, and it
// refuses the real Specter project root. The real gate runs `go test ./...`,
// which runs these tests, so a gate run on the real project would recurse.
//
// @spec spec-release-gate
package main_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	gateBin         string // the release-gate command under test
	specterBin      string // the real Specter binary, built from ./cmd/specter
	toolDir         string // holds both binaries; removed after the run
	realProjectRoot string // the Specter project root (two levels up)
	realRepoRoot    string // the repository root (three levels up)
)

// gateTimeout bounds every subprocess, so a gate that recurses or hangs fails
// the test instead of stalling the suite.
const gateTimeout = 5 * time.Minute

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	var err error
	toolDir, err = os.MkdirTemp("", "release-gate-tools-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create tool dir: %v\n", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(toolDir) }()

	realProjectRoot, err = filepath.Abs(filepath.Join("..", ".."))
	if err == nil {
		realRepoRoot, err = filepath.Abs(filepath.Join("..", "..", ".."))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve roots: %v\n", err)
		return 1
	}

	gateBin = filepath.Join(toolDir, "release-gate")
	specterBin = filepath.Join(toolDir, "specter")
	for _, b := range []struct{ out, pkg string }{
		{gateBin, "."},
		{specterBin, "../specter"},
	} {
		// -buildvcs=false: history-free copies of the repository have no .git.
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", b.out, b.pkg)
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "go build %s: %v\n%s\n", b.pkg, err, out)
			return 1
		}
	}
	return m.Run()
}

// setupFatal and setupFatalf stop a test whose fixture or tooling could not be
// built. Their messages start with "setup:", so a setup failure is never read
// as red evidence: only a failure on an assertion about the gate's output is.
func setupFatal(t *testing.T, args ...any) {
	t.Helper()
	t.Fatal(append([]any{"setup:"}, args...)...)
}

func setupFatalf(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Fatalf("setup: "+format, args...)
}

// result is one finished subprocess.
type result struct {
	stdout string
	stderr string
	code   int
	lines  []string
	start  time.Time
}

func (r result) String() string {
	return fmt.Sprintf("exit %d\n--- stdout ---\n%s\n--- stderr ---\n%s", r.code, r.stdout, r.stderr)
}

func execute(t *testing.T, dir string, env []string, name string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), gateTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	start := time.Now()
	err := cmd.Run()
	code := 0
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	default:
		setupFatalf(t, "run %s %v: %v", name, args, err)
	}
	if ctx.Err() != nil {
		setupFatalf(t, "%s %v did not finish within %v", name, args, gateTimeout)
	}
	return result{
		stdout: stdout.String(),
		stderr: stderr.String(),
		code:   code,
		lines:  splitLines(stdout.String()),
		start:  start,
	}
}

// splitLines keeps leading whitespace: the interface fixes each fact as a
// whole line, so an indented line printed by a product command is not a fact.
func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		out = append(out, strings.TrimRight(l, "\r"))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

func sameDir(a, b string) bool {
	ea, err1 := filepath.EvalSymlinks(a)
	eb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ea == eb
}

// refuseRealProject is the C-09 guard every gate run passes through.
func refuseRealProject(root string) error {
	if sameDir(root, realProjectRoot) || isUnder(root, realProjectRoot) {
		return fmt.Errorf("refusing to run the gate on the real Specter project %s (C-09)", root)
	}
	return nil
}

// gateOpts adjusts one gate run.
type gateOpts struct {
	binary   string   // "" passes the real Specter binary
	omit     bool     // true omits --binary so the default applies
	omitRoot bool     // true omits --project-root and runs in root instead
	extraEnv []string // appended to the environment
	dir      string   // working directory; "" uses a fresh empty directory
}

// runGate runs `release-gate run --project-root root` on a fixture root.
func runGate(t *testing.T, root string, o gateOpts) result {
	t.Helper()
	dir := o.dir
	if o.omitRoot {
		dir = root
	}
	if dir == "" {
		dir = t.TempDir()
	}
	// The working directory is guarded too: it is the default project root.
	for _, d := range []string{root, dir} {
		if err := refuseRealProject(d); err != nil {
			setupFatal(t, err)
		}
	}
	args := []string{"run"}
	if !o.omitRoot {
		args = append(args, "--project-root", root)
	}
	if !o.omit {
		bin := o.binary
		if bin == "" {
			bin = specterBin
		}
		args = append(args, "--binary", bin)
	}
	var env []string
	if o.extraEnv != nil {
		env = append(os.Environ(), o.extraEnv...)
	}
	return execute(t, dir, env, gateBin, args...)
}

// runCallers runs `release-gate check-callers --repo-root root`.
func runCallers(t *testing.T, root string) result {
	t.Helper()
	return execute(t, t.TempDir(), nil, gateBin, "check-callers", "--repo-root", root)
}

// --- output facts -----------------------------------------------------------

func lastLine(r result) string {
	if len(r.lines) == 0 {
		return ""
	}
	return r.lines[len(r.lines)-1]
}

func hasLine(r result, want string) bool {
	for _, l := range r.lines {
		if l == want {
			return true
		}
	}
	return false
}

// withPrefix returns the remainder of every stdout line that starts with prefix.
func withPrefix(r result, prefix string) []string {
	var out []string
	for _, l := range r.lines {
		if strings.HasPrefix(l, prefix) {
			out = append(out, strings.TrimPrefix(l, prefix))
		}
	}
	return out
}

// stageOutcome returns "pass", "fail" or "" for one stage name, and fails the
// test when the stage is reported more than once.
func stageOutcome(t *testing.T, r result, name string) string {
	t.Helper()
	got := withPrefix(r, "stage: "+name+": ")
	if len(got) > 1 {
		t.Errorf("stage %q reported %d times, want once:\n%s", name, len(got), r)
	}
	if len(got) == 0 {
		return ""
	}
	switch {
	case got[0] == "pass":
		return "pass"
	case got[0] == "fail" || strings.HasPrefix(got[0], "fail: "):
		return "fail"
	}
	return "unrecognized: " + got[0]
}

func wantStage(t *testing.T, r result, name, want string) {
	t.Helper()
	if got := stageOutcome(t, r, name); got != want {
		t.Errorf("stage %q: got %q, want %q:\n%s", name, got, want, r)
	}
}

// wantGateFailed asserts the documented failure exit and verdict.
func wantGateFailed(t *testing.T, r result) {
	t.Helper()
	if r.code != 1 {
		t.Errorf("gate exit %d, want 1:\n%s", r.code, r)
	}
	if lastLine(r) != "release-gate: FAIL" {
		t.Errorf("last line %q, want %q:\n%s", lastLine(r), "release-gate: FAIL", r)
	}
}

// relTo normalizes a reported path to a slash path relative to root, so a
// report may name a file relative to the root or absolutely.
func relTo(root, p string) string {
	p = strings.TrimSpace(p)
	if filepath.IsAbs(p) {
		rr, err1 := filepath.EvalSymlinks(root)
		if err1 != nil {
			rr = root
		}
		pp := p
		if e, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
			pp = filepath.Join(e, filepath.Base(p))
		}
		if rel, err := filepath.Rel(rr, pp); err == nil {
			return filepath.ToSlash(rel)
		}
		if rel, err := filepath.Rel(root, p); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(filepath.Clean(p))
}

// pathsIn returns the reported paths of every line with prefix, normalized.
func pathsIn(r result, root, prefix string) []string {
	var out []string
	for _, p := range withPrefix(r, prefix) {
		out = append(out, relTo(root, p))
	}
	return out
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// fieldFailure is one parsed `field:` line.
type fieldFailure struct {
	file, specAC, field, kind string
}

func (f fieldFailure) String() string {
	return f.file + ": " + f.specAC + ": " + f.field + ": " + f.kind
}

func fieldFailures(t *testing.T, r result, root string) []fieldFailure {
	t.Helper()
	var out []fieldFailure
	for _, rest := range withPrefix(r, "field: ") {
		parts := strings.Split(rest, ": ")
		if len(parts) != 4 {
			t.Errorf("malformed field line %q", "field: "+rest)
			continue
		}
		out = append(out, fieldFailure{relTo(root, parts[0]), parts[1], parts[2], parts[3]})
	}
	return out
}

// discoveryFailure is one parsed `discovery:` line.
type discoveryFailure struct{ path, cause string }

func discoveryFailures(r result, root string) []discoveryFailure {
	var out []discoveryFailure
	for _, rest := range withPrefix(r, "discovery: ") {
		// Fixture paths contain no ": ", so the first one ends the path.
		j := strings.Index(rest, ": ")
		if j < 0 {
			out = append(out, discoveryFailure{relTo(root, rest), ""})
			continue
		}
		out = append(out, discoveryFailure{relTo(root, rest[:j]), strings.TrimSpace(rest[j+2:])})
	}
	return out
}

// runLines returns the argv of every `run:` line, split on single spaces.
func runLines(r result) [][]string {
	var out [][]string
	for _, rest := range withPrefix(r, "run: ") {
		out = append(out, strings.Split(rest, " "))
	}
	return out
}

func goRunArgv(r result) []string {
	for _, argv := range runLines(r) {
		if len(argv) >= 2 && argv[0] == "go" && argv[1] == "test" {
			return argv
		}
	}
	return nil
}

func npmRunArgv(r result) []string {
	for _, argv := range runLines(r) {
		if len(argv) >= 2 && argv[0] == "npm" && contains(argv[1:], "test") {
			return argv
		}
	}
	return nil
}

// --- files ------------------------------------------------------------------

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		setupFatal(t, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		setupFatal(t, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		setupFatalf(t, "read %s: %v", path, err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// makeUnreadable sets mode 0 and restores it before the temp dir is removed.
func makeUnreadable(t *testing.T, path string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("running as root: mode 0 does not make a path unreadable")
	}
	info, err := os.Stat(path)
	if err != nil {
		setupFatal(t, err)
	}
	mode := info.Mode().Perm()
	if err := os.Chmod(path, 0); err != nil {
		setupFatal(t, err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, mode) })
	if _, err := os.ReadFile(path); err == nil && !info.IsDir() {
		t.Skip("mode 0 did not make the file unreadable on this system")
	}
}

// --- product binary wrapper -------------------------------------------------

// staleMarker appears only in evidence seeded before a gate run. Seeded
// evidence that reaches ingest or coverage was not produced by this run.
const staleMarker = "spec-stale-evidence"

// wrapper writes an executable script that logs each product invocation, and
// whether ingest or coverage could see seeded evidence, then runs the real
// Specter binary. It returns the script path and the log path.
func wrapper(t *testing.T, scriptPath string) (string, string) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "invocations.log")
	script := "#!/bin/sh\n" +
		"log='" + logPath + "'\n" +
		"{\n" +
		"  printf 'cwd=%s argv=%s\\n' \"$(pwd -P)\" \"$*\"\n" +
		"  case \"$1\" in ingest|coverage)\n" +
		"    for f in .specter-results.json vscode-extension/junit.xml .specter-go-results.json; do\n" +
		"      if [ -f \"$f\" ] && grep -q '" + staleMarker + "' \"$f\"; then\n" +
		"        printf 'stale-seen=%s during %s\\n' \"$f\" \"$1\"\n" +
		"      fi\n" +
		"    done;;\n" +
		"  esac\n" +
		"} >> \"$log\"\n" +
		"exec '" + specterBin + "' \"$@\"\n"
	if err := os.MkdirAll(filepath.Dir(scriptPath), 0o755); err != nil {
		setupFatal(t, err)
	}
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		setupFatal(t, err)
	}
	return scriptPath, logPath
}

func readLog(t *testing.T, logPath string) []string {
	t.Helper()
	b, err := os.ReadFile(logPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		setupFatal(t, err)
	}
	return splitLines(string(b))
}
