// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
)

// TestEdge_LaunchFailureLeavesNothingBehind launches every subprocess harness
// with no binary, and with a binary that is gone by the time it starts. Each
// launch reports the cause, frees its slot of a budget of one, is not listed
// as running, and leaves no temp folder.
func TestEdge_LaunchFailureLeavesNothingBehind(t *testing.T) {
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	b, err := NewHostBackend(HostBackendConfig{AgentNice: -1, MaxAgents: 1})
	if err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "gone")
	for id, unresolved := range map[harness.ID]string{
		harness.Claude:   "claude binary not resolved",
		harness.Codex:    "codex binary not resolved",
		harness.Cursor:   "cursor-agent binary not resolved",
		harness.OpenCode: "opencode binary not resolved",
		harness.Pi:       "pi binary not resolved",
	} {
		for path, want := range map[string]string{"": unresolved, gone: "start host agent"} {
			b.SetBinaryForTest(id, path)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			h, err := b.Launch(ctx, ContainerSpec{
				Name:    "wallfacer-edge-" + string(id),
				Env:     map[string]string{"WALLFACER_AGENT": string(id)},
				Cmd:     []string{"-p", "hello"},
				WorkDir: t.TempDir(),
			})
			cancel()
			if h != nil || err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s with binary %q: Launch = %v, %v, want an error with %q", id, path, h, err, want)
			}
		}
	}
	if infos, err := b.List(context.Background()); err != nil || len(infos) != 0 {
		t.Errorf("List = %v, %v, want nothing running", infos, err)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("left in the temp folder: %v", left)
	}
}

// TestEdge_LaunchRefusals checks the launches that never reach a binary: one
// that waits for a slot until its context ends, and one for the harness that
// runs in process.
func TestEdge_LaunchRefusals(t *testing.T) {
	b, err := NewHostBackend(HostBackendConfig{AgentNice: -1, MaxAgents: 1})
	if err != nil {
		t.Fatal(err)
	}
	spec := func(id harness.ID) ContainerSpec {
		return ContainerSpec{Name: "n", Env: map[string]string{"WALLFACER_AGENT": string(id)}, Cmd: []string{"-p", "x"}}
	}
	release, err := b.acquireSlot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.Launch(ctx, spec(harness.Claude)); !errors.Is(err, context.Canceled) {
		t.Errorf("Launch without a free slot = %v, want the context's error", err)
	}
	release()
	if _, err := b.Launch(context.Background(), spec(harness.Topos)); err == nil || !strings.Contains(err.Error(), `unsupported agent "topos"`) {
		t.Errorf("Launch of the in-process harness = %v, want it refused", err)
	}
	if _, err := b.binaryFor(harness.Topos); err == nil || !strings.Contains(err.Error(), "unknown sandbox type") {
		t.Errorf("binaryFor(topos) = %v, want an unknown type", err)
	}
}

// TestEdge_HandleOfAProcessThatNeverStarted checks the handle's states around
// a command that was not started: Kill has nothing to signal, and Wait reports
// the failure, unregisters the handle and frees its slot.
func TestEdge_HandleOfAProcessThatNeverStarted(t *testing.T) {
	b, err := NewHostBackend(HostBackendConfig{AgentNice: -1})
	if err != nil {
		t.Fatal(err)
	}
	h := newHostHandle("short", exec.Command("unused"), nil, nil, "task-1", b)
	released := 0
	h.release = func() { released++ }
	b.procs["short"] = h

	infos, _ := b.List(context.Background())
	if len(infos) != 1 || infos[0].ID != "short" || infos[0].TaskID != "task-1" || infos[0].Status != "Host PID 0" {
		t.Errorf("List = %+v, want the short name as ID and no pid", infos)
	}
	if h.State() != StateCreating {
		t.Errorf("state = %v, want creating", h.State())
	}
	h.signalAndEscalate()
	if err := terminateGroupSignal(h.cmd, os.Interrupt); err != nil {
		t.Errorf("signal without a process = %v, want nil", err)
	}
	if err := terminateGroupKill(h.cmd); err != nil {
		t.Errorf("kill without a process = %v, want nil", err)
	}
	if code, err := h.Wait(); code != -1 || err == nil {
		t.Errorf("Wait = %d, %v, want -1 and an error", code, err)
	}
	if h.State() != StateFailed {
		t.Errorf("state after Wait = %v, want failed", h.State())
	}
	if err := h.Kill(); err != nil || h.State() != StateFailed {
		t.Errorf("Kill after the end = %v in state %v, want no change", err, h.State())
	}
	if infos, _ := b.List(context.Background()); len(infos) != 0 || released != 1 {
		t.Errorf("after Wait: listed %v, slot freed %d times, want none and once", infos, released)
	}
}

// TestEdge_InvalidTransitionKeepsTheState checks that a transition out of a
// final state is dropped.
func TestEdge_InvalidTransitionKeepsTheState(t *testing.T) {
	h := &hostHandle{}
	h.state.Store(int32(StateStopped))
	transition(&h.state, StateRunning)
	if got := h.State(); got != StateStopped {
		t.Errorf("state = %v, want stopped", got)
	}
}

// TestEdge_ShortNameKeepsTheTail checks the display form of a process name.
func TestEdge_ShortNameKeepsTheTail(t *testing.T) {
	for in, want := range map[string]string{
		"exactly-12-c":            "exactly-12-c",
		"wallfacer-impl-1234abcd": "mpl-1234abcd",
	} {
		if got := shortName(in); got != want {
			t.Errorf("shortName(%q) = %q, want %q", in, got, want)
		}
	}
}
