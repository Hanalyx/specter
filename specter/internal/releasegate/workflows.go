package releasegate

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	gateRun   = "make release-gate"
	gateDir   = "specter"
	extDir    = "specter/vscode-extension"
	goModFile = "specter/go.mod"
)

// workflow is a parsed workflow file. The guard reads structure only: keys,
// step order and the literal `run` text. It does not evaluate expressions,
// trigger filters or shell (C-07, scope excludes).
type workflow struct {
	file   string
	root   *yaml.Node
	jobs   *yaml.Node
	defDir string
}

type gateStep struct {
	job   string
	jobID int
	index int
	step  *yaml.Node
}

func parseWorkflow(file string, data []byte) (*workflow, []string) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, []string{"invalid YAML: " + err.Error()}
	}
	root := docRoot(&doc)
	if root == nil || root.Kind != yaml.MappingNode {
		return nil, []string{"not a workflow mapping"}
	}
	jobs, n := lookup(root, "jobs")
	jobs = deref(jobs)
	if n != 1 || jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil, []string{"no jobs mapping"}
	}
	w := &workflow{file: file, root: root, jobs: jobs}
	w.defDir, _ = scalarPath(root, "defaults", "run", "working-directory")
	return w, nil
}

func (w *workflow) job(id string) *yaml.Node {
	j, n := lookup(w.jobs, id)
	if n != 1 {
		return nil
	}
	return deref(j)
}

func (w *workflow) steps(job *yaml.Node) []*yaml.Node {
	s, _ := lookup(job, "steps")
	s = deref(s)
	if s == nil || s.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]*yaml.Node, 0, len(s.Content))
	for _, item := range s.Content {
		out = append(out, deref(item))
	}
	return out
}

// stepDir is the working directory GitHub gives a run step: the step's own
// key, then the job default, then the workflow default, then the workspace
// root. The result is cleaned and repository-relative.
func (w *workflow) stepDir(job, step *yaml.Node) string {
	dir, ok := scalar(step, "working-directory")
	if !ok {
		dir, ok = scalarPath(job, "defaults", "run", "working-directory")
	}
	if !ok {
		dir = w.defDir
	}
	return cleanDir(dir)
}

func cleanDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "."
	}
	return path.Clean(dir)
}

// findGateSteps returns every step whose run is exactly the accepted form, and
// a violation for every other step that invokes the gate target.
func (w *workflow) findGateSteps() ([]gateStep, []string) {
	var found []gateStep
	var bad []string
	for ji, id := range mappingKeys(w.jobs) {
		job := w.job(id)
		for si, step := range w.steps(job) {
			run, ok := scalar(step, "run")
			if !ok {
				continue
			}
			if strings.TrimSpace(run) == gateRun {
				found = append(found, gateStep{job: id, jobID: ji, index: si, step: step})
				continue
			}
			if makeGateRe.MatchString(run) {
				bad = append(bad, fmt.Sprintf("job %s step %d invokes the gate in a form other than exactly `%s`", id, si+1, gateRun))
			}
		}
	}
	return found, bad
}

// checkGateWorkflow applies C-07 to one workflow and returns the gate step
// when there is exactly one.
func checkGateWorkflow(w *workflow) (*gateStep, []string) {
	steps, violations := w.findGateSteps()
	switch len(steps) {
	case 0:
		violations = append(violations, fmt.Sprintf("no step whose run is exactly `%s`", gateRun))
		return nil, violations
	case 1:
	default:
		violations = append(violations, fmt.Sprintf("%d steps run `%s`; exactly one is accepted", len(steps), gateRun))
		return nil, violations
	}
	gs := steps[0]
	job := w.job(gs.job)
	where := fmt.Sprintf("job %s step %d", gs.job, gs.index+1)

	for _, key := range []string{"if", "continue-on-error"} {
		if has(gs.step, key) {
			violations = append(violations, fmt.Sprintf("gate step (%s) has an `%s` key", where, key))
		}
	}
	if dir := w.stepDir(job, gs.step); dir != gateDir {
		violations = append(violations, fmt.Sprintf("gate step (%s) runs in %q, not %q", where, dir, gateDir))
	}

	// The gate's job and every job it transitively needs must run
	// unconditionally and must not tolerate failure.
	seen := map[string]bool{}
	queue := []string{gs.job}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		j := w.job(id)
		if j == nil {
			violations = append(violations, fmt.Sprintf("job %s is needed by the gate job but is not defined once", id))
			continue
		}
		role := "needed job"
		if id == gs.job {
			role = "gate job"
		}
		for _, key := range []string{"if", "continue-on-error"} {
			if has(j, key) {
				violations = append(violations, fmt.Sprintf("%s %s has an `%s` key", role, id, key))
			}
		}
		needsNode, _ := lookup(j, "needs")
		needs, ok := stringList(needsNode)
		if !ok {
			violations = append(violations, fmt.Sprintf("%s %s has a `needs` value that is not a job id or a list of them", role, id))
			continue
		}
		queue = append(queue, needs...)
	}
	return &gs, violations
}

