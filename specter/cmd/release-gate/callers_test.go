// callers_test.go covers `release-gate check-callers`, the structural guard
// over the release callers (C-07) and the pre-release job setup (C-08).
//
// Each case builds a fixture repository root holding
// .github/workflows/ci.yml, .github/workflows/pre-release-test.yml and
// specter/Makefile. Accepted forms come from testdata/callers and from copies
// of the real files; each mutation is applied to the YAML node tree (or, for
// a commented-out step and for the Makefile, to the text), and every mutation
// checks that it changed what it meant to change before the guard runs.
//
// The real-file checks fail until the callers are edited into the accepted
// form; that is the intended state between the test and implementation stages.
//
// @spec spec-release-gate
package main_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	ciPath       = ".github/workflows/ci.yml"
	prePath      = ".github/workflows/pre-release-test.yml"
	makefilePath = "specter/Makefile"
)

func testdata(t *testing.T, rel string) string {
	t.Helper()
	return readFile(t, filepath.Join("testdata", filepath.FromSlash(rel)))
}

// callerFiles is the content of the three caller files of one repository root.
type callerFiles map[string]string

func fixtureCallers(t *testing.T) callerFiles {
	t.Helper()
	return callerFiles{
		ciPath:       testdata(t, "callers/ci.yml"),
		prePath:      testdata(t, "callers/pre-release-test.yml"),
		makefilePath: testdata(t, "callers/Makefile"),
	}
}

func realCallers(t *testing.T) callerFiles {
	t.Helper()
	files := callerFiles{}
	for _, rel := range []string{ciPath, prePath, makefilePath} {
		files[rel] = readFile(t, filepath.Join(realRepoRoot, filepath.FromSlash(rel)))
	}
	return files
}

func (c callerFiles) with(rel, content string) callerFiles {
	out := callerFiles{}
	for k, v := range c {
		out[k] = v
	}
	out[rel] = content
	return out
}

func (c callerFiles) root(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range c {
		writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
	}
	return root
}

func callerViolations(r result, root string) map[string][]string {
	out := map[string][]string{}
	for _, rest := range withPrefix(r, "caller: ") {
		file, reason := rest, ""
		if i := strings.Index(rest, ": "); i >= 0 {
			file, reason = rest[:i], rest[i+2:]
		}
		rel := relTo(root, file)
		out[rel] = append(out[rel], reason)
	}
	return out
}

func wantCallersPass(t *testing.T, r result) {
	t.Helper()
	if r.code != 0 || lastLine(r) != "check-callers: PASS" || len(withPrefix(r, "caller: ")) != 0 {
		t.Errorf("want exit 0, no `caller:` lines and last line `check-callers: PASS`:\n%s", r)
	}
}

// wantCallersFail requires a violation naming file, and none naming the other
// caller files, which are in the accepted form.
func wantCallersFail(t *testing.T, r result, root, file string) {
	t.Helper()
	if r.code != 1 {
		t.Errorf("guard exit %d, want 1:\n%s", r.code, r)
	}
	if lastLine(r) != "check-callers: FAIL" {
		t.Errorf("last line %q, want %q:\n%s", lastLine(r), "check-callers: FAIL", r)
	}
	v := callerViolations(r, root)
	if len(v[file]) == 0 {
		t.Errorf("no `caller: %s: <reason>` line:\n%s", file, r)
	}
	for f := range v {
		if f != file {
			t.Errorf("unmutated %s reported as a violation:\n%s", f, r)
		}
	}
}

// --- YAML node helpers ------------------------------------------------------

func parseYAML(t *testing.T, text string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		setupFatalf(t, "parse workflow: %v", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		setupFatal(t, "workflow is not a YAML mapping document")
	}
	return &doc
}

func encodeYAML(t *testing.T, doc *yaml.Node) string {
	t.Helper()
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		setupFatalf(t, "encode workflow: %v", err)
	}
	_ = enc.Close()
	return b.String()
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func setKey(m *yaml.Node, key string, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
}

func deleteKey(m *yaml.Node, key string) bool {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return true
		}
	}
	return false
}

func boolNode(v bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v)}
}

func strNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}

func snippet(t *testing.T, text string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		setupFatal(t, err)
	}
	return doc.Content[0]
}

// gateLocation is the one step whose run is exactly `make release-gate`.
type gateLocation struct {
	jobs    *yaml.Node
	jobName string
	job     *yaml.Node
	steps   *yaml.Node
	index   int
}

