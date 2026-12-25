// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

// Package procgroup starts a command so that it can be stopped together with
// everything that it started.
package procgroup

import (
	"os"
	"os/exec"
	"syscall"
)

// Configure gives cmd a process group of its own, before it starts, so that
// everything it starts can be throttled and stopped with it. The end of its
// context stops the group too. Stopping only the leader would leave its builds
// and test runners behind.
func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return Kill(cmd) }
}

// Signal sends sig to the group of cmd, or to its leader alone when the group
// cannot be reached. A negative pid means a group, and the leader's pid is the
// one of its group.
func Signal(cmd *exec.Cmd, sig os.Signal) error {
	if cmd.Process == nil {
		return nil
	}
	if ssig, ok := sig.(syscall.Signal); ok {
		if err := syscall.Kill(-cmd.Process.Pid, ssig); err == nil {
			return nil
		}
	}
	return cmd.Process.Signal(sig)
}

// Kill ends the group of cmd at once, or its leader alone when the group cannot
// be reached.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return cmd.Process.Kill()
}
