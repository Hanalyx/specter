// fixture_test.go builds fixture project roots for `release-gate run`: a
// manifest, specs, a Go module whose tests bind ACs by runner-visible name,
// and a vscode-extension whose `npm test` script writes (or does not write) a
// JUnit report. No real jest or node_modules is involved.
//
// Annotation lines in generated fixture sources are assembled at run time
// (see mark), so no line of this file starts with a marker that Specter's own
// coverage scan of this repository would read.
//
// @spec spec-release-gate
package main_test

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mark returns a source annotation line for a generated fixture file.
func mark(tag, value string) string { return "// @" + tag + " " + value + "\n" }

// acDef is one acceptance criterion. An empty inputs or expected value means
// the key is absent. A value that starts with "\n" is written as a block.
type acDef struct {
	id       string
	inputs   string
	expected string
	extra    string // raw lines appended inside the criterion, already indented
}

func okAC(id string) acDef {
	return acDef{id: id, inputs: "{mode: threshold}", expected: "{exit_code: 0}"}
}

type specDef struct {
	file   string // path under the project root
	id     string
	tier   int
	acs    []acDef
	orphan bool // add a constraint no criterion references
}

func (s specDef) yaml() string {
	var b strings.Builder
	fmt.Fprintf(&b, "spec:\n  id: %s\n  version: \"1.0.0\"\n  status: approved\n  tier: %d\n", s.id, s.tier)
	fmt.Fprintf(&b, "  context: {system: fixture, feature: %s}\n", s.id)
	b.WriteString("  objective: {summary: \"release gate fixture.\"}\n")
	b.WriteString("  constraints:\n    - id: C-01\n      description: \"The value MUST be present\"\n")
	if s.orphan {
		b.WriteString("    - id: C-02\n      description: \"The other value MUST be present\"\n")
	}
	b.WriteString("  acceptance_criteria:\n")
	for _, ac := range s.acs {
		fmt.Fprintf(&b, "    - id: %s\n      description: \"criterion %s\"\n", ac.id, ac.id)
		for _, f := range []struct{ key, val string }{{"inputs", ac.inputs}, {"expected_output", ac.expected}} {
			switch {
			case f.val == "":
			case strings.HasPrefix(f.val, "\n"):
				fmt.Fprintf(&b, "      %s:%s\n", f.key, strings.TrimRight(f.val, "\n"))
			default:
				fmt.Fprintf(&b, "      %s: %s\n", f.key, f.val)
			}
		}
		b.WriteString(ac.extra)
		b.WriteString("      references_constraints: [\"C-01\"]\n      priority: high\n")
	}
	return b.String()
}

// binding ties one AC to a fixture test that passes or fails.
type binding struct {
	spec, ac string
	fail     bool
}

// Jest report modes.
const (
	jestWrite     = "write"
	jestNone      = "none"
	jestMalformed = "malformed"
)

type projectDef struct {
	manifest  string // full manifest text; "" uses defaultManifest
	specs     []specDef
	goTests   []binding
	jestTests []binding
	jestMode  string // jestWrite (default), jestNone or jestMalformed
	jestExit  int
	goMod     string // full go.mod text; "" writes a valid module
	marker    bool   // the first Go test appends a line to marker.txt
	nonce     string // "" generates one
}

const defaultManifest = "schema_version: 1\nsystem:\n  name: fixture\nsettings:\n  specs_dir: specs\n"

func newNonce(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		setupFatal(t, err)
	}
	return hex.EncodeToString(b)
}

// completeProject is a fixture every stage passes on: concrete specs at tiers
// 1, 2 and 3, every AC bound to a passing Go or jest test. spec-t2 uses
// block-style mappings, the others flow style.
func completeProject() projectDef {
	return projectDef{
		specs: []specDef{
			{file: "specs/spec-t1.spec.yaml", id: "spec-t1", tier: 1, acs: []acDef{okAC("AC-01"), okAC("AC-02")}},
			{file: "specs/spec-t2.spec.yaml", id: "spec-t2", tier: 2, acs: []acDef{{
				id:       "AC-01",
				inputs:   "\n        mode: threshold\n        tiers: [1, 2]",
				expected: "\n        exit_code: 0",
			}}},
			{file: "specs/spec-t3.spec.yaml", id: "spec-t3", tier: 3, acs: []acDef{okAC("AC-01"), okAC("AC-02")}},
		},
		goTests: []binding{
			{spec: "spec-t1", ac: "AC-01"},
			{spec: "spec-t1", ac: "AC-02"},
			{spec: "spec-t2", ac: "AC-01"},
		},
		jestTests: []binding{
			{spec: "spec-t3", ac: "AC-01"},
			{spec: "spec-t3", ac: "AC-02"},
		},
	}
}

