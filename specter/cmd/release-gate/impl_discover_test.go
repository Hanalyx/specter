package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// implSpec renders a minimal spec whose ACs carry the given raw YAML lines for
// inputs and expected_output. An empty string omits the key.
func implSpec(id string, tier int, acs ...[3]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "spec:\n  id: %s\n  version: \"1.0.0\"\n  status: approved\n  tier: %d\n", id, tier)
	b.WriteString("  context: {system: fixture, feature: f}\n  objective: {summary: \"fixture.\"}\n")
	b.WriteString("  constraints:\n    - id: C-01\n      description: \"MUST hold\"\n")
	b.WriteString("  acceptance_criteria:\n")
	for _, ac := range acs {
		fmt.Fprintf(&b, "    - id: %s\n      description: \"d\"\n", ac[0])
		if ac[1] != "" {
			fmt.Fprintf(&b, "      inputs: %s\n", ac[1])
		}
		if ac[2] != "" {
			fmt.Fprintf(&b, "      expected_output: %s\n", ac[2])
		}
	}
	return b.String()
}

func implWrite(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// implRoot is a fresh project root, resolved as mainRun resolves one.
func implRoot(t *testing.T) string {
	t.Helper()
	root, err := resolveRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

const implManifest = "schema_version: 1\nsystem:\n  name: fixture\nsettings:\n  specs_dir: specs\n"

func implFieldLines(fc *fieldCheck) []string {
	var out []string
	for _, f := range fc.fields {
		out = append(out, fmt.Sprintf("%s: %s/%s: %s: %s", f.File, f.SpecID, f.ACID, f.Field, f.Kind))
	}
	return out
}

// In-process tests of the field check (C-01, C-02) and of path containment
// (C-09). They call runFieldCheck and containedPath directly, so they reach
// cases the subprocess suite does not: alias and merge nodes, the sort order,
// and every link shape containedPath sees.

// @spec spec-release-gate
// @ac AC-01
func TestImplFieldCheckAcceptsMappingsAtEveryTier(t *testing.T) {
	t.Run("spec-release-gate/AC-01/mappings at tiers 1 to 3 pass the field check", implFieldCheckAcceptsMappings)
}

func implFieldCheckAcceptsMappings(t *testing.T) {
	root := implRoot(t)
	files := map[string]string{"specter.yaml": implManifest}
	for tier := 1; tier <= 3; tier++ {
		files[fmt.Sprintf("specs/t%d.spec.yaml", tier)] = implSpec(fmt.Sprintf("spec-t%d", tier), tier,
			[3]string{"AC-01", "{mode: threshold}", "{exit_code: 0}"})
	}
	implWrite(t, root, files)
	fc := runFieldCheck(root, loadManifest(root))
	if len(fc.files) != 3 || len(fc.fields) != 0 || len(fc.discovery) != 0 {
		t.Fatalf("files=%v fields=%v discovery=%v", fc.files, fc.fields, fc.discovery)
	}
}

// @spec spec-release-gate
// @ac AC-04
func TestImplFieldCheckClassifiesEveryRejectedForm(t *testing.T) {
	t.Run("spec-release-gate/AC-04/each rejected form fails for each field", implFieldCheckClassifies)
}

func implFieldCheckClassifies(t *testing.T) {
	forms := []struct{ yaml, kind string }{
		{"null", "null"}, {"~", "null"}, {"{}", "empty"}, {"\"text\"", "scalar"},
		{"3", "scalar"}, {"true", "scalar"}, {"[1]", "sequence"}, {"[]", "sequence"},
	}
	var acs [][3]string
	var want []string
	for i, f := range forms {
		// Two ACs per form: the form in inputs, then in expected_output.
		a := fmt.Sprintf("AC-%02d", 2*i+1)
		b := fmt.Sprintf("AC-%02d", 2*i+2)
		acs = append(acs, [3]string{a, f.yaml, "{ok: 1}"}, [3]string{b, "{ok: 1}", f.yaml})
		want = append(want,
			fmt.Sprintf("specs/s.spec.yaml: spec-s/%s: inputs: %s", a, f.kind),
			fmt.Sprintf("specs/s.spec.yaml: spec-s/%s: expected_output: %s", b, f.kind))
	}
	acs = append(acs, [3]string{"AC-99", "", ""})
	want = append(want,
		"specs/s.spec.yaml: spec-s/AC-99: inputs: absent",
		"specs/s.spec.yaml: spec-s/AC-99: expected_output: absent")

	root := implRoot(t)
	implWrite(t, root, map[string]string{"specter.yaml": implManifest, "specs/s.spec.yaml": implSpec("spec-s", 2, acs...)})
	got := implFieldLines(runFieldCheck(root, loadManifest(root)))
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The check reads YAML nodes, not text (C-02). An empty mapping reached
// through an alias or a merge key is still the empty form (AC-04), and the
// words "inputs:" inside a description do not make the field present (AC-02).
//
// @spec spec-release-gate
// @ac AC-02 AC-04
func TestImplFieldCheckReadsNodesNotText(t *testing.T) {
	body := `spec:
  id: spec-n
  version: "1.0.0"
  status: approved
  tier: 1
  context: {system: s, feature: f}
  objective: {summary: "s."}
  constraints: [{id: C-01, description: "MUST"}]
  x-empty: &empty {}
  x-full: &full {k: v}
  acceptance_criteria:
    - id: AC-01
      description: "inputs: {a: 1} expected_output: {b: 2}"
    - id: AC-02
      inputs: *empty
      expected_output: {<<: *empty}
    - id: AC-03
      inputs: *full
      expected_output: {<<: *full}
`
	root := implRoot(t)
	implWrite(t, root, map[string]string{"specter.yaml": implManifest, "specs/n.spec.yaml": body})
	got := implFieldLines(runFieldCheck(root, loadManifest(root)))
	has := func(line string) bool {
		for _, g := range got {
			if g == line {
				return true
			}
		}
		return false
	}
	t.Run("spec-release-gate/AC-02/inputs named only in a description is absent", func(t *testing.T) {
		if !has("specs/n.spec.yaml: spec-n/AC-01: inputs: absent") {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("spec-release-gate/AC-04/empty mapping through an alias or merge key fails", func(t *testing.T) {
		if !has("specs/n.spec.yaml: spec-n/AC-02: inputs: empty") || !has("specs/n.spec.yaml: spec-n/AC-02: expected_output: empty") {
			t.Fatalf("got %v", got)
		}
		// Control: an alias or merge of a non-empty mapping passes.
		for _, g := range got {
			if strings.Contains(g, "spec-n/AC-03") {
				t.Fatalf("non-empty alias rejected: %v", got)
			}
		}
		if len(got) != 4 {
			t.Fatalf("got %v", got)
		}
	})
}

// Each failure line names the file, spec id, AC id and field, and the lines
// come sorted by file and then AC id, with AC-2 before AC-10.
//
// @spec spec-release-gate
// @ac AC-02
func TestImplFieldCheckSortsByFileThenAC(t *testing.T) {
	t.Run("spec-release-gate/AC-02/failures name file spec AC and field in sorted order", implFieldCheckSorts)
}

func implFieldCheckSorts(t *testing.T) {
	root := implRoot(t)
	implWrite(t, root, map[string]string{
		"specter.yaml": implManifest,
		"specs/b.spec.yaml": implSpec("spec-b", 1,
			[3]string{"AC-10", "", "{x: 1}"}, [3]string{"AC-2", "", "{x: 1}"}),
		"specs/a.spec.yaml": implSpec("spec-a", 1, [3]string{"AC-01", "{x: 1}", ""}),
	})
	got := strings.Join(implFieldLines(runFieldCheck(root, loadManifest(root))), "\n")
	want := strings.Join([]string{
		"specs/a.spec.yaml: spec-a/AC-01: expected_output: absent",
		"specs/b.spec.yaml: spec-b/AC-2: inputs: absent",
		"specs/b.spec.yaml: spec-b/AC-10: inputs: absent",
	}, "\n")
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// C-01 failures. The specs directory cases are AC-05's, the spec file cases
// AC-06's. The permission cases need a non-root user; as root they are left
// out before any AC subtest is created, so no AC is recorded as skipped.
//
// @spec spec-release-gate
// @ac AC-05 AC-06
func TestImplDiscoveryFailures(t *testing.T) {
	good := implSpec("spec-g", 1, [3]string{"AC-01", "{a: 1}", "{b: 1}"})
	asRoot := os.Geteuid() == 0
	cases := []implDiscoveryCase{
		{ac: "AC-05", name: "specs dir absent", files: map[string]string{"specter.yaml": implManifest},
			path: "specs", cause: "does not exist"},
		{ac: "AC-05", name: "zero spec files", files: map[string]string{"specter.yaml": implManifest, "specs/readme.md": "x"},
			path: "specs", cause: "no *.spec.yaml files"},
		{ac: "AC-05", name: "specs dir unreadable", files: map[string]string{"specter.yaml": implManifest, "specs/g.spec.yaml": good},
			perm: "specs", path: "specs", cause: "cannot read"},
		{ac: "AC-06", name: "invalid yaml", files: map[string]string{"specter.yaml": implManifest, "specs/g.spec.yaml": good, "specs/bad.spec.yaml": "spec: [\n"},
			path: "specs/bad.spec.yaml", cause: "invalid YAML"},
		{ac: "AC-06", name: "no spec mapping", files: map[string]string{"specter.yaml": implManifest, "specs/g.spec.yaml": good, "specs/bad.spec.yaml": "other: 1\n"},
			path: "specs/bad.spec.yaml", cause: "no spec mapping"},
		{ac: "AC-06", name: "spec is a scalar", files: map[string]string{"specter.yaml": implManifest, "specs/bad.spec.yaml": "spec: hello\n"},
			path: "specs/bad.spec.yaml", cause: "no spec mapping"},
		{ac: "AC-06", name: "empty file", files: map[string]string{"specter.yaml": implManifest, "specs/bad.spec.yaml": ""},
			path: "specs/bad.spec.yaml", cause: "no spec mapping"},
		{ac: "AC-06", name: "unreadable file", files: map[string]string{"specter.yaml": implManifest, "specs/bad.spec.yaml": good},
			perm: "specs/bad.spec.yaml", path: "specs/bad.spec.yaml", cause: "cannot read file"},
	}
	check := func(t *testing.T, c implDiscoveryCase) {
		t.Helper()
		root := implRoot(t)
		implWrite(t, root, c.files)
		if c.perm != "" {
			implChmod(t, filepath.Join(root, c.perm), 0)
		}
		fc := runFieldCheck(root, loadManifest(root))
		for _, d := range fc.discovery {
			if d.path == c.path && strings.Contains(d.cause, c.cause) {
				return
			}
		}
		t.Fatalf("want discovery failure %s: ...%s..., got %+v", c.path, c.cause, fc.discovery)
	}
	for _, c := range cases {
		if c.perm != "" && asRoot {
			t.Logf("%s %s omitted: permission checks do not apply to root", c.ac, c.name)
			continue
		}
		switch c.ac {
		case "AC-05":
			t.Run("spec-release-gate/AC-05/"+c.name+" fails naming the path", func(t *testing.T) { check(t, c) })
		case "AC-06":
			t.Run("spec-release-gate/AC-06/"+c.name+" fails naming the path", func(t *testing.T) { check(t, c) })
		default:
			t.Fatalf("case %s has no AC", c.name)
		}
	}
}

// implDiscoveryCase is one C-01 failure case for TestImplDiscoveryFailures.
type implDiscoveryCase struct {
	ac    string
	name  string
	files map[string]string
	perm  string // a path made unreadable; needs a non-root user
	path  string
	cause string
}

// implChmod removes permissions and restores them at cleanup so TempDir can
// delete the tree. Callers leave the case out when running as root.
func implChmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, info.Mode().Perm()) })
}

// The gate enumerates the set the product discovers: excluded directories
// (a bare name and a `**` glob, through the shared pathmatch decision) and a
// spec outside specs_dir are not enumerated. The product's own `parse --json`
// on the same fixture lists the same files.
//
// @spec spec-release-gate
// @ac AC-07
func TestImplDiscoveryMatchesProductScope(t *testing.T) {
	t.Run("spec-release-gate/AC-07/enumeration matches the product's discovery", implDiscoveryMatchesProduct)
}

func implDiscoveryMatchesProduct(t *testing.T) {
	gap := implSpec("spec-gap", 1, [3]string{"AC-01", "", ""})
	good := implSpec("spec-g", 1, [3]string{"AC-01", "{a: 1}", "{b: 1}"})
	root := implRoot(t)
	implWrite(t, root, map[string]string{
		"specter.yaml":                    "system:\n  name: x\nsettings:\n  specs_dir: specs\n  exclude: [vendored, \"specs/skip/**\"]\n",
		"specs/g.spec.yaml":               good,
		"specs/nested/h.spec.yaml":        implSpec("spec-h", 2, [3]string{"AC-01", "{a: 1}", "{b: 1}"}),
		"specs/vendored/gap.spec.yaml":    gap,
		"specs/skip/gap.spec.yaml":        gap,
		"specs/skip/deeper/gap.spec.yaml": gap,
		"elsewhere/gap.spec.yaml":         gap,
		"specs/notes.yaml":                gap,
	})
	fc := runFieldCheck(root, loadManifest(root))
	if strings.Join(fc.files, ",") != "specs/g.spec.yaml,specs/nested/h.spec.yaml" || len(fc.fields) != 0 || len(fc.discovery) != 0 {
		t.Fatalf("files=%v fields=%v discovery=%v", fc.files, fc.fields, fc.discovery)
	}

	bin := filepath.Join(t.TempDir(), "specter")
	if out, err := exec.Command("go", "build", "-o", bin, "../specter").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, "parse", "--json")
	cmd.Dir = root
	out, _ := cmd.Output()
	var product []string
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var doc struct {
			File string `json:"file"`
		}
		if err := dec.Decode(&doc); err != nil {
			break
		}
		product = append(product, filepath.ToSlash(doc.File))
	}
	sort.Strings(product)
	if strings.Join(product, ",") != strings.Join(fc.files, ",") {
		t.Fatalf("product discovered %v, gate enumerated %v", product, fc.files)
	}
}

func implSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// C-09: containedPath, which every gate read, write and removal under the
// root goes through, refuses any path whose parent chain or leaf resolves
// outside the root, and accepts the same shapes when the links stay inside.
//
// @spec spec-release-gate
// @ac AC-20
func TestImplContainedPath(t *testing.T) {
	t.Run("spec-release-gate/AC-20/paths under the root must resolve inside it", implContainedPath)
}

func implContainedPath(t *testing.T) {
	root := implRoot(t)
	outside := implRoot(t)
	implWrite(t, outside, map[string]string{"junit.xml": "sentinel", "dir/x": "x"})
	implWrite(t, root, map[string]string{"real/junit.xml": "inside", "real/dir/x": "x"})

	implSymlink(t, outside, filepath.Join(root, "ext-out"))                         // parent link out
	implSymlink(t, filepath.Join(root, "real"), filepath.Join(root, "ext-in"))      // parent link in (control)
	implSymlink(t, filepath.Join(outside, "junit.xml"), filepath.Join(root, "out")) // leaf link out
	implSymlink(t, filepath.Join(root, "real", "junit.xml"), filepath.Join(root, "in"))
	implSymlink(t, filepath.Join(outside, "dir"), filepath.Join(root, "real", "deep")) // link two levels up
	implSymlink(t, filepath.Join(root, "missing"), filepath.Join(root, "dangling"))

	cases := []struct {
		rel     string
		outside bool
	}{
		{"ext-out/junit.xml", true},
		{"ext-out/not-yet/report.json", true},
		{"real/deep/x", true},
		{"real/deep/new/file", true},
		{"out", true},
		{"dangling", true},
		{"ext-in/junit.xml", false},
		{"ext-in/not-yet/report.json", false},
		{"in", false},
		{"real/new.json", false},
		{"new/deeper/file", false},
		{".", false},
	}
	for _, c := range cases {
		p, err := containedPath(root, c.rel)
		if c.outside && err == nil {
			t.Errorf("%s: accepted as %s, want refused", c.rel, p)
		}
		if !c.outside && err != nil {
			t.Errorf("%s: refused: %v", c.rel, err)
		}
	}
	// The operation path keeps the leaf name, so removing a link removes the
	// link and not what it points to.
	p, err := containedPath(root, "in")
	if err != nil || p != filepath.Join(root, "in") {
		t.Fatalf("leaf link path = %q, %v", p, err)
	}
}

// C-09 for discovery: the manifest, specs_dir and each spec file are read
// only when they resolve inside the root. Each case has an inside control.
//
// @spec spec-release-gate
// @ac AC-20
func TestImplDiscoveryStaysInsideRoot(t *testing.T) {
	good := implSpec("spec-g", 1, [3]string{"AC-01", "{a: 1}", "{b: 1}"})
	setup := func(t *testing.T, inside bool, place func(root, target string)) (string, *fieldCheck) {
		t.Helper()
		root := implRoot(t)
		store := implRoot(t)
		if inside {
			store = filepath.Join(root, "store")
		}
		implWrite(t, store, map[string]string{"g.spec.yaml": good, "specter.yaml": implManifest, "specs/g.spec.yaml": good})
		place(root, store)
		return root, runFieldCheck(root, loadManifest(root))
	}
	refused := func(fc *fieldCheck, path string) bool {
		for _, d := range fc.discovery {
			if d.path == path && strings.Contains(d.cause, "outside the root") {
				return true
			}
		}
		return false
	}

	t.Run("spec-release-gate/AC-20/spec file linked outside is not read", func(t *testing.T) {
		place := func(root, store string) {
			implWrite(t, root, map[string]string{"specter.yaml": implManifest, "specs/a.spec.yaml": good})
			implSymlink(t, filepath.Join(store, "g.spec.yaml"), filepath.Join(root, "specs", "linked.spec.yaml"))
		}
		_, fc := setup(t, false, place)
		if !refused(fc, "specs/linked.spec.yaml") {
			t.Fatalf("outside link read: %+v", fc.discovery)
		}
		_, fc = setup(t, true, place)
		if len(fc.discovery) != 0 || len(fc.files) != 2 {
			t.Fatalf("control: files=%v discovery=%+v", fc.files, fc.discovery)
		}
	})
	t.Run("spec-release-gate/AC-20/specs dir linked outside is not walked", func(t *testing.T) {
		place := func(root, store string) {
			implWrite(t, root, map[string]string{"specter.yaml": implManifest})
			implSymlink(t, filepath.Join(store, "specs"), filepath.Join(root, "specs"))
		}
		_, fc := setup(t, false, place)
		if !refused(fc, "specs") {
			t.Fatalf("outside specs_dir walked: %+v", fc.discovery)
		}
		// Control: an inside link is not a boundary failure. Like the
		// product's filepath.Walk, the walk does not follow a linked root.
		_, fc = setup(t, true, place)
		if refused(fc, "specs") {
			t.Fatalf("control refused: %+v", fc.discovery)
		}
	})
	t.Run("spec-release-gate/AC-20/manifest linked outside is not read", func(t *testing.T) {
		place := func(root, store string) {
			implWrite(t, root, map[string]string{"specs/a.spec.yaml": good})
			implSymlink(t, filepath.Join(store, "specter.yaml"), filepath.Join(root, "specter.yaml"))
		}
		_, fc := setup(t, false, place)
		if !refused(fc, "specter.yaml") {
			t.Fatalf("outside manifest read: %+v", fc.discovery)
		}
		_, fc = setup(t, true, place)
		if len(fc.discovery) != 0 || len(fc.files) != 1 {
			t.Fatalf("control: files=%v discovery=%+v", fc.files, fc.discovery)
		}
	})
}
