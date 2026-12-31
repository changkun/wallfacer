// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"latere.ai/x/wallfacer/internal/graph"
	"latere.ai/x/wallfacer/internal/reply"
)

// GetGraph returns the unified spec+task dependency graph the Map renders and
// drives. It composes the sources that the spec tree and the task list already
// use, then defers all node/edge derivation to the pure internal/graph builder.
//
// Query param: archived=1 (or true) includes archived specs and tasks,
// matching the Map's "Show archived" toggle. Default excludes them.
func (b *Board) GetGraph(w http.ResponseWriter, r *http.Request) {
	s := b.store
	archived := r.URL.Query().Get("archived")
	includeArchived := archived == "1" || archived == "true"

	tree := b.specTree()
	// Archived tasks are always read: one that is done satisfies those that wait
	// for it, shown or not.
	tasks := s.ListTasks(r.Context(), true)

	g := graph.Build(tree.Nodes, tasks, includeArchived)
	reply.JSON(w, http.StatusOK, g)
}
