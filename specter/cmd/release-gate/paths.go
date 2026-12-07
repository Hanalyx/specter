package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Hanalyx/specter/internal/releasegate"
)

// errOutside marks a path that resolves outside its root.
var errOutside = errors.New("resolves outside the root")

// boundaryError says which path left the root and where it resolved.
type boundaryError struct {
	rel    string
	target string
	cause  error
}

func (e *boundaryError) Error() string { return e.rel + ": " + e.Cause() }

// Cause is the failure without the path, for the `boundary: <path>: <cause>`
// line and for lines that name the path themselves.
func (e *boundaryError) Cause() string {
	if errors.Is(e.cause, errOutside) {
		return fmt.Sprintf("resolves to %s, outside the root", e.target)
	}
	return fmt.Sprintf("cannot be resolved: %v", e.cause)
}

// boundaryCause returns the cause of a containedPath error.
func boundaryCause(err error) string {
	var be *boundaryError
	if errors.As(err, &be) {
		return be.Cause()
	}
	return err.Error()
}

func (e *boundaryError) Unwrap() error { return e.cause }

// resolveRoot makes dir absolute and evaluates its symbolic links, so every
// later containment test compares resolved paths with a resolved root.
func resolveRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", abs)
	}
	return real, nil
}

// containedPath is C-09's boundary for one path under root, which must
// already be resolved. It resolves the path's parent directory chain,
// following links at every level, through the deepest ancestor that exists,
// and requires the result to lie inside root. When the path itself exists, it
// also resolves the path and requires that inside root, so a link at the leaf
// cannot point out either. A dangling link is refused.
//
// The returned path is the parent chain resolved with the final name kept as
// written. Removing it removes a link and not the link's target, and every
// read, write and runner start goes through it.
func containedPath(root, rel string) (string, error) {
	lexical := filepath.Join(root, filepath.FromSlash(rel))
	if lexical == root {
		// specs_dir "." names the root itself, which is resolved already.
		return root, nil
	}
	parent, err := resolveExisting(filepath.Dir(lexical))
	if err != nil {
		return "", &boundaryError{rel: rel, cause: err}
	}
	if !releasegate.Inside(root, parent) {
		return "", &boundaryError{rel: rel, target: parent, cause: errOutside}
	}
	op := filepath.Join(parent, filepath.Base(lexical))
	if _, err := os.Lstat(op); err == nil {
		full, err := filepath.EvalSymlinks(op)
		if err != nil {
			return "", &boundaryError{rel: rel, cause: err}
		}
		if !releasegate.Inside(root, full) {
			return "", &boundaryError{rel: rel, target: full, cause: errOutside}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", &boundaryError{rel: rel, cause: err}
	}
	return op, nil
}

// resolveExisting evaluates the links of the deepest existing ancestor of p
// and appends the components that do not exist yet.
func resolveExisting(p string) (string, error) {
	var missing []string
	cur := p
	for {
		_, err := os.Lstat(cur)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("no existing ancestor of %s", p)
		}
		missing = append([]string{filepath.Base(cur)}, missing...)
		cur = parent
	}
	real, err := filepath.EvalSymlinks(cur)
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{real}, missing...)...), nil
}
