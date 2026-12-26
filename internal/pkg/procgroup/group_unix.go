// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package procgroup

import (
	"os"
	"syscall"
)

// system is empty: the id of the group is that of the process of the command.
type system struct{}

func (g *Group) start() error {
	if g.cmd.SysProcAttr == nil {
		g.cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	g.cmd.SysProcAttr.Setpgid = true
	return g.cmd.Start()
}

// signal reaches the command alone where the group cannot be reached. A negative pid
// means a group.
func (g *Group) signal(sig os.Signal) error {
	if ssig, ok := sig.(syscall.Signal); ok {
		if err := syscall.Kill(-g.cmd.Process.Pid, ssig); err == nil {
			return nil
		}
	}
	return g.cmd.Process.Signal(sig)
}

func (g *Group) kill() error {
	if err := syscall.Kill(-g.cmd.Process.Pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return g.cmd.Process.Kill()
}
