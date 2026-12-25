// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package procgroup

import (
	"bufio"
	"io"
	"os/exec"
	"testing"

	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// A build or a test runner that a command started ends with it.
func TestKillReachesWhatTheCommandStarted(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "sleep 300 & echo started; wait")
	Configure(cmd)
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

	if err := Kill(cmd); err != nil {
		t.Fatal(err)
	}
	// The child holds the other end of the pipe for as long as it runs.
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = io.Copy(io.Discard, out)
	}()
	testwait.Closed(t, ended)
	if err := cmd.Wait(); err == nil {
		t.Error("the command ended without an error after it was stopped")
	}
}