func (g gateLocation) step() *yaml.Node { return g.steps.Content[g.index] }

func gateSteps(doc *yaml.Node) []gateLocation {
	jobs := mapValue(doc.Content[0], "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil
	}
	var out []gateLocation
	for i := 0; i+1 < len(jobs.Content); i += 2 {
		job := jobs.Content[i+1]
		steps := mapValue(job, "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for j, st := range steps.Content {
			if run := mapValue(st, "run"); run != nil && strings.TrimSpace(run.Value) == "make release-gate" {
				out = append(out, gateLocation{jobs, jobs.Content[i].Value, job, steps, j})
			}
		}
	}
	return out
}

func findGate(t *testing.T, doc *yaml.Node) gateLocation {
	t.Helper()
	g := gateSteps(doc)
	if len(g) != 1 {
		setupFatalf(t, "want exactly one step with run `make release-gate`, found %d", len(g))
	}
	return g[0]
}

func needsOf(job *yaml.Node) []string {
	n := mapValue(job, "needs")
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode {
		return []string{n.Value}
	}
	var out []string
	for _, c := range n.Content {
		out = append(out, c.Value)
	}
	return out
}

func maxLine(n *yaml.Node) int {
	m := n.Line
	for _, c := range n.Content {
		if l := maxLine(c); l > m {
			m = l
		}
	}
	return m
}

// --- workflow mutations -----------------------------------------------------

type mutation struct {
	name  string
	apply func(t *testing.T, text string) string
}

// nodeMutation edits the parsed tree and re-encodes it. It fails the test when
// the edit changed nothing.
func nodeMutation(name string, edit func(t *testing.T, doc *yaml.Node)) mutation {
	return mutation{name, func(t *testing.T, text string) string {
		t.Helper()
		before := encodeYAML(t, parseYAML(t, text))
		doc := parseYAML(t, text)
		edit(t, doc)
		after := encodeYAML(t, doc)
		if after == before {
			setupFatalf(t, "mutation %s did not change the workflow", name)
		}
		return after
	}}
}

// commentOutGate comments out the gate step's lines in the original text.
func commentOutGate(t *testing.T, text string) string {
	t.Helper()
	g := findGate(t, parseYAML(t, text))
	start, end := g.step().Line, maxLine(g.step())
	lines := strings.Split(text, "\n")
	for i := start - 1; i <= end-1 && i < len(lines); i++ {
		trimmed := strings.TrimLeft(lines[i], " ")
		indent := lines[i][:len(lines[i])-len(trimmed)]
		lines[i] = indent + "# " + trimmed
	}
	out := strings.Join(lines, "\n")
	if n := len(gateSteps(parseYAML(t, out))); n != 0 {
		setupFatalf(t, "commenting out the gate step left %d gate steps", n)
	}
	return out
}

// realGateHasNoNeeds reports the real workflow's gate job name and whether
// that job has no needs. It never fails the test. When the real workflow
// cannot be read or parsed, or does not hold exactly one gate step, it
// reports false, so every real-copy subtest is created and reports its own
// setup failure.
func realGateHasNoNeeds(wf string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(realRepoRoot, filepath.FromSlash(wf)))
	if err != nil {
		return "", false
	}
	var doc yaml.Node
	if yaml.Unmarshal(b, &doc) != nil || doc.Kind != yaml.DocumentNode ||
		len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return "", false
	}
	g := gateSteps(&doc)
	if len(g) != 1 {
		return "", false
	}
	return g[0].jobName, len(needsOf(g[0].job)) == 0
}

