// Filesystem operations for installing the managed pre-push hook.
//
// @spec spec-manifest
package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// Check the opened directory against the one seen by Lstat before using it.
// All later operations use the open handle, including the final rename.
func verifyHookDirectory(dir *os.Root, expected fs.FileInfo) error {
	got, err := dir.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(got, expected) {
		return errors.New("directory changed during hook installation")
	}
	return nil
}

func openHooksDirectory(gitDir *os.Root) (*os.Root, error) {
	if err := gitDir.Mkdir("hooks", 0755); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := gitDir.Lstat("hooks")
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("hooks is a symlink")
	}
	if !info.IsDir() {
		return nil, errors.New("hooks is not a directory")
	}
	hooks, err := gitDir.OpenRoot("hooks")
	if err != nil {
		return nil, err
	}
	if err := verifyHookDirectory(hooks, info); err != nil {
		_ = hooks.Close()
		return nil, err
	}
	return hooks, nil
}

const installedHook = "pre-push"

func readInstalledHook(hooks *os.Root) (string, error) {
	info, err := hooks.Lstat(installedHook)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("pre-push is a symlink")
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("pre-push is not a regular file")
	}
	f, err := hooks.Open(installedHook)
	if err != nil {
		return "", err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, opened) {
		return "", errors.New("pre-push changed during hook installation")
	}
	data, err := io.ReadAll(f)
	return string(data), err
}

// Set the mode on the new file's descriptor before moving it into place.
func replaceInstalledHook(hooks *os.Root, body string) error {
	name := ".specter-pre-push-" + rand.Text()
	f, err := hooks.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = hooks.Remove(name) }()
	if _, err := fmt.Fprint(f, body); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(0755); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return hooks.Rename(name, installedHook)
}
