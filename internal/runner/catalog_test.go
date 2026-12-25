// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"testing"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/store"
)

// TestRunner_FlowRegistryResolvesTasks verifies the flow registry
// attached to a Runner maps tasks to the right slug: a registered
// explicit FlowID wins, an unregistered slug (e.g. the retired
// "brainstorm") falls back to "implement" rather than a slug that no
// longer exists, and everything else defaults to "implement".
func TestRunner_FlowRegistryResolvesTasks(t *testing.T) {
	_, _, _ = newAgentTestRunner(t) // ensure package init works
	r := &Runner{flows: catalogOf(flow.NewBuiltinRegistry())}

	cases := []struct {
		name string
		task *store.Task
		want string
	}{
		{"nil task", nil, "implement"},
		{"empty task", &store.Task{}, "implement"},
		{"registered FlowID wins", &store.Task{FlowID: "implement"}, "implement"},
		{"retired brainstorm slug falls back", &store.Task{FlowID: "brainstorm"}, "implement"},
		{"unknown FlowID falls back to implement", &store.Task{FlowID: "custom-flow"}, "implement"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.flows.get().ResolveForTask(c.task)
			if got != c.want {
				t.Errorf("ResolveForTask = %q, want %q", got, c.want)
			}
		})
	}
}

// catalogOf holds a registry a test assembled; it has no folder to reload.
func catalogOf[T any](reg *T) *catalog[T] {
	c := &catalog[T]{}
	c.current.Store(reg)
	return c
}

// TestRun_CustomFlowExecutesViaEngine seeds a single-step flow that
// references a test agent binding, hands it to the Runner, then
// invokes Run(). The engine should fire the one step and leave the
// task in done state — proving the engine-driven dispatch branch
// actually runs.
func TestRun_CustomFlowExecutesViaEngine(t *testing.T) {
	r, backend, s := newAgentTestRunner(t)
	role := agents.Role{Slug: "t-engine-step"}
	r.agents = catalogOf(agents.NewRegistry(role))

	// Register a custom "test-engine-only" flow that the task will
	// reference via FlowID. The registry cloneFlow guarantees the
	// engine won't see any later mutation.
	r.flows = catalogOf(flow.NewRegistry(flow.Flow{
		Slug:  "test-engine-only",
		Name:  "Test Engine Only",
		Steps: []flow.Step{{AgentSlug: "t-engine-step"}},
	}))

	backend.responses = []ContainerResponse{{Stdout: []byte(happyHeadlessStdout)}}

	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt:  "engine dispatch",
		Timeout: 5,
		FlowID:  "test-engine-only",
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	r.Run(task.ID, "engine dispatch", "", false)
	r.WaitBackground()
	s.WaitCompaction()

	updated, _ := s.GetTask(ctx, task.ID)
	if updated.Status != store.TaskStatusDone {
		t.Fatalf("status = %q, want done (flow_id=%q, launches=%d)",
			updated.Status, updated.FlowID,
			len(filterTaskCalls(backend.RunArgsCalls())))
	}
	calls := filterTaskCalls(backend.RunArgsCalls())
	if n := len(calls); n != 1 {
		t.Errorf("expected exactly 1 Launch call for the single-step flow, got %d", n)
	}
}