var nodeMajorRe = regexp.MustCompile(`^v?(\d+)(\.(\d+|x|\*))*$`)

// nodeMajor returns the major version a setup-node `node-version` pins, or ""
// when it pins none (lts/*, latest, node, an expression).
func nodeMajor(v string) string {
	v = strings.TrimSpace(v)
	m := nodeMajorRe.FindStringSubmatch(v)
	if m == nil {
		return ""
	}
	return strings.TrimLeft(m[1], "0")
}

func usesAction(step *yaml.Node, action string) bool {
	u, ok := scalar(step, "uses")
	return ok && strings.HasPrefix(strings.TrimSpace(u), action+"@")
}

// ciNodeMajor is the Node major ci.yml's setup-node steps pin. Every such step
// must agree, or there is no single major to match.
func ciNodeMajor(w *workflow) (string, string) {
	majors := map[string]bool{}
	for _, id := range mappingKeys(w.jobs) {
		for _, step := range w.steps(w.job(id)) {
			if !usesAction(step, "actions/setup-node") {
				continue
			}
			v, _ := scalarPath(step, "with", "node-version")
			majors[nodeMajor(v)] = true
		}
	}
	if len(majors) == 0 {
		return "", "ci.yml has no actions/setup-node step to take the Node major from"
	}
	if len(majors) > 1 || majors[""] {
		return "", "ci.yml's actions/setup-node steps do not pin one Node major"
	}
	for m := range majors {
		return m, ""
	}
	return "", ""
}

// makeGateRe finds any make invocation of the gate target, accepted or not,
// so a second, altered invocation is reported.
var makeGateRe = regexp.MustCompile(`(^|[\s;&|(])make\s[^\n]*\brelease-gate\b`)

// setupForm reports whether a step's whole run value is one of the
// single-line setup forms C-08 accepts for npm ci or make build, and returns
// the directory the command runs in, taken against the step's effective
// working directory. Any other text makes the step something else: a second
// line, another option, another command, or a shell branch such as
// `false && npm ci; true`, which runs nothing. Words are separated by one or
// more spaces or tabs, and `&&` must be a word of its own, so `cd DIR&&npm ci`
// is not a setup form. For `--prefix=DIR` and `--directory=DIR`, DIR is
// everything after the first `=`. Nothing else in the shell language is read.
//
// DIR must be a literal relative path (literalRelative), checked before it
// is joined or cleaned. npm, make and cd resolve an absolute operand from the
// filesystem root, and the shell expands a pattern, so crediting either would
// credit a command that runs somewhere else.
//
//	npm ci | npm ci --prefix DIR | npm ci --prefix=DIR | cd DIR && npm ci
//	make build | make -C DIR build | make --directory DIR build |
//	make --directory=DIR build | cd DIR && make build
func setupForm(run, stepDir string) (tool, dir string, ok bool) {
	run = strings.TrimSpace(run)
	if run == "" || strings.ContainsAny(run, "\n\r") {
		return "", "", false
	}
	w := strings.FieldsFunc(run, func(r rune) bool { return r == ' ' || r == '\t' })
	at := func(tool, d string) (string, string, bool) {
		if !literalRelative(d) {
			return "", "", false
		}
		// A DIR that climbs above the repository root cannot be resolved
		// inside the checkout, so the step is not a setup step.
		dir := path.Clean(path.Join(stepDir, d))
		if dir == ".." || strings.HasPrefix(dir, "../") {
			return "", "", false
		}
		return tool, dir, true
	}
	is := func(words ...string) bool {
		if len(w) != len(words) {
			return false
		}
		for i, want := range words {
			if want != "*" && w[i] != want {
				return false
			}
		}
		return true
	}
	switch {
	case is("npm", "ci"):
		return "npm", stepDir, true
	case is("npm", "ci", "--prefix", "*"):
		return at("npm", w[3])
	case len(w) == 3 && is("npm", "ci", "*") && strings.HasPrefix(w[2], "--prefix="):
		return at("npm", strings.TrimPrefix(w[2], "--prefix="))
	case is("cd", "*", "&&", "npm", "ci"):
		return at("npm", w[1])
	case is("make", "build"):
		return "make", stepDir, true
	case is("make", "-C", "*", "build"), is("make", "--directory", "*", "build"):
		return at("make", w[2])
	case len(w) == 3 && is("make", "*", "build") && strings.HasPrefix(w[1], "--directory="):
		return at("make", strings.TrimPrefix(w[1], "--directory="))
	case is("cd", "*", "&&", "make", "build"):
		return at("make", w[1])
	}
	return "", "", false
}

