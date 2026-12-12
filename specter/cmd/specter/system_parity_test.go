// @spec spec-system
package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const systemManifest = "system:\n  name: sample\nsettings:\n  specs_dir: specs\n  tests_glob: \"tests/*_test.go\"\n"
const passedResult = `{"results":[{"spec_id":"sample","ac_id":"AC-01","status":"passed"}]}`

func systemSample(id string, acs ...string) string {
	s := defectSpecYAML(defectSpec{id: id, tier: 2, acIDs: acs, threshold: "100"})
	return strings.ReplaceAll(s, "      priority: high", "      inputs: {x: 1}\n      expected_output: {y: 2}\n      priority: high")
}

// Each process gets a fresh workspace, including reverse's output directory.
func systemInvocation(t *testing.T, dir, command, mode string) (args []string, witness string) {
	t.Helper()
	args = strings.Fields(command)
	writeManifest(t, dir, systemManifest)
	sample := systemSample("sample", "AC-01")
	specFile := "sample.spec.yaml"
	if command == "ingest" {
		switch mode {
		case "clean":
			suffixWrite(t, dir, "live.xml", suffixXML([]string{"parcel/AC-01"}))
			return []string{"ingest", "--junit", "live.xml"}, "Scanned 1 test cases"
		case "clean merge":
			suffixWrite(t, dir, "input.json", passedResult)
			return []string{"ingest", "--merge", "input.json"}, "Merged 1 file(s) into 1 result entries"
		}
		for _, fixture := range ingestFailureFixtures {
			if fixture.name == mode {
				return prepareIngestFailure(t, dir, fixture), fixture.cause
			}
		}
		t.Fatalf("no ingest fixture for %q", mode)
	}
	if command == "reverse" {
		args = append(args, "src", "-o", "generated", "--overwrite")
		src := filepath.Join(dir, "src")
		if err := os.Mkdir(src, 0755); err != nil {
			t.Fatal(err)
		}
		if mode != "no source files" {
			writeZodSource(t, src)
		}
		switch mode {
		case "clean":
			return args, "GENERATED"
		case "no source files":
			return args, "No source files"
		case "zero generated specs":
			return append(args, "--adapter", "python"), ""
		case "cannot create output directory":
			writeRawFile(t, dir, "generated", "occupied")
			return args, "error creating output directory"
		case "cannot write output file":
			writeRawFile(t, dir, "generated/src/user.spec.yaml/occupied", "occupied")
			return args, "error writing"
		default:
			t.Fatalf("no reverse fixture for %q", mode)
		}
	}
	if command == "resolve dependents" && mode != "missing argument" {
		id := "sample"
		if mode == "unknown requested spec" {
			id = "missing-spec"
		}
		args = append(args, id)
	}
	ann := "package sample\nimport \"testing\"\n// @spec sample\n// @ac AC-01\nfunc TestSample(t *testing.T) { t.Run(\"sample/AC-01\",func(t *testing.T){}) }\n"
	result := passedResult
	switch mode {
	case "clean":
		if command == "doctor" {
			witness = "All 1 spec(s) meet coverage thresholds"
		}
		if command == "explain" {
			args = append(args, "sample")
			witness = "AC-01"
		}
	case "invalid doctor baseline":
		writeRawFile(t, dir, "invalid-baseline.json", "{}")
		return append(args, "--diff", "invalid-baseline.json"), "expected a saved doctor --json report"
	case "unknown spec":
		args = append(args, "missing-spec")
		witness = "not found"
	case "unknown criterion":
		args = append(args, "sample:AC-99")
		witness = "AC-99 not found"
	case "no specs":
		return args, "No .spec.yaml files found"
	case "file cannot be read":
		return append(args, "missing.spec.yaml"), "no such file"
	case "invalid YAML", "parse failure", "parse phase failed":
		sample = "spec: ["
		witness = "sample.spec.yaml"
	case "schema violation":
		sample = strings.Replace(sample, "objective:", "invalid_objective:", 1)
		witness = "Missing required field 'objective'. Add an objective block with a summary"
	case "duplicate spec ID":
		writeSpec(t, dir, "other.spec.yaml", sample)
		witness = "duplicate_id"
	case "missing dependency":
		sample += "  depends_on: [{spec_id: missing-spec}]\n"
		witness = "dangling_reference"
	case "incompatible version range":
		writeSpec(t, dir, "other.spec.yaml", systemSample("other", "AC-01"))
		sample += "  depends_on: [{spec_id: other, version_range: '^2.0.0'}]\n"
		witness = "version_mismatch"
	case "cycle":
		writeSpec(t, dir, "other.spec.yaml", systemSample("other", "AC-01")+"  depends_on: [{spec_id: sample}]\n")
		sample += "  depends_on: [{spec_id: other}]\n"
		witness = "circular_dependency"
	case "missing argument":
		witness = "accepts 1 arg"
	case "unknown requested spec":
		witness = `error: spec "missing-spec" not found in graph`
	case "manifest rejected":
		writeManifest(t, dir, strings.Replace(systemManifest, "specs_dir: specs", "specs_dir: ../outside", 1))
		witness = "specs_dir"
	case "structural error", "strict warning promoted", "check phase failed":
		severity := "error"
		if mode == "strict warning promoted" {
			args = append(args, "--strict")
			severity = "warning"
		}
		sample = strings.Replace(sample, "  acceptance_criteria:", "    - id: C-02\n      description: MUST label the package\n      enforcement: "+severity+"\n  acceptance_criteria:", 1)
		witness = "orphan_constraint"
	case "annotation diagnostic at error severity":
		args = append(args, "--test")
		ann = strings.ReplaceAll(ann, "AC-01", "AC-99")
		witness = "unknown_ac_ref"
	case "scope without strict":
		args = append(args, "--scope", "core")
		witness = "--scope requires --strict"
	case "invalid strictness":
		args = append(args, "--strictness", "unknown")
		witness = "not a valid value"
	case "strict plus annotation mode":
		args = append(args, "--strict", "--strictness", "annotation")
		witness = "current strictness is annotation"
	case "zero tolerance with no annotations":
		args = append(args, "--strictness", "zero-tolerance")
		ann = ""
		witness = "no test files contained"
	case "unknown scope":
		args = append(args, "--strict", "--scope", "missing-domain")
		witness = "missing-domain"
	case "missing results":
		result = ""
		witness = ".specter-results.json"
	case "unparseable results under threshold":
		result = "{"
		witness = "could not parse"
	case "invalid spec with otherwise usable results":
		writeSpec(t, dir, "invalid.spec.yaml", "spec: [")
		witness = "invalid.spec.yaml"
	case "below tier threshold":
		sample = systemSample("sample", "AC-01", "AC-02")
		witness = "1 spec(s) below coverage threshold"
		if command == "doctor" {
			witness = "1 spec(s) below tier coverage threshold"
		}
	case "mandatory annotation absent":
		sample = strings.Replace(systemSample("sample", "AC-01", "AC-02"), "coverage_threshold: 100", "coverage_threshold: 0", 1)
		writeManifest(t, dir, systemManifest+"  annotation: {permissive: false}\n")
		witness = "no test"
	case "non-passed result under zero tolerance":
		args = append(args, "--strictness", "zero-tolerance")
		sample = strings.Replace(sample, "coverage_threshold: 100", "coverage_threshold: 0", 1)
		result = strings.Replace(result, "passed", "failed", 1)
		witness = "AC-01"
	case "undated gated criterion":
		args = append(args, "--strictness", "zero-tolerance")
		sample = strings.Replace(sample, "      priority:", "      approval_gate: true\n      priority:", 1)
		witness = "approval"
	case "inconsistent streams only":
		args = append(args, "--strictness", "zero-tolerance")
		result = `{"streams":[{"name":"other","scanned":0,"extracted":0}],"results":[{"spec_id":"sample","ac_id":"AC-01","status":"passed","stream":"unit"}]}`
		witness = "inconsistent streams"
	case "invalid only phase":
		args = append(args, "--only", "missing-phase")
		witness = "--only must be one of"
	default:
		t.Fatalf("no parity fixture for %q", mode)
	}
	writeSpec(t, dir, specFile, sample)
	writeRawFile(t, dir, "tests/sample_test.go", ann)
	if result != "" {
		writeResultsJSON(t, dir, result)
	}
	return args, witness
}

