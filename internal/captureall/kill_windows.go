//go:build windows

package main

import "os/exec"

// ownProcessGroup has no equivalent that survives a `go run` wrapper on Windows
// without a Job object; a Windows capture is a build-time convenience (CI only
// cross-compiles), so it keeps the default behaviour instead of pretending.
func ownProcessGroup(cmd *exec.Cmd) {}

// killGroup kills the wrapper. A grandchild may survive; that limitation is
// written down in docs/STABILITY.md rather than hidden.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}
