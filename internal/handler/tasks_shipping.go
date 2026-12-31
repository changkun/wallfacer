// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// taskShipping is how far the work of a task has come, in each repository that it
// changed. There is nothing before it is accepted, and while a finished task goes on
// it is about the work that has landed.
//
//ts:export TaskShipping
type taskShipping struct {
	Ways []shipping.Way `json:"ways"`
}

// TaskShipping answers with how far the work of a task has come.
func (b *Board) TaskShipping(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.Store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, core.FailTaskNotFound, nil)
		return
	}
	parts := map[string][]shipping.Work{} // by folder, the newest first
	for _, work := range core.WorkOfTasks([]store.Task{*task}) {
		parts[work.Folder] = append(parts[work.Folder], work)
	}
	maps.DeleteFunc(parts, func(folder string, _ []shipping.Work) bool { return folder == "" || !gitref.HasCommit(folder) })
	names := slices.Sorted(maps.Keys(parts))
	shown, record := core.RepositoryNames(names), b.Record()

	answer := taskShipping{Ways: []shipping.Way{}}
	for i, folder := range names {
		chosen := record.ShippingFor(folder)
		chosen.Land = b.LandingOf(r.Context(), task, folder)
		source := b.ShippingOf(r.Context(), folder, chosen)
		source.Name = shown[i]
		b.FollowPulls(r.Context(), []shipping.Source{source}, []store.Task{*task})
		for _, work := range parts[folder] {
			if way, accepted := source.Way(r.Context(), work, chosen); accepted {
				answer.Ways = append(answer.Ways, way)
				break
			}
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}