// Discover through the shipped help tree. A second manually registered root
// would also need updating whenever the CLI gained a command.
func systemJSONCommands(t *testing.T, dir string, path []string) []string {
	t.Helper()
	help, code := runCLI(t, dir, append(slices.Clone(path), "--help")...)
	if code != 0 {
		t.Fatal(help)
	}
	var commands []string
	for _, line := range strings.Split(help, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 && strings.HasSuffix(fields[0], ",") {
			fields = fields[1:]
		}
		if len(fields) > 0 && strings.TrimSuffix(fields[0], "[=true|false]") == "--json" {
			commands = append(commands, strings.Join(path, " "))
			break
		}
	}
	_, children, ok := strings.Cut(help, "Available Commands:\n")
	if ok {
		children, _, _ = strings.Cut(children, "\n\n")
		for _, line := range strings.Split(children, "\n") {
			fields := strings.Fields(line)
			if len(fields) > 0 && fields[0] != "help" {
				commands = append(commands, systemJSONCommands(t, dir, append(slices.Clone(path), fields[0]))...)
			}
		}
	}
	return commands
}

// Build the range once so both workspaces contain the same Git objects.
func systemClassifyInvocation(t *testing.T, mode string) (dir string, args []string, witness string) {
	t.Helper()
	if mode == "non-UTF-8 path" {
		dir, base, head := rawPathRange(t)
		// The range stays in Git. Leave only portable names for os.CopyFS.
		runGitInDir(t, dir, "checkout", "-q", "--detach", base)
		return dir, []string{"classify", base + ".." + head}, `item-\xfe.bin`
	}
	if mode == "report-only selector" || mode == "forbidden other bucket" {
		dir = t.TempDir()
		base, head := classifyMixed(t, dir)
		args = []string{"classify", base + ".." + head, "--forbid"}
		if mode == "report-only selector" {
			return dir, append(args, "formatting_only"), "formatting_only"
		}
		return dir, append(args, "other"), "other.bin"
	}

	dir, base := setupC37Repo(t)
	files := map[string]string{"impl.go": c37ExecChange}
	switch mode {
	case "clean":
		files = map[string]string{"note.md": "note\n"}
	case "failed Go parse":
		files["impl.go"] = classifyBrokenGo
	case "failed comparison and forbidden hit":
		files["impl.go"] = classifyBrokenGo
		files["note.md"] = "note\n"
	}
	head := commitC37(t, dir, "head", files)
	rev := base + ".." + head
	args = []string{"classify", rev}
	switch mode {
	case "clean":
		return dir, append(args, "--forbid", "implementation"), "note.md"
	case "invalid range syntax":
		bad := base + "..." + head
		return dir, []string{"classify", bad}, bad
	case "missing endpoint":
		return dir, []string{"classify", base + "..missing-tip"}, "missing-tip"
	case "invalid bucket":
		return dir, append(args, "--forbid", "unknown"), "unknown"
	case "cannot list changed files":
		removeClassifyObject(t, dir, base+"^{tree}")
		return dir, args, rev
	case "forbidden bucket":
		return dir, append(args, "--forbid", "implementation"), "impl.go"
	case "failed blob read":
		removeClassifyObject(t, dir, base+":impl.go")
		return dir, args, "read"
	case "failed Go parse":
		return dir, args, "parse"
	case "failed comparison and forbidden hit":
		return dir, append(args, "--forbid", "doc"), "parse"
	default:
		t.Fatalf("no classify fixture for %q", mode)
		return "", nil, ""
	}
}

