// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build linux || darwin

package executor_test

import (
	"bufio"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
)

// recording returns a backend that writes down in dir which agents run.
func recording(t *testing.T, dir string) *executor.HostBackend {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return executor.NewHostBackend(executor.HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: self}, Running: dir})
}

// launchWithChild launches an agent that starts a program of its own, and returns the mark
// of that program.
func launchWithChild(t *testing.T, b *executor.HostBackend, name string, env ...string) (executor.Handle, procgroup.Mark) {
	t.Helper()
	spec := agentSpec(t, harness.Claude, "", append(env, childVar, "1")...)
	spec.Name = name
	h, err := b.Launch(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(h.Stdout()).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	child, err := procgroup.MarkOf(pid)
	if err != nil {
		t.Fatal(err)
	}
	return h, child
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A server that an agent has started in the background would go on writing into the working
// copy while Wallfacer commits it. What another agent has started is not concerned.
func TestWhatAnAgentLeavesRunningEndsWithIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "processes")
	b := recording(t, dir)
	works, child := launchWithChild(t, b, "works", stayVar, "1")
	done, left := launchWithChild(t, b, "done")
	if code, err := done.Wait(); code != 0 || err != nil {
		t.Fatalf("Wait = %d, %v", code, err)
	}
	if left.Runs() {
		t.Error("what the agent has started runs after its end")
	}
	if !child.Runs() {
		t.Error("what another agent has started was ended")
	}
	if files := filesIn(t, dir); len(files) != 1 {
		t.Errorf("written down is %v, want the agent that works", files)
	}
	if err := works.Kill(); err != nil {
		t.Fatal(err)
	}
	if _, err := works.Wait(); err != nil {
		t.Fatal(err)
	}
	if files := filesIn(t, dir); child.Runs() || len(files) != 0 {
		t.Errorf("after the end of all agents, one runs: %v, written down is %v", child.Runs(), files)
	}
}

func TestTheAgentsOfADeadServerAreEnded(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "processes")
	h, child := launchWithChild(t, recording(t, dir), "left", stayVar, "1")
	files := filesIn(t, dir)
	if len(files) != 1 {
		t.Fatalf("written down is %v, want one agent", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	// rewrite writes the record again, of an agent and a server that were started so much
	// earlier than those that have their ids now.
	rewrite := func(agent, server uint64) {
		t.Helper()
		var record struct {
			Agent  procgroup.Mark `json:"agent"`
			Server procgroup.Mark `json:"server"`
		}
		if err := json.Unmarshal(raw, &record, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		record.Agent.Started -= agent
		record.Server.Started -= server
		changed, err := json.Marshal(record, jsonopt.Write)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(files[0], changed, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	executor.EndLeftovers(dir)
	if !child.Runs() || len(filesIn(t, dir)) != 1 {
		t.Fatal("an agent was ended whose server runs")
	}

	rewrite(1, 1)
	executor.EndLeftovers(dir)
	if !child.Runs() {
		t.Fatal("processes were ended that have only the id of an agent before them")
	}
	if left := filesIn(t, dir); len(left) != 0 {
		t.Errorf("written down is still %v", left)
	}

	rewrite(0, 1)
	if err := os.WriteFile(filepath.Join(dir, "damaged.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	executor.EndLeftovers(dir)
	if child.Runs() {
		t.Error("what the agent of a dead server has started still runs")
	}
	if code, err := h.Wait(); code == 0 || err != nil {
		t.Errorf("the agent of a dead server has ended with %d, %v", code, err)
	}
	if left := filesIn(t, dir); len(left) != 0 {
		t.Errorf("written down is still %v", left)
	}
	executor.EndLeftovers(filepath.Join(dir, "nowhere")) // which is so before the first agent
}

// An agent that the next server could not find is not started.
func TestAnAgentThatCannotBeWrittenDown(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b := recording(t, dir)
	h, err := b.Launch(t.Context(), agentSpec(t, harness.Claude, "", stayVar, "1"))
	if h != nil || err == nil {
		t.Fatalf("Launch = %v, %v, want an error", h, err)
	}
	if running, err := b.List(t.Context()); err != nil || len(running) != 0 {
		t.Errorf("List = %v, %v, want nothing", running, err)
	}
	executor.EndLeftovers(dir) // keeps no server from starting
}
