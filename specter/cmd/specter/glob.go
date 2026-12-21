// Glob matching for test discovery (settings.tests_glob, --tests).
//
// filepath.Glob doesn't support `**` (recursive directory match). The
// natural form users write — `tests/**/*.py`, `internal/**/*_test.go` —
// silently fell through to walking the entire repo before this helper.
//
// matchGlob handles three wildcard forms:
//   - `*` matches any sequence within ONE path component (excluding `/`).
//   - `**` matches any number of path components (including zero).
//   - `?` matches exactly one character within a component.
//
// Anchored at the start of the path; trailing components must match.
//
// @spec spec-coverage
package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Hanalyx/specter/internal/pathmatch"
)

// testSelection is shared by the discovery walk and the watch event filter.
type testSelection struct {
	pattern  string
	excluded func(string, string) bool
}

func (s testSelection) skipDir(path, name string) bool {
	switch name {
	case ".git", "node_modules", "dist":
		return true
	}
	if s.pattern == "" {
		// A custom exclusion list replaces the defaults, but not the three skips above.
		return s.excluded(path, name)
	}
	// Explicit globs keep readable matches even under a manifest exclusion.
	return name == ".venv" || name == "venv" || name == "__pycache__"
}

func (s testSelection) matches(path string) bool {
	if s.pattern == "" {
		name := filepath.Base(path)
		if strings.HasPrefix(name, "test_") && strings.HasSuffix(name, ".py") {
			return true
		}
		for _, suffix := range testFileExts {
			if strings.HasSuffix(path, suffix) {
				return true
			}
		}
		return false
	}
	path = filepath.ToSlash(filepath.Clean(path))
	return matchGlob(s.pattern, path)
}

// Walk supplies directory metadata even when enumerating that directory failed.
// Default walks honor skipDir on either callback. Explicit globs additionally
// consult the manifest on read failure, leaving readable matches intact.
func walkMatchingFiles(root string, skipDir, skipUnreadable func(string, string) bool, match func(string, bool) bool) ([]string, error) {
	var files []string
	var firstErr error
	err := filepath.Walk(root, func(path string, entry os.FileInfo, err error) error {
		if entry != nil && entry.IsDir() && skipDir(path, entry.Name()) {
			return filepath.SkipDir
		}
		if err != nil {
			if entry != nil && entry.IsDir() && skipUnreadable != nil && skipUnreadable(path, entry.Name()) {
				return nil
			}
			if firstErr == nil {
				firstErr = err
			}
			// Keep walking so best-effort consumers retain readable siblings.
			return nil
		}
		if path == root && !entry.IsDir() {
			firstErr = &os.PathError{Op: "readdir", Path: path, Err: syscall.ENOTDIR}
		}
		if match(path, entry.IsDir()) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return files, err
	}
	return files, firstErr
}

// matchGlob reports whether path matches the glob pattern. Supports
// `*`, `**`, and `?`. Anchored at both ends. The rule is pathmatch.Glob,
// shared with the release gate's spec discovery.
func matchGlob(pattern, path string) bool {
	return pathmatch.Glob(pattern, path)
}
