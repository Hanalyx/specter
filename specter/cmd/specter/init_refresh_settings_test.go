// init_refresh_settings_test.go -- `specter init --refresh` keeps the
// settings block as the manifest declared it.
//
// @spec spec-manifest
package main

import (
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// paySpec is the one-criterion Tier 2 spec the refresh criteria use.
const paySpec = `spec:
  id: pay
  version: "1.0.0"
  status: approved
  tier: 2
  context:
    system: Fixture
  objective:
    summary: Fixture.
  constraints:
    - id: C-01
      description: Pay MUST work.
  acceptance_criteria:
    - id: AC-01
      description: Pay works.
      references_constraints: ["C-01"]
`

// refreshManifest returns a manifest with an empty default domain and the
// given settings block, written as indented YAML lines under `settings:`.
func refreshManifest(settings string) string {
	return "schema_version: 1\nsystem:\n  name: refresh-ws\ndomains:\n  default:\n    specs: []\nsettings:\n" + settings
}

// parseManifestMap decodes manifest text into a generic YAML mapping.
func parseManifestMap(t *testing.T, text string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal([]byte(text), &m); err != nil {
		t.Fatalf("parse manifest: %v\n%s", err, text)
	}
	return m
}

// yamlMapping returns m[key] as a mapping, failing when it is absent or not a
// mapping.
func yamlMapping(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	v, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("%s is %#v, want a mapping", key, m[key])
	}
	return v
}

