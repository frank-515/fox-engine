//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// ownProcessGroup puts the child in a new process group, so killing the group
// takes `go run`'s game down with the wrapper. Without it, killing the wrapper
// leaves a window nobody owns.
func ownProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killGroup kills the whole group. A dead group is a no-op, which is what makes
// it safe to call on the success path too.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
