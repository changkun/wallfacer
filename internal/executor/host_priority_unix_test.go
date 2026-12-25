// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import (
	"context"
	"os/exec"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"

	"latere.ai/x/wallfacer/internal/pkg/procgroup"
)

// TestApplyAgentPriority_Linux asserts the configured niceness lands on the
// leader. Linux only: macOS uses the background-task policy, which does not
// change the readable nice value, so there is nothing to assert there.
func TestApplyAgentPriority_Linux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("priority readback asserted on linux only; GOOS=%s", runtime.GOOS)
	}
	cmd := exec.CommandContext(context.Background(), "sleep", "30")
	procgroup.Configure(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = procgroup.Kill(cmd); _ = cmd.Wait() })

	applyAgentPriority(cmd.Process.Pid, 10)
	got, err := unix.Getpriority(unix.PRIO_PROCESS, cmd.Process.Pid)
	if err != nil {
		t.Fatalf("Getpriority: %v", err)
	}
	// Getpriority returns the nice value mapped to 0..40 (20 - nice) on Linux's
	// glibc; x/sys returns the raw kernel value (20 - nice). Accept either the
	// raw nice (10) or the mapped form (10) — both resolve to nice 10.
	if got != 10 {
		t.Errorf("leader priority = %d, want nice 10", got)
	}

	// nice 0 (disabled) must leave priority unchanged.
	cmd2 := exec.CommandContext(context.Background(), "sleep", "30")
	procgroup.Configure(cmd2)
	if err := cmd2.Start(); err != nil {
		t.Fatalf("start cmd2: %v", err)
	}
	t.Cleanup(func() { _ = procgroup.Kill(cmd2); _ = cmd2.Wait() })
	before, _ := unix.Getpriority(unix.PRIO_PROCESS, cmd2.Process.Pid)
	applyAgentPriority(cmd2.Process.Pid, 0)
	after, _ := unix.Getpriority(unix.PRIO_PROCESS, cmd2.Process.Pid)
	if before != after {
		t.Errorf("nice 0 changed priority: %d -> %d", before, after)
	}
}
