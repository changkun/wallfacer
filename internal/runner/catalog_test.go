// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"testing"

	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/store"
)

// TestRunner_FlowRegistryResolvesTasks verifies the flow registry
// attached to a Runner maps tasks to the right slug: a registered
// explicit FlowID wins, an unregistered slug (e.g. the retired
// "brainstorm") falls back to "implement" rather than a slug that no
// longer exists, and everything else defaults to "implement".
func TestRunner_FlowRegistryResolvesTasks(t *testing.T) {
	t.Parallel()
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
