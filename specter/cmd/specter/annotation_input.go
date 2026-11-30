package main

import (
	"io"
	"os"
)

type annotationInput interface {
	io.ReadCloser
	Stat() (os.FileInfo, error)
}

var openAnnotationInput = func(path string, flags int) (annotationInput, error) {
	return os.OpenFile(path, flags, 0)
}
