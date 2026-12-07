// @spec spec-security
package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const securityFilename = "spec-security.spec.yaml"

// @ac AC-02
func TestSecurityFoundationStructure(t *testing.T) {
	t.Run("spec-security/AC-02", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join("../../specs", securityFilename))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		writeSpec(t, dir, securityFilename, string(data))
		for _, cmd := range []string{"parse", "check"} {
			out, code := runCLI(t, dir, cmd)
			if code != 0 || strings.Contains(out, "orphan_constraint") {
				t.Fatalf("%s exit %d: %s", cmd, code, out)
			}
		}
	})
}

// @ac AC-03
func TestSecurityRepositoryLinks(t *testing.T) {
	t.Run("spec-security/AC-03", func(t *testing.T) {
		root := t.TempDir()
		for _, id := range []string{"alpha", "beta"} {
			writeSystemLinkFixture(t, root, id, systemFoundationFile+", "+securityFilename)
		}
		for _, id := range []string{"spec-system", "spec-security"} {
			writeSystemLinkFixture(t, root, id, "")
		}
		for _, dir := range []string{"../../specs", root} {
			if missing := missingFoundationLinks(t, dir, systemFoundationFile, securityFilename); len(missing) != 0 {
				t.Errorf("%s: %v", dir, missing)
			}
		}
	})
}

// @ac AC-04
func TestSecurityExactFilename(t *testing.T) {
	t.Run("spec-security/AC-04", func(t *testing.T) {
		for _, tc := range []struct{ links, missing string }{
			{systemFoundationFile, securityFilename},
			{systemFoundationFile + ", spec-security", securityFilename},
			{securityFilename, systemFoundationFile},
			{securityFilename + ", spec-system", systemFoundationFile},
		} {
			root := t.TempDir()
			writeSystemLinkFixture(t, root, "alpha", tc.links)
			want := []string{"alpha.spec.yaml missing " + tc.missing}
			if got := missingFoundationLinks(t, root, systemFoundationFile, securityFilename); !slices.Equal(got, want) {
				t.Errorf("links %q: got %v, want %v", tc.links, got, want)
			}
		}
	})
}
