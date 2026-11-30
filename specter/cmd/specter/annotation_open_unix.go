//go:build unix

package main

import "syscall"

// A discovered file may be a FIFO. Open it without waiting for a writer
// so its type can be checked on the handle before any content read.
const annotationNonblock = syscall.O_NONBLOCK
