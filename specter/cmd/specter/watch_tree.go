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
type watchScope uint8

const (
	workspaceScope watchScope = 1 << iota
	specScope
	specRootAncestor
)

// fsnotify watches one directory at a time. Keep the selected file names so
// a removal can be classified after the path has disappeared.
type watchTree struct {
	watcher  *fsnotify.Watcher
	manifest *manifest.Manifest
	specRoot string
	dirs     map[string]watchScope
	files    map[string]bool
}

func (t *watchTree) configure(m *manifest.Manifest) {
	t.manifest = m
	old := t.dirs
	t.specRoot = filepath.Clean(m.SpecsDir())
	t.dirs = make(map[string]watchScope)
	t.files = make(map[string]bool)
	t.register(".")
	for path := range old {
		if t.dirs[path] == 0 {
			_ = t.watcher.Remove(path)
		}
	}
}

func (t *watchTree) skipDir(path, name string) bool {
	if len(t.manifest.Settings.TestsGlob) != 0 && skipGlobDir(name) {
		return true
	}
	return name == ".git" || name == "dist" || name == "node_modules" ||
		manifestExcludesDir(t.manifest.ExcludePatterns(), filepath.ToSlash(path), name)
}

// A root below a pruned directory can also appear after startup. Watch its
// ancestors for directory arrivals without treating their siblings as inputs.
func (t *watchTree) scopeForDir(path, name string) watchScope {
	parent := t.dirs[filepath.Dir(path)]
	var scope watchScope
	if path == "." || (parent&workspaceScope != 0 && !t.skipDir(path, name)) {
		scope |= workspaceScope
	}
	switch {
	case path == t.specRoot:
		scope |= specScope
	case parent&specScope != 0 && !manifestExcludesDir(t.manifest.ExcludePatterns(), filepath.ToSlash(path), name):
		scope |= specScope
	case strings.HasPrefix(t.specRoot, path+string(filepath.Separator)):
		scope |= specRootAncestor
	}
	return scope
}

func (t *watchTree) selectedFile(path string) bool {
	scope := t.dirs[filepath.Dir(path)]
	return (scope&specScope != 0 && strings.HasSuffix(path, specFileExt)) ||
		(scope&workspaceScope != 0 && watchFileChanged(path, t.manifest.Settings.TestsGlob))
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
			if scope == 0 {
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
	if t.dirs[path] == 0 {
		found := t.files[path]
		delete(t.files, path)
		return found
	}
	prefix := path + string(filepath.Separator)
	for dir := range t.dirs {
		if dir == path || strings.HasPrefix(dir, prefix) {
			_ = t.watcher.Remove(dir)
			delete(t.dirs, dir)
		}
	}
	found := false
	for file := range t.files {
		if strings.HasPrefix(file, prefix) {
			delete(t.files, file)
			found = true
		}
	}
	return found
}

func (t *watchTree) changed(event fsnotify.Event) bool {
	path := filepath.Clean(event.Name)
	entry, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return t.removed(path)
	}
	if err != nil || t.dirs[filepath.Dir(path)] == 0 {
		return false
	}
	if entry.IsDir() {
		return (event.Has(fsnotify.Create) || event.Has(fsnotify.Rename)) && t.register(path)
	}
	if t.selectedFile(path) {
		t.files[path] = true
		return true
	}
	return false
}

func watchFileChanged(name string, globs []string) bool {
	path := filepath.Clean(name)
	if path == "specter.yaml" || path == ".specter-results.json" {
		return false
	}
	if strings.HasSuffix(path, specFileExt) {
		return true
	}
	if len(globs) == 0 {
		for _, suffix := range testFileExts {
			if strings.HasSuffix(path, suffix) {
				return true
			}
		}
		return false
	}
	for _, glob := range globs {
		if matchTestGlob(glob, path) {
			return true
		}
	}
	return false
}
