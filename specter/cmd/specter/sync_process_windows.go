package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Keep the Go command and its test binary out of the caller's console group.
// Cancel their Windows process tree using the system utility at its full path.
func configureGoCancellation(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	cmd.Cancel = func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		root := os.Getenv("SystemRoot")
		if filepath.IsAbs(root) {
			kill := exec.CommandContext(ctx, filepath.Join(root, "System32", "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
			if err := kill.Run(); err == nil {
				return nil
			}
		}
		return cmd.Process.Kill()
	}
}
