// Glob matching for test discovery (settings.tests_glob, --tests).
//
// filepath.Glob doesn't support `**` (recursive directory match). The
// natural form users write — `tests/**/*.py`, `internal/**/*_test.go` —
// silently fell through to walking the entire repo before this helper.
//
// globMatchWalk walks `.` once, applying matchGlob to each file's relative
// path. Returns the sorted list of matching files. Skips standard noise
// dirs (.git, node_modules, dist, .venv).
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
	"slices"
	"strings"
	"syscall"

	"github.com/Hanalyx/specter/internal/pathmatch"
)

// globMatchWalk walks `.` and returns paths matching the given glob.
// Returns paths in sorted order. Empty result is a valid outcome —
// callers (e.g. coverage --strict) detect it and surface a warning.
func globMatchWalk(pattern string, excluded func(string, string) bool) ([]string, error) {
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "dist": true,
		".venv": true, "venv": true, "__pycache__": true,
	}
	files, err := walkMatchingFiles(".", func(_, name string) bool { return skipDirs[name] }, excluded, func(path string, isDir bool) bool {
		return !isDir && matchGlob(pattern, strings.TrimPrefix(path, "./"))
	})
	slices.Sort(files)
	return files, err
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