// gateMutations returns the ten listed mutations. realCopy selects how a
// gate job with no needs is handled: for a copy of a real workflow the
// caller omits the needed-job mutation before creating it, and the skip
// below is only a backstop, so it is never counted as a passed mutation;
// for a fixture it is a setup failure, because the fixture matrix must
// exercise all 20 mutations.
func gateMutations(realCopy bool) []mutation {
	setRun := func(name, suffix string) mutation {
		return nodeMutation(name, func(t *testing.T, doc *yaml.Node) {
			g := findGate(t, doc)
			setKey(g.step(), "run", strNode("make release-gate"+suffix))
		})
	}
	return []mutation{
		nodeMutation("step_removed", func(t *testing.T, doc *yaml.Node) {
			g := findGate(t, doc)
			g.steps.Content = append(g.steps.Content[:g.index], g.steps.Content[g.index+1:]...)
		}),
		{"step_commented", commentOutGate},
		nodeMutation("step_if_false", func(t *testing.T, doc *yaml.Node) {
			setKey(findGate(t, doc).step(), "if", boolNode(false))
		}),
		nodeMutation("job_if_false", func(t *testing.T, doc *yaml.Node) {
			setKey(findGate(t, doc).job, "if", boolNode(false))
		}),
		nodeMutation("needed_job_if_false", func(t *testing.T, doc *yaml.Node) {
			g := findGate(t, doc)
			needs := needsOf(g.job)
			if len(needs) == 0 {
				if realCopy {
					t.Skipf("inapplicable, not a passed mutation: the real gate job %s has no needs", g.jobName)
				}
				setupFatalf(t, "fixture gate job %s has no needs; the needed-job mutation must apply", g.jobName)
			}
			needed := mapValue(g.jobs, needs[0])
			if needed == nil {
				setupFatalf(t, "the gate job needs %s, which is not a job", needs[0])
			}
			setKey(needed, "if", boolNode(false))
		}),
		nodeMutation("step_continue_on_error", func(t *testing.T, doc *yaml.Node) {
			setKey(findGate(t, doc).step(), "continue-on-error", boolNode(true))
		}),
		nodeMutation("job_continue_on_error", func(t *testing.T, doc *yaml.Node) {
			setKey(findGate(t, doc).job, "continue-on-error", boolNode(true))
		}),
		setRun("or_true", " || true"),
		setRun("or_colon", " || :"),
		setRun("semicolon_true", "; true"),
	}
}

// @ac AC-18
func TestCallers_WorkflowsCallTheGateInTheAcceptedFormOnly(t *testing.T) {
	t.Run("spec-release-gate/AC-18/real-repository-passes", func(t *testing.T) {
		t.Parallel()
		wantCallersPass(t, runCallers(t, realRepoRoot))
	})
	t.Run("spec-release-gate/AC-18/fixture-accepted-form-passes", func(t *testing.T) {
		t.Parallel()
		files := fixtureCallers(t)
		wantCallersPass(t, runCallers(t, files.root(t)))
		reencoded := files.
			with(ciPath, encodeYAML(t, parseYAML(t, files[ciPath]))).
			with(prePath, encodeYAML(t, parseYAML(t, files[prePath])))
		wantCallersPass(t, runCallers(t, reencoded.root(t)))
	})
	t.Run("spec-release-gate/AC-18/real-copies-pass", func(t *testing.T) {
		t.Parallel()
		files := realCallers(t)
		wantCallersPass(t, runCallers(t, files.root(t)))
		reencoded := files.
			with(ciPath, encodeYAML(t, parseYAML(t, files[ciPath]))).
			with(prePath, encodeYAML(t, parseYAML(t, files[prePath])))
		wantCallersPass(t, runCallers(t, reencoded.root(t)))
	})

	// The 20 cases of the criterion: ten mutations of each workflow fixture.
	for _, wf := range []string{ciPath, prePath} {
		for _, m := range gateMutations(false) {
			t.Run("spec-release-gate/AC-18/fixture/"+filepath.Base(wf)+"/"+m.name, func(t *testing.T) {
				t.Parallel()
				files := fixtureCallers(t)
				root := files.with(wf, m.apply(t, files[wf])).root(t)
				wantCallersFail(t, runCallers(t, root), root, wf)
			})
		}
	}

	// The same mutations of copies of the real workflows. A needed-job
	// mutation of a real gate job with no needs is inapplicable. It is not
	// created as a subtest, so it is neither a pass nor a skip under AC-18;
	// ingest records a skipped subtest as a skipped AC, which would leave
	// AC-18 uncovered. The omission is logged on this test instead.
	for _, wf := range []string{ciPath, prePath} {
		jobName, noNeeds := realGateHasNoNeeds(wf)
		for _, m := range gateMutations(true) {
			if m.name == "needed_job_if_false" && noNeeds {
				t.Logf("spec-release-gate/AC-18/real-copy/%s/%s: inapplicable, not run and not counted: the real gate job %s has no needs",
					filepath.Base(wf), m.name, jobName)
				continue
			}
			t.Run("spec-release-gate/AC-18/real-copy/"+filepath.Base(wf)+"/"+m.name, func(t *testing.T) {
				t.Parallel()
				files := realCallers(t)
				root := files.with(wf, m.apply(t, files[wf])).root(t)
				wantCallersFail(t, runCallers(t, root), root, wf)
			})
		}
	}

	// C-07 clauses beyond the listed mutations.
	t.Run("spec-release-gate/AC-18/fixture/ci.yml/transitive_needed_job_if_false", func(t *testing.T) {
		t.Parallel()
		files := fixtureCallers(t)
		m := nodeMutation("transitive", func(t *testing.T, doc *yaml.Node) {
			g := findGate(t, doc)
			direct := mapValue(g.jobs, needsOf(g.job)[0])
			second := needsOf(direct)
			if len(second) == 0 {
				setupFatal(t, "fixture the needed job has no needs of its own")
			}
			setKey(mapValue(g.jobs, second[0]), "if", boolNode(false))
		})
		root := files.with(ciPath, m.apply(t, files[ciPath])).root(t)
		wantCallersFail(t, runCallers(t, root), root, ciPath)
	})
	for _, wf := range []string{ciPath, prePath} {
		t.Run("spec-release-gate/AC-18/fixture/"+filepath.Base(wf)+"/working_directory_not_specter", func(t *testing.T) {
			t.Parallel()
			files := fixtureCallers(t)
			m := nodeMutation("wd", func(t *testing.T, doc *yaml.Node) {
				setKey(findGate(t, doc).step(), "working-directory", strNode("."))
			})
			root := files.with(wf, m.apply(t, files[wf])).root(t)
			wantCallersFail(t, runCallers(t, root), root, wf)
		})
	}
	t.Run("spec-release-gate/AC-18/fixture/ci.yml/step_working_directory_specter_passes", func(t *testing.T) {
		t.Parallel()
		files := fixtureCallers(t)
		m := nodeMutation("step-wd", func(t *testing.T, doc *yaml.Node) {
			if !deleteKey(doc.Content[0], "defaults") {
				setupFatal(t, "fixture no workflow defaults to remove")
			}
			setKey(findGate(t, doc).step(), "working-directory", strNode("specter"))
		})
		wantCallersPass(t, runCallers(t, files.with(ciPath, m.apply(t, files[ciPath])).root(t)))
	})
}

