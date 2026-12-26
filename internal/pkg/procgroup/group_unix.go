// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package procgroup

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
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
	killed := func() bool { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) == nil }
	if !killed() {
		return cmd.Process.Kill()
	}
	// Only Linux has a process that is being started at that moment get the signal too.
	// Elsewhere it is in the group a little later, and gets the next one.
	for n := 0; n < again && runtime.GOOS != "linux" && killed(); n++ {
		time.Sleep(pause)
	}
	return nil
}

// A group whose command nobody has waited for yet never says that it is empty.
const (
	again = 10
	pause = 2 * time.Millisecond
)
