// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var failLookPath = failure.New(failure.Unprocessable, "look_path_invalid",
	"One of the patterns is not valid. Use the format of .gitignore, such as migrations/ or *.sql, without .. or !.")

// tasksToLookAt has the waiting tasks with changes that a person looks at before they
// land.
//
//ts:export TasksToLookAt
type tasksToLookAt struct {
	Files map[uuid.UUID][]look.File `json:"files"`
}

// ListTasksToLookAt answers GET …/tasks/to-look-at.
func (b *Board) ListTasksToLookAt(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var mu sync.Mutex
	answer := tasksToLookAt{map[uuid.UUID][]look.File{}}
	var each errgroup.Group
	each.SetLimit(8) // each runs git
	for _, task := range b.Store.ListTasks(ctx, false) {
		if task.Status != store.TaskStatusWaiting {
			continue
		}
		each.Go(func() error {
			// One whose changes cannot be read says so when its work is accepted.
			if files, _ := b.ChangesToLookAt(ctx, &task); len(files) > 0 {
				mu.Lock()
				answer.Files[task.ID] = files
				mu.Unlock()
			}
			return nil
		})
	}
	_ = each.Wait() // none returns an error
	reply.JSON(w, http.StatusOK, answer)
}
