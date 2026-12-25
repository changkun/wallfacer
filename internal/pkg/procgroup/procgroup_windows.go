// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build windows

// Package procgroup starts a command so that it can be stopped together with
// everything that it started.
package procgroup

import (
	"os"
	"os/exec"
)

// Configure does nothing on Windows, which has no process groups. The end of the
// context stops the command itself.
func Configure(_ *exec.Cmd) {}

// Signal signals the command itself. Windows accepts only Kill, so the caller
// takes an error as the reason to use [Kill].
func Signal(cmd *exec.Cmd, sig os.Signal) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Signal(sig)
}

// Kill ends the command itself at once.
func Kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
