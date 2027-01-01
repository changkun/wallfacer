// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package procgroup starts a command so that it can be stopped together with
// everything that it started. Stopping only the command itself would leave its builds,
// its servers and its test runners behind.
package procgroup

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

// A Group is a command that was started, and everything that it started.
type Group struct {
	cmd  *exec.Cmd
	kind group
}

// Start starts cmd as a group. The end of the context of cmd, which has to come from
// exec.CommandContext, ends the group. The caller waits for cmd as usual.
func Start(cmd *exec.Cmd) (*Group, error) {
	g := &Group{cmd: cmd}
	cmd.Cancel = g.Kill
	if err := g.kind.start(cmd); err != nil {
		return nil, err
	}
	return g, nil
}

// Run starts cmd as a group and waits for its end.
func Run(cmd *exec.Cmd) error {
	if _, err := Start(cmd); err != nil {
		return err
	}
	return cmd.Wait()
}

// RunAsked is Run for a command that cleans up when it is asked to end, such as git, which
// removes its locks. The end of the context asks the group, and ends it when it is still
// there after grace. On Windows, where nothing can be asked, it ends the group at once.
func RunAsked(cmd *exec.Cmd, grace time.Duration) error {
	wait, err := StartAsked(cmd, grace)
	if err != nil {
		return err
	}
	return wait()
}

// StartAsked is RunAsked for whoever has something to do while the command runs. They have to
// call wait, which returns how it has ended.
func StartAsked(cmd *exec.Cmd, grace time.Duration) (wait func() error, err error) {
	g := &Group{cmd: cmd}
	var end *time.Timer
	cmd.Cancel = func() error {
		if g.Signal(syscall.SIGTERM) != nil {
			return g.Kill()
		}
		end = time.AfterFunc(grace, func() { _ = g.Kill() }) // it may have ended by then
		return nil
	}
	cmd.WaitDelay = 2 * grace // for what has left the group and keeps the output open
	if err := g.kind.start(cmd); err != nil {
		return nil, err
	}
	return func() error {
		err := cmd.Wait()
		if end != nil {
			end.Stop()
		}
		return err
	}, nil
}

// Signal sends sig to the group. It fails on Windows, which knows no signal that asks a
// program to end; only Kill ends one there.
func (g *Group) Signal(sig os.Signal) error { return g.kind.signal(g.cmd, sig) }

// Kill ends the group at once, and returns when it is gone, so that its folder can be
// deleted. What the command started ends also when the command itself has ended before.
func (g *Group) Kill() error { return g.kind.kill(g.cmd) }