func systemParityCase(t *testing.T, command, mode string, want int) {
	t.Helper()
	var repo, witness string
	var args []string
	if command == "classify" {
		repo, args, witness = systemClassifyInvocation(t, mode)
	}
	for _, format := range []string{"text", "json"} {
		dir := t.TempDir()
		if command == "classify" {
			if err := os.CopyFS(dir, os.DirFS(repo)); err != nil {
				t.Fatal(err)
			}
		} else {
			args, witness = systemInvocation(t, dir, command, mode)
		}
		if format == "json" {
			args = append(args, "--json")
		}
		output, code := runCLI(t, dir, args...)
		t.Logf("%s exit %d", format, code)
		if command == "classify" && classifyDispatchError(output) {
			t.Errorf("%s did not reach the classify fixture: %s", format, output)
			continue
		}
		// Sync renders phase summaries. Verify each graph fixture's precise
		// diagnostic independently before accepting that summary in either mode.
		if command == "sync" {
			switch mode {
			case "duplicate spec ID", "missing dependency", "incompatible version range", "cycle":
				graph, exit := runCLI(t, dir, "resolve")
				if exit != 1 || !strings.Contains(graph, witness) {
					t.Fatalf("fixture did not reach %s: %s", witness, graph)
				}
				witness = "dependency error(s)"
			case "parse phase failed":
				witness = "file(s) failed to parse"
			case "check phase failed":
				witness = "1 error(s)"
			case "non-passed result under zero tolerance":
				witness = "annotated AC(s) did not pass"
			}
		}
		if command == "coverage" && mode == "below tier threshold" {
			witness = "50%        FAIL"
			if format == "json" {
				witness = `"passes_threshold": false`
			}
		}
		if command == "reverse" && mode == "zero generated specs" {
			witness = "No specs generated"
			if format == "json" {
				witness = `"SpecsGenerated": 0`
			}
		}
		if !strings.Contains(output, witness) || code != want {
			t.Errorf("%s: want exit %d and %q, got exit %d\n%s", format, want, witness, code, output)
		}
	}
}

