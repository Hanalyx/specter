// Package pathmatch holds the path-matching rules that spec discovery and
// test discovery share: the `**`-aware glob of settings.tests_glob and the
// per-pattern settings.exclude decision of spec-manifest C-29.
//
// Pure functions on strings. No I/O. cmd/specter and cmd/release-gate both
// call these, so the product and the release gate cannot disagree about
// which directory a pattern excludes.
//
// @spec spec-manifest
package pathmatch

import (
	"path/filepath"
	"strings"
)

// Glob reports whether path matches the glob pattern, anchored at both ends.
//
//   - `*` matches any sequence within ONE path component (excluding `/`).
//   - `**` matches any number of path components (including zero).
//   - `?` matches exactly one character within a component.
//
// Both pattern and path are split on `/` and walked in parallel; a `**`
// segment recurses on every possible "consume zero or more components"
// choice.
func Glob(pattern, path string) bool {
	return matchParts(strings.Split(pattern, "/"), strings.Split(path, "/"))
}

func matchParts(pat, path []string) bool {
	for len(pat) > 0 {
		head := pat[0]
		if head == "**" {
			// `**` consumes zero or more path components. Try each tail
			// position; succeed if any matches the remaining pattern.
			rest := pat[1:]
			for i := 0; i <= len(path); i++ {
				if matchParts(rest, path[i:]) {
					return true
				}
			}
			return false
		}
		if len(path) == 0 {
			return false
		}
		if !matchSegment(head, path[0]) {
			return false
		}
		pat = pat[1:]
		path = path[1:]
	}
	return len(path) == 0
}

// matchSegment matches one pattern segment (no `/`) against one path
// segment, with filepath.Match's per-segment semantics. A syntax error is a
// no-match.
func matchSegment(pat, segment string) bool {
	ok, err := filepath.Match(pat, segment)
	if err != nil {
		return false
	}
	return ok
}

// ExcludePattern reports whether one settings.exclude pattern excludes the
// directory at relPath (relative to the walk root, leading "./" stripped)
// whose own name is dirName.
//
// Per C-29 the dispatch is on the pattern's own characters:
//   - A pattern with a glob metacharacter (`*`, `?`) matches relPath via Glob.
//   - Any other pattern matches the directory name exactly, which keeps
//     `node_modules`, `dist` and `vendor` working as they always have.
//
// Square brackets are deliberately not metacharacters here. They are rare in
// exclude lists, and the simple name-or-path split matters more than the
// full glob alphabet.
func ExcludePattern(pattern, relPath, dirName string) bool {
	if strings.ContainsAny(pattern, "*?") {
		return Glob(pattern, relPath)
	}
	return pattern == dirName
}
