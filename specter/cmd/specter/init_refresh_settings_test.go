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
