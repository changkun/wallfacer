// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/store"
)

// taskNames are the tasks that an answer about the server may name to its caller.
type taskNames struct {
	signedIn bool
	all      bool
	ids      map[string]bool // in full and by their first eight characters
}

// namedTasks returns the tasks, of all open workspaces, that the caller may see.
// A caller who is not signed in sees all of them, but on a server in cloud mode
// they are not named to that caller.
func (h *Handler) namedTasks(r *http.Request) taskNames {
	p := principalFromRequest(r)
	if p == nil {
		return taskNames{all: !h.cloudMode}
	}
	var stores []*store.Store
	if s, ok := h.currentStore(); ok {
		stores = append(stores, s)
	}
	if h.workspace != nil {
		for _, snap := range h.workspace.AllActiveSnapshots() {
			if snap.Store != nil {
				stores = append(stores, snap.Store)
			}
		}
	}
	names := taskNames{signedIn: true, ids: map[string]bool{}}
	for _, s := range stores {
		for _, t := range s.TasksForPrincipal(r.Context(), p, true) {
			names.ids[t.ID.String()], names.ids[t.ID.String()[:8]] = true, true
		}
	}
	return names
}

// has reports whether the task may be named. An empty id is no task.
func (n taskNames) has(id string) bool { return id == "" || n.all || n.ids[id] }

// label takes the id of a task that may not be named off a label like
// "run:1a2b3c4d".
func (n taskNames) label(label string) string {
	kind, id, _ := strings.Cut(label, ":")
	if n.has(id) {
		return label
	}
	return kind
}

// runningProcesses returns the running agents, without those of tasks that a
// signed-in caller may not see. An error counts as none.
func (h *Handler) runningProcesses(named taskNames) []executor.Process {
	processes, _ := h.runner.ListProcesses()
	return slices.DeleteFunc(slices.Clone(processes), func(p executor.Process) bool {
		return p.State != "running" || (named.signedIn && !named.has(p.TaskID))
	})
}