// --- pre-release job setup (C-08) -------------------------------------------

func removeGateJobStep(what string, match func(step *yaml.Node) bool) func(t *testing.T, doc *yaml.Node) {
	return func(t *testing.T, doc *yaml.Node) {
		t.Helper()
		g := findGate(t, doc)
		for i, st := range g.steps.Content {
			if match(st) {
				g.steps.Content = append(g.steps.Content[:i], g.steps.Content[i+1:]...)
				return
			}
		}
		setupFatalf(t, "the gate job %s has no %s step", g.jobName, what)
	}
}

func usesPrefix(prefix string) func(*yaml.Node) bool {
	return func(st *yaml.Node) bool {
		u := mapValue(st, "uses")
		return u != nil && strings.HasPrefix(u.Value, prefix)
	}
}

func runContains(s string) func(*yaml.Node) bool {
	return func(st *yaml.Node) bool {
		r := mapValue(st, "run")
		return r != nil && strings.Contains(r.Value, s)
	}
}

func gateJobStep(t *testing.T, doc *yaml.Node, what string, match func(*yaml.Node) bool) *yaml.Node {
	t.Helper()
	g := findGate(t, doc)
	for _, st := range g.steps.Content {
		if match(st) {
			return st
		}
	}
	setupFatalf(t, "the gate job %s has no %s step", g.jobName, what)
	return nil
}

func setupMutations() []mutation {
	return []mutation{
		nodeMutation("setup_go_removed", removeGateJobStep("setup-go", usesPrefix("actions/setup-go"))),
		nodeMutation("setup_node_removed", removeGateJobStep("setup-node", usesPrefix("actions/setup-node"))),
		nodeMutation("npm_ci_removed", removeGateJobStep("npm ci", runContains("npm ci"))),
		nodeMutation("make_build_removed", removeGateJobStep("make build", runContains("make build"))),
		nodeMutation("downloaded_binary", func(t *testing.T, doc *yaml.Node) {
			g := findGate(t, doc)
			dl := snippet(t, "name: Download binary\nuses: actions/download-artifact@v4\nwith:\n  name: specter-binary\n  path: specter/bin\n")
			steps := append([]*yaml.Node{}, g.steps.Content[:g.index]...)
			steps = append(steps, dl)
			g.steps.Content = append(steps, g.steps.Content[g.index:]...)
		}),
	}
}