// allACs lists every spec/AC pair the project declares.
func (p projectDef) allACs() []string {
	var out []string
	for _, s := range p.specs {
		for _, ac := range s.acs {
			out = append(out, s.id+"/"+ac.id)
		}
	}
	return out
}

func (p projectDef) goTestSource() string {
	var b strings.Builder
	b.WriteString("package fixture\n\nimport (\n\t\"os/exec\"\n\t\"strings\"\n\t\"testing\"\n)\n\n")
	fmt.Fprintf(&b, "const fixtureNonce = %q\n\n", p.nonce)
	b.WriteString("// appendMarker runs a helper process so the Go test cache does not\n")
	b.WriteString("// see the marker file as an input of the test.\n")
	b.WriteString("func appendMarker(t *testing.T) {\n\tt.Helper()\n\tvar stderr strings.Builder\n")
	b.WriteString("\tcmd := exec.Command(\"/bin/sh\", \"-c\", \"echo run >> marker.txt\")\n")
	b.WriteString("\tcmd.Stderr = &stderr\n\tif err := cmd.Run(); err != nil {\n")
	b.WriteString("\t\tt.Fatalf(\"marker helper failed: %v: %s (%s)\", err, stderr.String(), fixtureNonce)\n\t}\n}\n")
	for i, g := range p.goTests {
		b.WriteString("\n")
		b.WriteString(mark("spec", g.spec))
		b.WriteString(mark("ac", g.ac))
		fmt.Fprintf(&b, "func TestFixture%02d(t *testing.T) {\n", i)
		fmt.Fprintf(&b, "\tt.Run(%q, func(t *testing.T) {\n", g.spec+"/"+g.ac+"/fixture")
		if p.marker && i == 0 {
			b.WriteString("\t\tappendMarker(t)\n")
		}
		if g.fail {
			b.WriteString("\t\tt.Fatal(\"deliberate failure\")\n")
		}
		b.WriteString("\t})\n}\n")
	}
	return b.String()
}

func junitXML(tests []binding) string {
	fails := 0
	for _, j := range tests {
		if j.fail {
			fails++
		}
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	fmt.Fprintf(&b, "<testsuites name=\"jest tests\" tests=\"%d\" failures=\"%d\">\n", len(tests), fails)
	fmt.Fprintf(&b, "  <testsuite name=\"fixture\" tests=\"%d\" failures=\"%d\">\n", len(tests), fails)
	for _, j := range tests {
		name := j.spec + "/" + j.ac + " fixture"
		if j.fail {
			fmt.Fprintf(&b, "    <testcase classname=\"fixture\" name=\"%s\" time=\"0.001\"><failure message=\"deliberate\">deliberate failure</failure></testcase>\n", name)
		} else {
			fmt.Fprintf(&b, "    <testcase classname=\"fixture\" name=\"%s\" time=\"0.001\"/>\n", name)
		}
	}
	b.WriteString("  </testsuite>\n</testsuites>\n")
	return b.String()
}

// jestScript is a shell stand-in for `jest` with the jest-junit reporter.
// These fixtures prove the gate's subprocess and report handling (exit codes,
// a written, missing or malformed junit.xml), not real jest or its reporter;
// stage 3 verifies those separately against the real extension.
func (p projectDef) jestScript() string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n# Fixture stand-in for jest with jest-junit.\n")
	switch p.jestMode {
	case jestNone:
		b.WriteString("echo 'fixture jest: ran, wrote no report'\n")
	case jestMalformed:
		b.WriteString("printf '%s' '<testsuites><testsuite name=\"fixture\"><testcase name=\"spec-t3/AC-01 fixture\"' > junit.xml\n")
	default:
		b.WriteString("cat > junit.xml <<'XML'\n" + junitXML(p.jestTests) + "XML\n")
	}
	fmt.Fprintf(&b, "exit %d\n", p.jestExit)
	return b.String()
}

