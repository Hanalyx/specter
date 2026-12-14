//go:build !unix && !windows

package main

import "os/exec"

// Use CommandContext's cancellation on systems without process groups.
func configureGoCancellation(cmd *exec.Cmd) {}