// refreshOnce writes the pay workspace with the given manifest, runs
// `init --refresh`, and returns the parsed manifest before and after.
func refreshOnce(t *testing.T, manifest string) (dir string, before, after map[string]any) {
	t.Helper()
	dir = t.TempDir()
	writeSpec(t, dir, "pay.spec.yaml", paySpec)
	writeResultsJSON(t, dir, `{"results": []}`)
	writeManifestRaw(t, dir, manifest)
	before = parseManifestMap(t, manifest)

	out, errOut, code := runCLISplit(t, dir, "init", "--refresh")
	if code != 0 {
		t.Fatalf("init --refresh exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	written := readManifest(t, dir)
	after = parseManifestMap(t, written)

	specs := yamlMapping(t, yamlMapping(t, after, "domains"), "default")["specs"]
	if !reflect.DeepEqual(specs, []any{"pay"}) {
		t.Errorf("domains.default.specs after refresh = %#v, want [pay]\nmanifest:\n%s", specs, written)
	}
	return dir, before, after
}

// sameSettings asserts that the parsed settings mapping did not change.
func sameSettings(t *testing.T, before, after map[string]any) {
	t.Helper()
	if !reflect.DeepEqual(after["settings"], before["settings"]) {
		t.Errorf("settings after refresh = %#v, want the declared %#v", after["settings"], before["settings"])
	}
}

// @ac AC-90
func TestInitRefreshKeepsDeclaredCoverageThresholds(t *testing.T) {
	t.Run("spec-manifest/AC-90/zero_only keeps tier2 zero", func(t *testing.T) {
		dir, before, after := refreshOnce(t, refreshManifest("  coverage:\n    tier2: 0\n"))
		sameSettings(t, before, after)
		want := map[string]any{"coverage": map[string]any{"tier2": 0}}
		if !reflect.DeepEqual(after["settings"], want) {
			t.Errorf("settings after refresh = %#v, want %#v", after["settings"], want)
		}

		out, errOut, code := runCLISplit(t, dir, "coverage", "--json")
		if code != 0 {
			t.Errorf("coverage --json after refresh exit %d, want 0\nstderr:\n%s", code, errOut)
		}
		entries, ok := evidenceDoc(t, out)["entries"].([]any)
		if !ok || len(entries) != 1 {
			t.Fatalf("coverage --json entries = %#v, want one entry for pay\n%s", entries, out)
		}
		entry, _ := entries[0].(map[string]any)
		if entry["spec_id"] != "pay" {
			t.Errorf("coverage entry spec_id = %#v, want pay", entry["spec_id"])
		}
		if entry["threshold"] != float64(0) {
			t.Errorf("pay threshold = %#v, want 0", entry["threshold"])
		}
		if entry["passes_threshold"] != true {
			t.Errorf("pay passes_threshold = %#v, want true", entry["passes_threshold"])
		}
	})

	t.Run("spec-manifest/AC-90/zero_and_tier3 keeps both thresholds", func(t *testing.T) {
		_, before, after := refreshOnce(t, refreshManifest("  strictness: threshold\n  coverage:\n    tier2: 0\n    tier3: 50\n"))
		sameSettings(t, before, after)
		settings := yamlMapping(t, after, "settings")
		want := map[string]any{"tier2": 0, "tier3": 50}
		if !reflect.DeepEqual(settings["coverage"], want) {
			t.Errorf("settings.coverage after refresh = %#v, want %#v", settings["coverage"], want)
		}
	})

	t.Run("spec-manifest/AC-90/control_no_tier2 adds no tier keys", func(t *testing.T) {
		_, before, after := refreshOnce(t, refreshManifest("  strictness: annotation\n  coverage:\n    tier1: 100\n"))
		sameSettings(t, before, after)
		coverage := yamlMapping(t, yamlMapping(t, after, "settings"), "coverage")
		want := map[string]any{"tier1": 100}
		if !reflect.DeepEqual(coverage, want) {
			t.Errorf("settings.coverage after refresh = %#v, want %#v", coverage, want)
		}
		for _, key := range []string{"tier2", "tier3"} {
			if _, ok := coverage[key]; ok {
				t.Errorf("settings.coverage gained undeclared key %s: %#v", key, coverage)
			}
		}
	})
}

// @ac AC-91
func TestInitRefreshAddsNoStrictness(t *testing.T) {
	t.Run("spec-manifest/AC-91/no_strictness stays without strictness", func(t *testing.T) {
		_, before, after := refreshOnce(t, refreshManifest("  coverage:\n    tier2: 0\n"))
		sameSettings(t, before, after)
		settings := yamlMapping(t, after, "settings")
		if v, ok := settings["strictness"]; ok {
			t.Errorf("settings.strictness = %#v after refresh, want no key", v)
		}
	})

	t.Run("spec-manifest/AC-91/block_no_strictness stays without strictness", func(t *testing.T) {
		dir, before, after := refreshOnce(t, refreshManifest("  annotation:\n    permissive: true\n"))
		sameSettings(t, before, after)
		settings := yamlMapping(t, after, "settings")
		if v, ok := settings["strictness"]; ok {
			t.Errorf("settings.strictness = %#v after refresh, want no key", v)
		}
		wantBlock := map[string]any{"permissive": true}
		if !reflect.DeepEqual(settings["annotation"], wantBlock) {
			t.Errorf("settings.annotation after refresh = %#v, want %#v", settings["annotation"], wantBlock)
		}

		_, errOut, code := runCLISplit(t, dir, "check")
		if code != 0 {
			t.Errorf("check after refresh exit %d, want 0\nstderr:\n%s", code, errOut)
		}
		if strings.Contains(errOut, "annotation_conflict") {
			t.Errorf("check after refresh reports annotation_conflict:\n%s", errOut)
		}
	})

	// Positive control for the stderr check above: with both keys declared,
	// check does report the conflict, so its absence is meaningful.
	t.Run("spec-manifest/AC-91/control check reports a declared conflict", func(t *testing.T) {
		dir := t.TempDir()
		writeSpec(t, dir, "pay.spec.yaml", paySpec)
		writeManifestRaw(t, dir, refreshManifest("  strictness: threshold\n  annotation:\n    permissive: true\n"))
		_, errOut, code := runCLISplit(t, dir, "check")
		if code != 0 {
			t.Errorf("check exit %d, want 0\nstderr:\n%s", code, errOut)
		}
		if !strings.Contains(errOut, "warn [annotation_conflict] settings.strictness: threshold is ignored") {
			t.Errorf("check with both keys declared did not report annotation_conflict:\n%s", errOut)
		}
	})

	t.Run("spec-manifest/AC-91/control_declared keeps annotation strictness", func(t *testing.T) {
		_, before, after := refreshOnce(t, refreshManifest("  strictness: annotation\n  coverage:\n    tier1: 100\n"))
		sameSettings(t, before, after)
		settings := yamlMapping(t, after, "settings")
		if settings["strictness"] != "annotation" {
			t.Errorf("settings.strictness after refresh = %#v, want annotation", settings["strictness"])
		}
	})
}

// anchorManifest returns a demo manifest whose remaining top-level lines are
// given in flow style.
func anchorManifest(rest string) string {
	return "schema_version: 1\nsystem:\n  name: demo\n" + rest + "\n"
}

// anchorWorkspace writes specs pay and auth1 and the given manifest.
func anchorWorkspace(t *testing.T, manifest string) string {
	t.Helper()
	dir := t.TempDir()
	writeSpec(t, dir, "pay.spec.yaml", paySpec)
	writeSpec(t, dir, "auth1.spec.yaml", strings.Replace(paySpec, "id: pay", "id: auth1", 1))
	writeManifestRaw(t, dir, manifest)
	return dir
}

// @ac AC-97
func TestInitRefreshRefusesSharedDefault(t *testing.T) {
	const tail = "; refresh cannot edit it safely, so edit domains.default.specs by hand"
	refused := []struct{ name, rest, at string }{
		{"anchored_default", "domains: {default: &d {specs: []}, auth: *d}", "domains.default"},
		{"alias_default", "domains: {auth: &a {specs: []}, default: *a}", "domains.default"},
		{"anchored_specs", "domains: {default: {specs: &s []}, auth: {specs: *s}}", "domains.default.specs"},
		{"anchored_domains", "domains: &doms {default: {specs: []}}", "domains"},
	}
	for _, tc := range refused {
		for _, args := range [][]string{{"init", "--refresh"}, {"init", "--refresh", "--dry-run"}} {
			t.Run("spec-manifest/AC-97/"+tc.name+"/"+strings.Join(args[1:], " "), func(t *testing.T) {
				manifest := anchorManifest(tc.rest)
				dir := anchorWorkspace(t, manifest)
				out, errOut, code := runCLISplit(t, dir, args...)
				if code != 1 {
					t.Errorf("%v exit %d, want 1\nstdout:\n%s\nstderr:\n%s", args, code, out, errOut)
				}
				if out != "" {
					t.Errorf("%v stdout = %q, want empty", args, out)
				}
				want := []string{"error: specter.yaml uses a YAML anchor or alias at " + tc.at + tail}
				if got := outputLines(errOut); !reflect.DeepEqual(got, want) {
					t.Errorf("%v stderr lines = %q, want %q", args, got, want)
				}
				if after := readManifest(t, dir); after != manifest {
					t.Errorf("specter.yaml changed:\nbefore:\n%s\nafter:\n%s", manifest, after)
				}
			})
		}
	}

	t.Run("spec-manifest/AC-97/control_no_anchor", func(t *testing.T) {
		dir := anchorWorkspace(t, anchorManifest("domains: {default: {specs: []}, auth: {specs: [auth1]}}"))
		out, errOut, code := runCLISplit(t, dir, "init", "--refresh")
		if code != 0 {
			t.Fatalf("init --refresh exit %d, want 0\nstderr:\n%s", code, errOut)
		}
		if got := strings.TrimSuffix(out, "\n"); got != "updated specter.yaml: +1 added, -0 removed" {
			t.Errorf("stdout = %q, want the +1 added line", out)
		}
		domains := yamlMapping(t, parseManifestMap(t, readManifest(t, dir)), "domains")
		if got := yamlMapping(t, domains, "default")["specs"]; !reflect.DeepEqual(got, []any{"pay"}) {
			t.Errorf("default specs = %#v, want [pay]", got)
		}
		if got := yamlMapping(t, domains, "auth")["specs"]; !reflect.DeepEqual(got, []any{"auth1"}) {
			t.Errorf("auth specs = %#v, want [auth1]", got)
		}
	})

	t.Run("spec-manifest/AC-97/control_anchor_elsewhere", func(t *testing.T) {
		dir := anchorWorkspace(t, anchorManifest("domains: {default: {specs: []}}\nsettings: {coverage: &c {tier2: 0}}"))
		out, errOut, code := runCLISplit(t, dir, "init", "--refresh")
		if code != 0 {
			t.Fatalf("init --refresh exit %d, want 0\nstderr:\n%s", code, errOut)
		}
		if got := strings.TrimSuffix(out, "\n"); got != "updated specter.yaml: +2 added, -0 removed" {
			t.Errorf("stdout = %q, want the +2 added line", out)
		}
		m := parseManifestMap(t, readManifest(t, dir))
		if got := yamlMapping(t, yamlMapping(t, m, "domains"), "default")["specs"]; !reflect.DeepEqual(got, []any{"auth1", "pay"}) {
			t.Errorf("default specs = %#v, want [auth1 pay]", got)
		}
		if got := yamlMapping(t, m, "settings")["coverage"]; !reflect.DeepEqual(got, map[string]any{"tier2": 0}) {
			t.Errorf("settings.coverage = %#v, want {tier2: 0}", got)
		}
		if _, errOut, code := runCLISplit(t, dir, "check"); code != 0 {
			t.Errorf("check exit %d, want 0\nstderr:\n%s", code, errOut)
		}
	})
}

// @ac AC-98
func TestRefreshKeepsEmptyCustomList(t *testing.T) {
	t.Run("spec-manifest/AC-98/empty and populated custom domains", func(t *testing.T) {
		dir := anchorWorkspace(t, anchorManifest("domains: {default: {specs: []}, other: {specs: []}, auth: {specs: [auth1]}}"))
		out, errOut, code := runCLISplit(t, dir, "init", "--refresh")
		if code != 0 {
			t.Fatalf("refresh exit %d: %s %s", code, out, errOut)
		}
		domains := yamlMapping(t, parseManifestMap(t, readManifest(t, dir)), "domains")
		want := map[string]any{
			"default": map[string]any{"specs": []any{"pay"}},
			"other":   map[string]any{"specs": []any{}},
			"auth":    map[string]any{"specs": []any{"auth1"}},
		}
		if !reflect.DeepEqual(domains, want) {
			t.Errorf("domains = %#v, want %#v", domains, want)
		}
	})
}

// @ac AC-90
func TestInitRefreshCanonicalManifestBytes(t *testing.T) {
	t.Run("spec-manifest/AC-90/only the default registration changes", func(t *testing.T) {
		// Use the four-space layout written by init. Include user settings
		// and a second domain on opposite sides of the edited registration.
		const prefix = `schema_version: 1
system:
    name: refresh-ws
settings:
    coverage:
        tier2: 0 # custom threshold
domains:
    default:
        specs:
            - `
		const suffix = `
    custom:
        specs: []
`
		dir, _, _ := refreshOnce(t, prefix+"gone"+suffix)
		got := readManifest(t, dir)
		want := prefix + "pay" + suffix
		if got != want {
			t.Fatalf("refreshed manifest changed outside the default spec ID:\nwant:\n%s\ngot:\n%s", want, got)
		}
	})
}