// build writes the project into a new temp dir and returns its root.
func (p projectDef) build(t *testing.T) string {
	t.Helper()
	return p.buildAt(t, t.TempDir())
}

func (p projectDef) buildAt(t *testing.T, root string) string {
	t.Helper()
	if p.nonce == "" {
		p.nonce = newNonce(t)
	}
	manifest := p.manifest
	if manifest == "" {
		manifest = defaultManifest
	}
	writeFile(t, filepath.Join(root, "specter.yaml"), manifest)
	for _, s := range p.specs {
		writeFile(t, filepath.Join(root, s.file), s.yaml())
	}
	goMod := p.goMod
	if goMod == "" {
		goMod = "module example.com/rgfixture" + p.nonce + "\n\ngo 1.21\n"
	}
	writeFile(t, filepath.Join(root, "go.mod"), goMod)
	writeFile(t, filepath.Join(root, "fixture_test.go"), p.goTestSource())

	ext := filepath.Join(root, "vscode-extension")
	writeFile(t, filepath.Join(ext, "package.json"),
		"{\n  \"name\": \"rg-fixture\",\n  \"version\": \"0.0.0\",\n  \"private\": true,\n  \"scripts\": {\"test\": \"sh ./run-tests.sh\"}\n}\n")
	writeFile(t, filepath.Join(ext, "run-tests.sh"), p.jestScript())
	var src strings.Builder
	for _, j := range p.jestTests {
		src.WriteString(mark("spec", j.spec))
		src.WriteString(mark("ac", j.ac))
		fmt.Fprintf(&src, "test(%q, () => {});\n\n", j.spec+"/"+j.ac+" fixture")
	}
	writeFile(t, filepath.Join(ext, "src", "fixture.test.ts"), src.String())
	return root
}

// --- seeded evidence --------------------------------------------------------

var oldTime = time.Now().Add(-48 * time.Hour)

// seedStaleEvidence writes passing evidence from an earlier run, dated two
// days ago, at every path the gate reads. Each file carries staleMarker.
func seedStaleEvidence(t *testing.T, root string, which ...string) {
	t.Helper()
	files := map[string]string{
		".specter-results.json": "{\n  \"results\": [\n    {\"spec_id\": \"" + staleMarker + "\", \"ac_id\": \"AC-01\", \"status\": \"passed\", \"passed\": true}\n  ]\n}\n",
		"vscode-extension/junit.xml": "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<testsuites tests=\"1\" failures=\"0\">\n" +
			"  <testsuite name=\"old\" tests=\"1\" failures=\"0\">\n    <testcase classname=\"old\" name=\"" + staleMarker + "/AC-01 old\" time=\"0.001\"/>\n  </testsuite>\n</testsuites>\n",
		".specter-go-results.json": "{\"Action\":\"pass\",\"Package\":\"example.com/old\",\"Test\":\"TestOld/" + staleMarker + "/AC-01/old\"}\n",
	}
	if len(which) == 0 {
		which = []string{".specter-results.json", "vscode-extension/junit.xml", ".specter-go-results.json"}
	}
	for _, rel := range which {
		path := filepath.Join(root, rel)
		writeFile(t, path, files[rel])
		if err := os.Chtimes(path, oldTime, oldTime); err != nil {
			setupFatal(t, err)
		}
	}
}

// resultEntry is one entry of .specter-results.json.
type resultEntry struct {
	SpecID string `json:"spec_id"`
	ACID   string `json:"ac_id"`
	Status string `json:"status"`
	Passed bool   `json:"passed"`
}

// readResults parses the results file, or returns ok=false when it is absent.
func readResults(t *testing.T, root string) (map[string]resultEntry, string, bool) {
	t.Helper()
	path := filepath.Join(root, ".specter-results.json")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, "", false
	}
	if err != nil {
		setupFatalf(t, "read results file: %v", err)
	}
	var doc struct {
		Results []resultEntry `json:"results"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		setupFatalf(t, "parse results file: %v\n%s", err, b)
	}
	out := map[string]resultEntry{}
	for _, e := range doc.Results {
		out[e.SpecID+"/"+e.ACID] = e
	}
	return out, string(b), true
}
