// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package procgroup

import (
	"os"
	"os/exec"
	"syscall"
)

// group is empty: the id of the group is that of the process of the command.
type group struct{}

func (group) start(cmd *exec.Cmd) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	return cmd.Start()
}

// signal reaches the command alone where the group cannot be reached. A negative pid
// means a group.
func (group) signal(cmd *exec.Cmd, sig os.Signal) error {
	if ssig, ok := sig.(syscall.Signal); ok {
		if err := syscall.Kill(-cmd.Process.Pid, ssig); err == nil {
			return nil
		}
	}
	return cmd.Process.Signal(sig)
}

func (group) kill(cmd *exec.Cmd) error {
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return cmd.Process.Kill()
}
