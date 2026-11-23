package releasegate

import (
	"path/filepath"
	"strings"
)

// Inside reports whether path lies within root, or is root itself. Both must
// already be absolute and fully resolved (symbolic links evaluated), which is
// the caller's job. This is the lexical half of C-09's boundary: once links
// are resolved, a path is inside when no `..` step leads out of root.
func Inside(root, path string) bool {
	if !filepath.IsAbs(root) || !filepath.IsAbs(path) {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
