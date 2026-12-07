// @spec spec-manifest
package main

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestStarterEvidencePolicy(t *testing.T) {
	// @ac AC-83
	t.Run("spec-manifest/AC-83/stock templates omit evidence policy", func(t *testing.T) {
		for _, name := range []string{"api-endpoint", "service", "auth", "data-model"} {
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				if out, code := runCLI(t, dir, "init", "--template", name); code != 0 {
					t.Fatalf("init: exit %d: %s", code, out)
				}
				rel := filepath.Join("specs", name+".spec.yaml")
				raw, err := os.ReadFile(filepath.Join(dir, rel))
				if err != nil {
					t.Fatal(err)
				}
				var authored struct {
					Spec struct {
						Constraints []map[string]any `yaml:"constraints"`
					} `yaml:"spec"`
				}
				if err := yaml.Unmarshal(raw, &authored); err != nil {
					t.Fatal(err)
				}
				if len(authored.Spec.Constraints) == 0 {
					t.Fatal("starter has no constraints")
				}
				for _, c := range authored.Spec.Constraints {
					for _, key := range []string{"evidence_required", "evidence_waiver_reason"} {
						if v, present := c[key]; present {
							t.Errorf("starter %s constraint %v declares %s=%v", name, c["id"], key, v)
						}
					}
				}
				if out, code := runCLI(t, dir, "parse", rel); code != 0 {
					t.Errorf("generated spec: exit %d: %s", code, out)
				}
			})
		}
	})
}