// literalRelative reports whether d is a literal relative path, the only DIR
// C-08 accepts. The grammar is positive: one or more components joined by
// single `/`, no leading or trailing `/`, and each component `.`, `..`, or
// characters from [A-Za-z0-9._-] not starting with `-`. Every component is
// validated before the path is cleaned, because cleaning can drop the one
// that disqualifies it: path.Clean("x*/../vscode-extension") is
// "vscode-extension", but the shell expands `x*` first.
func literalRelative(d string) bool {
	if d == "" {
		return false
	}
	for _, c := range strings.Split(d, "/") {
		if !literalComponent(c) {
			return false
		}
	}
	return true
}

func literalComponent(c string) bool {
	if c == "" || c[0] == '-' {
		return false
	}
	for i := 0; i < len(c); i++ {
		b := c[i]
		switch {
		case b >= 'A' && b <= 'Z', b >= 'a' && b <= 'z', b >= '0' && b <= '9', b == '.', b == '_', b == '-':
		default:
			return false
		}
	}
	return true
}

// downloadRe matches run text that fetches a file from outside the checkout.
var downloadRe = regexp.MustCompile(`(^|[\s;&|(])(curl|wget)\s|gh\s+(release|run)\s+download`)

// checkToolchain applies C-08 to the job that runs the gate in the
// pre-release workflow. Each required step must come before the gate step and
// must run unconditionally, so the gate never runs on whatever the runner
// image carries.
func checkToolchain(w *workflow, gs *gateStep, major string) []string {
	job := w.job(gs.job)
	steps := w.steps(job)
	var checkout, setupGo, setupNode, npmCI, makeBuild bool
	var violations []string

	for i, step := range steps {
		if usesAction(step, "actions/download-artifact") {
			violations = append(violations, fmt.Sprintf("gate job %s step %d downloads an artifact; the gate must run on a binary built from the checkout", gs.job, i+1))
		}
		if run, ok := scalar(step, "run"); ok && downloadRe.MatchString(run) {
			violations = append(violations, fmt.Sprintf("gate job %s step %d downloads a file; the gate must run on a binary built from the checkout", gs.job, i+1))
		}
		if i >= gs.index {
			continue
		}
		// A conditional or failure-tolerant setup step can leave the job on
		// the runner image's own tools, so it does not count.
		if has(step, "if") || has(step, "continue-on-error") {
			continue
		}
		switch {
		case usesAction(step, "actions/checkout"):
			if !hasWith(step, "repository") {
				checkout = true
			}
		case usesAction(step, "actions/setup-go"):
			if v, ok := scalarPath(step, "with", "go-version-file"); ok && cleanDir(v) == goModFile {
				setupGo = true
			}
		case usesAction(step, "actions/setup-node"):
			v, _ := scalarPath(step, "with", "node-version")
			if major != "" && nodeMajor(v) == major {
				setupNode = true
			}
		}
		if run, ok := scalar(step, "run"); ok {
			tool, dir, ok := setupForm(run, w.stepDir(job, step))
			switch {
			case ok && tool == "npm" && dir == extDir:
				npmCI = true
			case ok && tool == "make" && dir == gateDir && checkout:
				// A build only counts after checkout, or it builds nothing of
				// the candidate.
				makeBuild = true
			}
		}
	}

	if !checkout {
		violations = append(violations, fmt.Sprintf("gate job %s has no unconditional actions/checkout of this repository before the gate", gs.job))
	}
	if !setupGo {
		violations = append(violations, fmt.Sprintf("gate job %s has no unconditional actions/setup-go reading %s before the gate", gs.job, goModFile))
	}
	if !setupNode {
		if major == "" {
			violations = append(violations, fmt.Sprintf("gate job %s: the Node major to pin cannot be read from ci.yml", gs.job))
		} else {
			violations = append(violations, fmt.Sprintf("gate job %s has no unconditional actions/setup-node pinned to Node %s (the major ci.yml uses) before the gate", gs.job, major))
		}
	}
	if !npmCI {
		violations = append(violations, fmt.Sprintf("gate job %s has no unconditional `npm ci` in %s before the gate", gs.job, extDir))
	}
	if !makeBuild {
		violations = append(violations, fmt.Sprintf("gate job %s has no unconditional `make build` in %s after checkout and before the gate", gs.job, gateDir))
	}
	return violations
}

func hasWith(step *yaml.Node, key string) bool {
	with, n := lookup(step, "with")
	if n == 0 {
		return false
	}
	return has(with, key)
}