// setupClauseMutations break a C-08 clause without removing a step.
func setupClauseMutations() []mutation {
	return []mutation{
		nodeMutation("setup_go_not_from_go_mod", func(t *testing.T, doc *yaml.Node) {
			st := gateJobStep(t, doc, "setup-go", usesPrefix("actions/setup-go"))
			with := mapValue(st, "with")
			if with == nil || !deleteKey(with, "go-version-file") {
				setupFatal(t, "setup-go step has no go-version-file")
			}
			setKey(with, "go-version", strNode("1.27"))
		}),
		nodeMutation("setup_node_unpinned", func(t *testing.T, doc *yaml.Node) {
			st := gateJobStep(t, doc, "setup-node", usesPrefix("actions/setup-node"))
			with := mapValue(st, "with")
			if with == nil || !deleteKey(with, "node-version") {
				setupFatal(t, "setup-node step has no node-version")
			}
		}),
		nodeMutation("setup_node_other_major", func(t *testing.T, doc *yaml.Node) {
			st := gateJobStep(t, doc, "setup-node", usesPrefix("actions/setup-node"))
			v := mapValue(mapValue(st, "with"), "node-version")
			if v == nil {
				setupFatal(t, "setup-node step has no node-version")
			}
			major, err := strconv.Atoi(strings.SplitN(strings.TrimPrefix(v.Value, "v"), ".", 2)[0])
			if err != nil {
				setupFatalf(t, "node-version %q has no numeric major", v.Value)
			}
			v.Value = strconv.Itoa(major + 2)
		}),
	}
}

// @ac AC-19
func TestCallers_PreReleaseJobDeclaresItsToolchain(t *testing.T) {
	t.Run("spec-release-gate/AC-19/real-repository-passes", func(t *testing.T) {
		t.Parallel()
		wantCallersPass(t, runCallers(t, realRepoRoot))
	})
	t.Run("spec-release-gate/AC-19/fixture-unmutated-passes", func(t *testing.T) {
		t.Parallel()
		wantCallersPass(t, runCallers(t, fixtureCallers(t).root(t)))
	})
	for _, m := range append(setupMutations(), setupClauseMutations()...) {
		t.Run("spec-release-gate/AC-19/fixture/"+m.name, func(t *testing.T) {
			t.Parallel()
			files := fixtureCallers(t)
			root := files.with(prePath, m.apply(t, files[prePath])).root(t)
			wantCallersFail(t, runCallers(t, root), root, prePath)
		})
		t.Run("spec-release-gate/AC-19/real-copy/"+m.name, func(t *testing.T) {
			t.Parallel()
			files := realCallers(t)
			root := files.with(prePath, m.apply(t, files[prePath])).root(t)
			wantCallersFail(t, runCallers(t, root), root, prePath)
		})
	}
}

// --- Makefile (C-07) --------------------------------------------------------

// rule parses a Makefile rule line into targets and prerequisites.
func rule(line string) (targets, prereqs []string, ok bool) {
	if line == "" || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "#") {
		return nil, nil, false
	}
	i := strings.Index(line, ":")
	if i <= 0 || strings.HasPrefix(line[i:], ":=") || strings.ContainsAny(line[:i], "=") {
		return nil, nil, false
	}
	rest := strings.TrimPrefix(line[i+1:], ":")
	if j := strings.IndexAny(rest, ";#"); j >= 0 {
		rest = rest[:j]
	}
	return strings.Fields(line[:i]), strings.Fields(rest), true
}

func prereqLines(t *testing.T, lines []string) []int {
	t.Helper()
	var out []int
	for i, l := range lines {
		if targets, prereqs, ok := rule(l); ok && contains(targets, "prerelease") && contains(prereqs, "release-gate") {
			out = append(out, i)
		}
	}
	if len(out) == 0 {
		setupFatal(t, "no rule line makes release-gate a prerequisite of prerelease")
	}
	return out
}

// gateRecipeEnd returns the index of the last physical line of the first
// recipe line of the release-gate rule.
func gateRecipeEnd(t *testing.T, lines []string) int {
	t.Helper()
	for i, l := range lines {
		targets, _, ok := rule(l)
		if !ok || !contains(targets, "release-gate") {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.HasPrefix(lines[j], "#") {
				continue
			}
			if !strings.HasPrefix(lines[j], "\t") {
				break
			}
			for j < len(lines)-1 && strings.HasSuffix(lines[j], "\\") {
				j++
			}
			return j
		}
	}
	setupFatal(t, "the release-gate rule has no recipe line")
	return -1
}