// @ac AC-01
func TestSystemCommandParity(t *testing.T) {
	t.Run("spec-system/AC-01", func(t *testing.T) {
		var contract struct {
			Spec struct {
				ACs []struct {
					ID     string
					Inputs struct {
						Modes map[string][]string `yaml:"failure_modes"`
					}
					Expected struct {
						Codes struct {
							Default  int
							Classify map[string]int `yaml:"classify"`
							Gates    map[string]int `yaml:"coverage_and_sync"`
						} `yaml:"failure_exit_codes_in_both_modes"`
					} `yaml:"expected_output"`
				} `yaml:"acceptance_criteria"`
			}
		}
		data, err := os.ReadFile("../../specs/spec-system.spec.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(data, &contract); err != nil {
			t.Fatal(err)
		}
		ac := contract.Spec.ACs[0]
		if ac.ID != "AC-01" {
			t.Fatal("missing parity table")
		}
		commands := systemJSONCommands(t, t.TempDir(), nil)
		slices.Sort(commands)
		var table []string
		for command := range ac.Inputs.Modes {
			table = append(table, command)
		}
		slices.Sort(table)
		if !slices.Equal(commands, table) {
			t.Errorf("CLI JSON commands %v; table %v", commands, table)
		}
		for _, cmd := range table {
			t.Run(cmd+"/clean", func(t *testing.T) { systemParityCase(t, cmd, "clean", 0) })
			if cmd == "ingest" {
				t.Run("ingest/clean merge", func(t *testing.T) { systemParityCase(t, cmd, "clean merge", 0) })
				t.Run("ingest/merge output write failure", func(t *testing.T) { systemParityCase(t, cmd, "merge output write failure", 1) })
			}
			for _, mode := range ac.Inputs.Modes[cmd] {
				want := ac.Expected.Codes.Default
				if code, ok := ac.Expected.Codes.Gates[mode]; ok && (cmd == "coverage" || cmd == "sync") {
					want = code
				}
				if code, ok := ac.Expected.Codes.Classify[mode]; ok && cmd == "classify" {
					want = code
				}
				t.Run(cmd+"/"+mode, func(t *testing.T) { systemParityCase(t, cmd, mode, want) })
			}
		}
	})
}

// @ac AC-02
func TestSystemResolverVerdict(t *testing.T) {
	t.Run("spec-system/AC-02", func(t *testing.T) {
		dir := t.TempDir()
		args, _ := systemInvocation(t, dir, "resolve", "missing dependency")
		if out, code := runCLI(t, dir, "parse"); code != 0 {
			t.Fatal(out)
		}
		for _, flags := range [][]string{args, append(slices.Clone(args), "--json")} {
			out, code := runCLI(t, dir, flags...)
			if code != 1 || !strings.Contains(out, "dangling_reference") {
				t.Errorf("%v: exit %d\n%s", flags, code, out)
			}
		}
	})
}
