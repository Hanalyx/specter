// @spec spec-system
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Hanalyx/specter/internal/parser"
)

const systemFoundationFile = "spec-system.spec.yaml"

// This is a repository check. Adopter workspaces have their own linking conventions.
func missingFoundationLinks(t *testing.T, root string, filenames ...string) []string {
	t.Helper()
	var missing []string
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".spec.yaml") || path == systemFoundationFile || path == "spec-security.spec.yaml" {
			return nil
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			return err
		}
		spec := parser.ParseSpec(string(data))
		if !spec.OK {
			return fmt.Errorf("%s: %v", path, spec.Errors)
		}
		for _, filename := range filenames {
			if !slices.Contains(spec.Value.Context.RelatedSpecs, filename) {
				missing = append(missing, path+" missing "+filename)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return missing
}

func writeSystemLinkFixture(t *testing.T, root, id, link string) {
	t.Helper()
	sample := systemSample(id, "AC-01")
	if link != "" {
		sample = strings.Replace(sample, "  context:\n", "  context:\n    related_specs: ["+link+"]\n", 1)
	}
	writeRawFile(t, root, id+".spec.yaml", sample)
}

func assertSystemLinks(t *testing.T, root string, want ...string) {
	t.Helper()
	if got := missingFoundationLinks(t, root, systemFoundationFile); !slices.Equal(got, want) {
		t.Errorf("missing links %v, want %v", got, want)
	}
}

// @ac AC-03
func TestSystemFoundationStructure(t *testing.T) {
	t.Run("spec-system/AC-03", func(t *testing.T) {
		dir := t.TempDir()
		data, err := os.ReadFile(filepath.Join("../../specs", systemFoundationFile))
		if err != nil {
			t.Fatal(err)
		}
		writeSpec(t, dir, systemFoundationFile, string(data))
		for _, command := range []string{"parse", "check"} {
			output, code := runCLI(t, dir, command)
			if code != 0 || strings.Contains(output, "orphan_constraint") {
				t.Fatalf("%s exit %d: %s", command, code, output)
			}
		}
	})
}

// @ac AC-04
func TestSystemRepositoryLinks(t *testing.T) {
	t.Run("spec-system/AC-04", func(t *testing.T) {
		assertSystemLinks(t, "../../specs")
		root := t.TempDir()
		for _, id := range []string{"alpha", "beta"} {
			writeSystemLinkFixture(t, root, id, systemFoundationFile)
		}
		assertSystemLinks(t, root)
	})
}

// @ac AC-05
func TestSystemExactFilename(t *testing.T) {
	t.Run("spec-system/AC-05", func(t *testing.T) {
		root := t.TempDir()
		writeSystemLinkFixture(t, root, "alpha", systemFoundationFile)
		assertSystemLinks(t, root)
		for _, link := range []string{"", "spec-system"} {
			writeSystemLinkFixture(t, root, "alpha", link)
			assertSystemLinks(t, root, "alpha.spec.yaml missing "+systemFoundationFile)
		}
	})
}

// @ac AC-06
func TestSystemDiscoversNewComponent(t *testing.T) {
	t.Run("spec-system/AC-06", func(t *testing.T) {
		root := t.TempDir()
		writeSystemLinkFixture(t, root, "alpha", systemFoundationFile)
		assertSystemLinks(t, root)
		writeSystemLinkFixture(t, root, "new", "")
		assertSystemLinks(t, root, "new.spec.yaml missing "+systemFoundationFile)
	})
}

// @ac AC-07
func TestSystemExemptsFoundations(t *testing.T) {
	t.Run("spec-system/AC-07", func(t *testing.T) {
		root := t.TempDir()
		for _, id := range []string{"spec-system", "spec-security"} {
			writeSystemLinkFixture(t, root, id, "")
		}
		writeSystemLinkFixture(t, root, "alpha", systemFoundationFile)
		assertSystemLinks(t, root)
		writeSystemLinkFixture(t, root, "alpha", "")
		assertSystemLinks(t, root, "alpha.spec.yaml missing "+systemFoundationFile)
	})
}
