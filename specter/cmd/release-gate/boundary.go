package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Hanalyx/specter/internal/releasegate"
)

// boundaryFailure is one path under the project root that a child command
// could follow out of it, or that the check could not inspect (C-09).
type boundaryFailure struct {
	rel   string
	cause string
}

// scanBoundary walks the whole project root and inspects every entry with
// Lstat, as the interface's Boundary section requires before each child
// command starts.
//
// A path fails when it is a symbolic link that is dangling or resolves
// outside root, and also when the check cannot complete for it: a directory
// that cannot be listed (the root included), or an entry that cannot be
// inspected. An unchecked path could hide a link, so it is not treated as
// clear. The walk does not follow links, so nothing beneath a failing
// directory link is read, and a link that resolves inside root needs no
// descent because its target is walked where it lives.
//
// Skipped, as toolchain or not project content: every `node_modules` entry
// (directory or link) and every `.git` entry. exempt names root-relative
// paths that are outside the boundary by C-09, which is the candidate binary
// when it lives under root.
//
// root must be resolved.
func scanBoundary(root string, exempt map[string]bool) []boundaryFailure {
	var out []boundaryFailure
	fail := func(rel, cause string) { out = append(out, boundaryFailure{rel: rel, cause: cause}) }
	walkErr := filepath.WalkDir(root, func(abs string, d fs.DirEntry, err error) error {
		rel, relErr := filepath.Rel(root, abs)
		if relErr != nil {
			fail(abs, "path cannot be placed under the project root: "+relErr.Error())
			return nil
		}
		rel = filepath.ToSlash(rel)
		if err != nil {
			// WalkDir reports a directory it could not list after visiting
			// it, and a root it could not stat with a nil entry.
			fail(rel, "cannot be listed: "+causeOf(err))
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if abs == root {
			return nil
		}
		name := d.Name()
		if name == "node_modules" || name == ".git" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if exempt[rel] {
			return nil
		}
		info, err := os.Lstat(abs)
		if err != nil {
			fail(rel, "cannot be inspected: "+causeOf(err))
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return nil
		}
		target, err := filepath.EvalSymlinks(abs)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			fail(rel, "dangling link")
		case err != nil:
			fail(rel, "link cannot be resolved: "+causeOf(err))
		case !releasegate.Inside(root, target):
			fail(rel, "link resolves to "+target+", outside the project root")
		}
		return nil
	})
	if walkErr != nil {
		fail(".", "check did not complete: "+walkErr.Error())
	}
	return out
}

// parentManifest is the Boundary section's manifest rule. The product's
// findManifest (cmd/specter/main.go) starts at its working directory and
// loads the first specter.yaml it finds walking up, so when the project root
// has none, a child command would load one from outside the root. It returns
// that path's failure, or nothing when the root has its own manifest or no
// parent holds one.
//
// It only checks existence, with the same os.Stat the product uses, and never
// reads the file. The product's starting point is the child's working
// directory, which the gate sets to the resolved root.
func parentManifest(root string) []boundaryFailure {
	_, err := os.Lstat(filepath.Join(root, manifestFile))
	if err == nil {
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return []boundaryFailure{{rel: manifestFile, cause: "cannot be inspected: " + causeOf(err)}}
	}
	for dir := filepath.Dir(root); ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, manifestFile)
		if _, err := os.Stat(candidate); err == nil {
			return []boundaryFailure{{rel: manifestFile, cause: "the project root has none, and the product would load " +
				candidate + " from a parent directory"}}
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
	}
}
