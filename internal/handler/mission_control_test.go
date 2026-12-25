// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/graph"
	"latere.ai/x/wallfacer/internal/store"
)

func TestGraph_TasksWithoutATitle(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	create := func(o store.TaskCreateOptions) uuid.UUID {
		t.Helper()
		task, err := a.s.CreateTaskWithOptions(t.Context(), o)
		must(t, err)
		return task.ID
	}
	plain := create(store.TaskCreateOptions{Prompt: "\n  Fix the login \nIt fails on Mondays."})
	routine := create(store.TaskCreateOptions{Prompt: "Audit the dependencies", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 60})
	finished := create(store.TaskCreateOptions{Prompt: "Finished and put away"})
	must(t, a.s.ForceUpdateTaskStatus(t.Context(), finished, store.TaskStatusDone))
	must(t, a.s.SetTaskArchived(t.Context(), finished, true))
	next := create(store.TaskCreateOptions{Prompt: "Next", DependsOn: []string{finished.String()}})
	check := create(store.TaskCreateOptions{Prompt: "Reply with PASS.", Tags: []string{"sandbox-test"}})

	rec := a.do(http.MethodGet, "/api/graph", "")
	wantReply(t, rec, http.StatusOK, "")
	g := decode[graph.Graph](t, rec)
	node := func(id uuid.UUID) *graph.Node {
		i := slices.IndexFunc(g.Nodes, func(n graph.Node) bool { return n.Ref == id.String() })
		if i < 0 {
			return nil
		}
		return &g.Nodes[i]
	}
	for _, tc := range []struct {
		id     uuid.UUID
		label  string
		starts bool
	}{{plain, "Fix the login", true}, {routine, "Audit the dependencies", false}, {next, "Next", true}} {
		n := node(tc.id)
		if n == nil || n.Label != tc.label || slices.Contains(n.AvailableActions, graph.ActionStart) != tc.starts {
			t.Errorf("node = %+v, want the label %q and start %v", n, tc.label, tc.starts)
		}
	}
	if n := node(check); n != nil {
		t.Errorf("an old harness test is shown as %+v", n)
	}
	if len(g.Blocked) != 0 {
		t.Errorf("blocked = %v, want none: what they wait for is done", g.Blocked)
	}

	rec = a.do(http.MethodGet, "/api/debug/runtime", "")
	wantReply(t, rec, http.StatusOK, "")
	states := decode[struct {
		TaskStates map[store.TaskStatus]int `json:"task_states"`
	}](t, rec)
	if got := states.TaskStates[store.TaskStatusBacklog]; got != 3 {
		t.Errorf("%d tasks in the backlog, want 3 without the harness test", got)
	}
}