func gateRecipeStart(t *testing.T, lines []string) int {
	t.Helper()
	end := gateRecipeEnd(t, lines)
	start := end
	for start > 0 && strings.HasSuffix(lines[start-1], "\\") {
		start--
	}
	return start
}

func textMutation(name string, edit func(t *testing.T, lines []string) []string) mutation {
	return mutation{name, func(t *testing.T, text string) string {
		t.Helper()
		out := strings.Join(edit(t, strings.Split(text, "\n")), "\n")
		if out == text {
			setupFatalf(t, "mutation %s did not change the Makefile", name)
		}
		return out
	}}
}

func appendLine(name, line string) mutation {
	return textMutation(name, func(t *testing.T, lines []string) []string {
		return append(lines, "", line, "")
	})
}

func recipeSuffix(name, suffix string) mutation {
	return textMutation(name, func(t *testing.T, lines []string) []string {
		end := gateRecipeEnd(t, lines)
		lines[end] += suffix
		return lines
	})
}

func makefileMutations() []mutation {
	return []mutation{
		textMutation("prerequisite_removed", func(t *testing.T, lines []string) []string {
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
			return lines
		}),
		textMutation("prerequisite_commented", func(t *testing.T, lines []string) []string {
			for _, i := range prereqLines(t, lines) {
				lines[i] = "# " + lines[i]
			}
			return lines
		}),
		appendLine("ignore_all", ".IGNORE:"),
		appendLine("ignore_release_gate", ".IGNORE: release-gate"),
		appendLine("makeflags_ignore_errors", "MAKEFLAGS += -i"),
		textMutation("dash_prefix", func(t *testing.T, lines []string) []string {
			i := gateRecipeStart(t, lines)
			lines[i] = "\t-" + strings.TrimPrefix(lines[i], "\t")
			return lines
		}),
		recipeSuffix("or_true", " || true"),
		recipeSuffix("or_colon", " || :"),
		recipeSuffix("semicolon_true", "; true"),
	}
}

// @ac AC-23
func TestCallers_MakefileCallsTheGateInTheAcceptedFormOnly(t *testing.T) {
	t.Run("spec-release-gate/AC-23/real-repository-passes", func(t *testing.T) {
		t.Parallel()
		wantCallersPass(t, runCallers(t, realRepoRoot))
	})

	bases := []struct {
		name string
		text func(t *testing.T) string
	}{
		{"fixture", func(t *testing.T) string { return testdata(t, "callers/Makefile") }},
		{"minimal", func(t *testing.T) string { return testdata(t, "make/Makefile") }},
		{"real-copy", func(t *testing.T) string { return readFile(t, filepath.Join(realProjectRoot, "Makefile")) }},
	}
	extra := appendLine("makeflags_long_ignore_errors", "MAKEFLAGS += --ignore-errors")
	for _, b := range bases {
		t.Run("spec-release-gate/AC-23/"+b.name+"/accepted", func(t *testing.T) {
			t.Parallel()
			wantCallersPass(t, runCallers(t, fixtureCallers(t).with(makefilePath, b.text(t)).root(t)))
		})
		for _, m := range append(makefileMutations(), extra) {
			t.Run("spec-release-gate/AC-23/"+b.name+"/"+m.name, func(t *testing.T) {
				t.Parallel()
				root := fixtureCallers(t).with(makefilePath, m.apply(t, b.text(t))).root(t)
				wantCallersFail(t, runCallers(t, root), root, makefilePath)
			})
		}
	}

	// Each mutation is a real way to skip or ignore the gate: on the minimal
	// form, whose release-gate recipe is `false`, make prerelease fails, and
	// under every mutation it succeeds.
	t.Run("spec-release-gate/AC-23/minimal/make-prerelease-exits", func(t *testing.T) {
		t.Parallel()
		if _, err := exec.LookPath("make"); err != nil {
			setupFatalf(t, "make is required for this criterion: %v", err)
		}
		accepted := testdata(t, "make/Makefile")
		if code := makePrerelease(t, accepted); code == 0 {
			t.Fatal("make prerelease exit 0 on the accepted form; the failing gate recipe did not run")
		}
		for _, m := range append(makefileMutations(), extra) {
			if code := makePrerelease(t, m.apply(t, accepted)); code != 0 {
				t.Errorf("mutation %s: make prerelease exit %d, want 0", m.name, code)
			}
		}
	})
}

func makePrerelease(t *testing.T, makefile string) int {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Makefile"), makefile)
	r := execute(t, dir, append(os.Environ(), "MAKEFLAGS="), "make", "-s", "prerelease")
	return r.code
}
