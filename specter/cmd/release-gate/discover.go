package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/Hanalyx/specter/internal/pathmatch"
	"github.com/Hanalyx/specter/internal/releasegate"
)

const (
	manifestFile = "specter.yaml"
	specFileExt  = ".spec.yaml"
)

// loadedManifest is the project manifest as the product's own loader reads it.
// present is false when the project root has no specter.yaml, in which case m
// holds the product defaults. err is set when the file exists and cannot be
// read inside the root, or the product rejects it.
type loadedManifest struct {
	m       *manifest.Manifest
	present bool
	err     error
}

// loadManifest reads specter.yaml at the project root only (C-09) and parses
// it with manifest.ParseManifest, the loader every product command uses.
func loadManifest(root string) loadedManifest {
	path, err := containedPath(root, manifestFile)
	if err != nil {
		return loadedManifest{m: manifest.Defaults(), present: true, err: errors.New("not read: " + boundaryCause(err))}
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return loadedManifest{m: manifest.Defaults()}
	}
	if err != nil {
		return loadedManifest{m: manifest.Defaults(), present: true, err: err}
	}
	m, err := manifest.ParseManifest(string(data))
	if err != nil {
		return loadedManifest{m: manifest.Defaults(), present: true, err: err}
	}
	return loadedManifest{m: m, present: true}
}

// discoveryFailure is one C-01 failure: a path that could not be enumerated,
// read or parsed.
type discoveryFailure struct {
	path  string
	cause string
}

// fieldCheck is the outcome of the structural field check.
type fieldCheck struct {
	files     []string
	fields    []releasegate.FieldFailure
	discovery []discoveryFailure
	// specs maps each enumerated spec id to its AC ids, for the coverage
	// completeness test of C-06.
	specs map[string][]string
}

func (fc *fieldCheck) addDiscovery(path, cause string) {
	fc.discovery = append(fc.discovery, discoveryFailure{path: path, cause: cause})
}

// runFieldCheck enumerates the project's spec files and checks every AC.
//
// The walk mirrors discoverSpecs in cmd/specter/main.go, which `parse`,
// `check` and `coverage` call: the root is settings.specs_dir (or the project
// root when there is no manifest), directories the manifest excludes are
// skipped through the same per-pattern decision (pathmatch.ExcludePattern),
// and paths under testdata or tests/fixtures are skipped. The product walk
// ignores walk errors; this one reports each of them, because C-01 makes an
// unreadable directory a failure rather than a silently smaller set. Every
// path it reads is held inside the project root (C-09).
func runFieldCheck(root string, lm loadedManifest) *fieldCheck {
	fc := &fieldCheck{specs: map[string][]string{}}
	if lm.err != nil {
		fc.addDiscovery(manifestFile, lm.err.Error())
		return fc
	}

	walkRoot := "."
	if lm.present {
		walkRoot = lm.m.SpecsDir()
	}
	excludes := lm.m.ExcludePatterns()

	absWalkRoot, err := containedPath(root, filepath.ToSlash(walkRoot))
	if err != nil {
		fc.addDiscovery(slashRel(walkRoot), "specs directory not read: "+boundaryCause(err))
		return fc
	}
	info, err := os.Stat(absWalkRoot)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fc.addDiscovery(slashRel(walkRoot), "specs directory does not exist")
		return fc
	case err != nil:
		fc.addDiscovery(slashRel(walkRoot), "cannot read specs directory: "+causeOf(err))
		return fc
	case !info.IsDir():
		fc.addDiscovery(slashRel(walkRoot), "specs directory is not a directory")
		return fc
	}

	_ = filepath.WalkDir(absWalkRoot, func(abs string, d fs.DirEntry, err error) error {
		rel := walkRel(walkRoot, absWalkRoot, abs)
		if err != nil {
			fc.addDiscovery(slashRel(rel), "cannot read: "+causeOf(err))
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			// The product walks specs_dir as written, so the root's name is
			// the base of that string ("." with no manifest), not the base of
			// the absolute path.
			name := d.Name()
			if abs == absWalkRoot {
				name = filepath.Base(walkRoot)
			}
			if excludesDir(excludes, rel, name) {
				return filepath.SkipDir
			}
			if strings.HasPrefix(rel, filepath.Join("tests", "fixtures")) || strings.HasPrefix(rel, "testdata") {
				return filepath.SkipDir
			}
		}
		if strings.HasSuffix(rel, specFileExt) {
			fc.files = append(fc.files, slashRel(rel))
		}
		return nil
	})

	sort.Strings(fc.files)
	if len(fc.files) == 0 && len(fc.discovery) == 0 {
		fc.addDiscovery(slashRel(walkRoot), "no *"+specFileExt+" files found")
	}
	for _, f := range fc.files {
		checkSpecFile(root, f, fc)
	}
	releasegate.SortFieldFailures(fc.fields)
	sort.SliceStable(fc.discovery, func(i, j int) bool { return fc.discovery[i].path < fc.discovery[j].path })
	return fc
}

// walkRel rebuilds the path the product's walk would see. The product walks
// specs_dir relative to the project root, so its paths start with the
// specs_dir string as written, cleaned for every entry below the root.
func walkRel(walkRoot, absWalkRoot, abs string) string {
	if abs == absWalkRoot {
		return strings.TrimPrefix(walkRoot, "./")
	}
	sub, err := filepath.Rel(absWalkRoot, abs)
	if err != nil {
		return abs
	}
	return filepath.Join(walkRoot, sub)
}

// excludesDir is the loop of cmd/specter's manifestExcludesDir over the
// shared per-pattern decision. The loop stays a copy because spec-manifest
// AC-66 requires manifestExcludesDir in cmd/specter to be its only owner
// there; the decision each iteration makes is the shared one.
func excludesDir(patterns []string, path, name string) bool {
	rel := filepath.ToSlash(strings.TrimPrefix(path, "./"))
	for _, p := range patterns {
		if pathmatch.ExcludePattern(p, rel, name) {
			return true
		}
	}
	return false
}

// checkSpecFile reads one spec file inside the root and records its C-01 and
// C-02 failures.
func checkSpecFile(root, rel string, fc *fieldCheck) {
	path, err := containedPath(root, rel)
	if err != nil {
		fc.addDiscovery(rel, "not read: "+boundaryCause(err))
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fc.addDiscovery(rel, "cannot read file: "+causeOf(err))
		return
	}
	r := releasegate.CheckSpec(rel, data)
	for _, p := range r.Problems {
		fc.addDiscovery(rel, p)
	}
	fc.fields = append(fc.fields, r.Fields...)
	if len(r.Problems) == 0 && r.SpecID != "" {
		fc.specs[r.SpecID] = r.ACIDs
	}
}

// slashRel renders a root-relative path with forward slashes.
func slashRel(p string) string {
	p = filepath.ToSlash(p)
	if p == "" {
		return "."
	}
	return p
}

// causeOf strips the path from a *PathError, which the line already names.
func causeOf(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
