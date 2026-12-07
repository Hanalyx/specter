package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Hanalyx/specter/internal/manifest"
	"github.com/fsnotify/fsnotify"
)

// The workspace and the configured spec root can overlap. Keep one fsnotify
// watch per directory while retaining which files it should listen for.
type watchDirectory struct {
	tests          []testSelection
	workspaceSpecs bool
	specs          bool
	specAncestor   bool
}

// fsnotify watches one directory at a time. Keep the selected file names so
// a removal can be classified after the path has disappeared.
type watchTree struct {
	watcher        *fsnotify.Watcher
	selections     []testSelection
	workspaceSpecs testSelection
	specRoot       string
	dirs           map[string]watchDirectory
	files          map[string]bool
}

func (t *watchTree) configure(m *manifest.Manifest) {
	patterns := m.ExcludePatterns()
	excluded := func(path, name string) bool {
		return manifestExcludesDir(patterns, filepath.ToSlash(path), name)
	}
	t.workspaceSpecs = testSelection{excluded: excluded}
	globs := m.Settings.TestsGlob
	if len(globs) == 0 {
		globs = []string{""}
	} else {
		// Preserve the workspace spec scope's directory skips in explicit-glob mode.
		t.workspaceSpecs.pattern = "*"
	}
	t.selections = nil
	for _, pattern := range globs {
		t.selections = append(t.selections, testSelection{pattern: pattern, excluded: excluded})
	}
	old := t.dirs
	t.specRoot = filepath.Clean(m.SpecsDir())
	t.dirs = make(map[string]watchDirectory)
	t.files = make(map[string]bool)
	t.register(".")
	for path := range old {
		if _, ok := t.dirs[path]; !ok {
			_ = t.watcher.Remove(path)
		}
	}
}

// A root below a pruned directory can also appear after startup. Watch its
// ancestors for directory arrivals without treating their siblings as inputs.
func (t *watchTree) scopeForDir(path, name string) watchDirectory {
	parent := t.dirs[filepath.Dir(path)]
	var dir watchDirectory
	patterns := parent.tests
	if path == "." {
		patterns = t.selections
		dir.workspaceSpecs = true
	} else {
		dir.workspaceSpecs = parent.workspaceSpecs && !t.workspaceSpecs.skipDir(path, name) &&
			!t.workspaceSpecs.excluded(path, name)
	}
	// Each pattern follows the same walk as discovery, including the empty
	// pattern that requests default discovery alongside an explicit glob.
	for _, selection := range patterns {
		if !selection.skipDir(path, name) {
			dir.tests = append(dir.tests, selection)
		}
	}
	dir.specs = path == t.specRoot || (parent.specs && !t.workspaceSpecs.excluded(path, name))
	dir.specAncestor = strings.HasPrefix(t.specRoot, path+string(filepath.Separator))
	return dir
}

func (t *watchTree) selectedFile(path string) bool {
	if path == "specter.yaml" || path == ".specter-results.json" {
		return false
	}
	dir := t.dirs[filepath.Dir(path)]
	if (dir.specs || dir.workspaceSpecs) && strings.HasSuffix(path, specFileExt) {
		return true
	}
	for _, selection := range dir.tests {
		if selection.matches(path) {
			return true
		}
	}
	return false
}

// WalkDir visits each directory before reading its entries. Adding its watch
// first covers saves that race with the initial scan of a moved-in tree.
func (t *watchTree) register(root string) bool {
	found := false
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if !os.IsNotExist(err) {
				fmt.Fprintf(os.Stderr, "warn: could not scan %s: %v\n", path, err)
			}
			return nil
		}
		if entry.IsDir() {
			scope := t.scopeForDir(path, entry.Name())
			if len(scope.tests) == 0 && !scope.workspaceSpecs && !scope.specs && !scope.specAncestor {
				return filepath.SkipDir
			}
			if err := t.watcher.Add(path); err != nil {
				fmt.Fprintf(os.Stderr, "warn: could not watch %s: %v\n", path, err)
			} else {
				t.dirs[path] = scope
			}
		} else if t.selectedFile(path) {
			t.files[path] = true
			found = true
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: could not scan %s: %v\n", root, err)
	}
	return found
}

// A moved-out tree can lose its top-level watch before we process the event.
// Forget its descendants as well. Only the loss of selected files needs a cycle.
func (t *watchTree) removed(path string) bool {
	prefix := path + string(filepath.Separator)
	for dir := range t.dirs {
		if dir == path || strings.HasPrefix(dir, prefix) {
			_ = t.watcher.Remove(dir)
			delete(t.dirs, dir)
		}
	}
	found := false
	for file := range t.files {
		if file == path || strings.HasPrefix(file, prefix) {
			delete(t.files, file)
			found = true
		}
	}
	return found
}

func (t *watchTree) changed(event fsnotify.Event) bool {
	path := filepath.Clean(event.Name)
	replace := event.Has(fsnotify.Create) || event.Has(fsnotify.Rename)
	lost := false
	if replace {
		// The old entry may already have been replaced by a different file type.
		lost = t.removed(path)
	}
	entry, err := os.Lstat(path)
	if !replace && os.IsNotExist(err) {
		return t.removed(path)
	}
	if _, watched := t.dirs[filepath.Dir(path)]; err != nil || !watched {
		return lost
	}
	if entry.IsDir() {
		if replace {
			found := t.register(path)
			return lost || found
		}
	} else if t.selectedFile(path) {
		t.files[path] = true
		return true
	}
	return lost
}
