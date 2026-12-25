// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"maps"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// taskShipping is how far the work of a task has come, in each repository that it
// changed. There is nothing before it is accepted.
//
//ts:export TaskShipping
type taskShipping struct {
	Ways []shipping.Way `json:"ways"`
}

// TaskShipping answers with how far the work of a task has come.
func (b *Board) TaskShipping(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, err := b.store.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	folders := map[string]bool{}
	for folder := range task.WorktreePaths {
		folders[folder] = true
	}
	for folder := range task.CommitHashes {
		folders[folder] = true
	}
	maps.DeleteFunc(folders, func(folder string, _ bool) bool { return !gitutil.HasCommits(folder) })
	names := slices.Sorted(maps.Keys(folders))
	shown, record := repositoryNames(names), b.record()

	answer := taskShipping{Ways: []shipping.Way{}}
	for i, folder := range names {
		chosen := record.ShippingFor(folder)
		source := b.shippingOf(r.Context(), folder, chosen)
		source.Name = shown[i]
		b.rememberPulls(r.Context(), []shipping.Source{source}, []store.Task{*task})
		work := workIn(*task, shipping.TaskName{ID: task.ID, Title: task.Label()}, folder)
		if way, accepted := source.Way(r.Context(), work, chosen); accepted {
			answer.Ways = append(answer.Ways, way)
		}
	}
	httpjson.Write(w, http.StatusOK, answer)
}
