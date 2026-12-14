//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// The go command starts a separate test binary. Cancel both in their own
// process group so a reported interruption also stops the selected test.
func configureGoCancellation(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
}
