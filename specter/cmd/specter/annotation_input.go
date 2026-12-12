package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/Hanalyx/specter/internal/checker"
)

type annotationInput interface {
	io.ReadCloser
	Stat() (os.FileInfo, error)
}

var openAnnotationInput = func(path string, flags int) (annotationInput, error) {
	return os.OpenFile(path, flags, 0)
}

// readAnnotationFile warns once for a skipped scan input. Callers only
// receive bytes from files that passed both the handle and content checks.
func readAnnotationFile(path string) ([]byte, bool) {
	data, err := readBoundedAnnotationInput(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: test file %s %v; skipping\n", path, err)
		return nil, false
	}
	return data, true
}

func readBoundedAnnotationInput(path string) ([]byte, error) {
	return readBoundedRegularFile(path, checker.MaxTestFileBytes)
}

func readBoundedRegularFile(path string, limit int64) ([]byte, error) {
	file, err := openAnnotationInput(path, os.O_RDONLY|annotationNonblock)
	if err != nil {
		if pathErr, ok := err.(*os.PathError); ok {
			return nil, pathErr.Err
		}
		return nil, err
	}
	return readBoundedHandle(file, limit)
}

func readBoundedHandle(file annotationInput, limit int64) ([]byte, error) {
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("is not a regular file")
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("exceeds %d byte limit (got %d bytes)", limit, info.Size())
	}

	// Size can change after Stat. The extra byte distinguishes an exact fit
	// from a growing file, whose prefix must never reach the scanner.
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("exceeds %d byte limit (got at least %d bytes)", limit, len(data))
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}
