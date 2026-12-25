// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package procgroup

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"syscall"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// start runs a command that starts another one, and returns when both run. The
// channel is closed when neither has its end of the pipe any more.
func start(t *testing.T, cmd *exec.Cmd) (ended <-chan struct{}) {
	t.Helper()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	out := bufio.NewReader(stdout)
	if _, err := out.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_, _ = io.Copy(io.Discard, out)
	}()
	return closed
}

// A build or a test runner that a command started ends with it.
func TestTheGroupEndsWithTheCommand(t *testing.T) {
	for name, stop := range map[string]func(cmd *exec.Cmd, cancel func()) error{
		"killed":                 func(cmd *exec.Cmd, _ func()) error { return Kill(cmd) },
		"signaled":               func(cmd *exec.Cmd, _ func()) error { return Signal(cmd, syscall.SIGTERM) },
		"the end of its context": func(_ *exec.Cmd, cancel func()) error { cancel(); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 300 & echo started; wait")
			Configure(cmd)
			ended := start(t, cmd)
			// The context is only looked at by who waits for the command.
			waited := make(chan error, 1)
			go func() { waited <- cmd.Wait() }()
			if err := stop(cmd, cancel); err != nil {
				t.Fatal(err)
			}
			testwait.Closed(t, ended)
			if err := <-waited; err == nil {
				t.Error("the command ended without an error after it was stopped")
			}
		})
	}
}

// Without a group of its own the command itself is stopped, and not the group of
// the tests.
func TestACommandWithoutAGroupIsStoppedAlone(t *testing.T) {
	for name, stop := range map[string]func(*exec.Cmd) error{
		"killed":   Kill,
		"signaled": func(cmd *exec.Cmd) error { return Signal(cmd, syscall.SIGTERM) },
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), "sh", "-c", "echo started; exec sleep 300")
			ended := start(t, cmd)
			if err := stop(cmd); err != nil {
				t.Fatal(err)
			}
			testwait.Closed(t, ended)
			if err := cmd.Wait(); err == nil {
				t.Error("the command ended without an error after it was stopped")
			}
		})
	}
}

func TestACommandThatHasNotStartedHasNothingToStop(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "true")
	Configure(cmd)
	if err := Signal(cmd, syscall.SIGTERM); err != nil {
		t.Error(err)
	}
	if err := Kill(cmd); err != nil {
		t.Error(err)
	}
}
