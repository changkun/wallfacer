// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failLookFirst = newFailure(http.StatusConflict, "task_look_first",
		"A person looks at some of these changes before they land. Look at them, and accept the work then.")
	failLookPath = newFailure(http.StatusUnprocessableEntity, "look_path_invalid",
		"One of the paths names nothing. Write them as in a .gitignore file, for example migrations/ or *.sql, without .. and without !.")
)

// lookFirst has the changes that a person looks at before they land.
//
//ts:export LookFirst
type lookFirst struct {
	Files []look.File `json:"files"`
}

// tasksToLookAt has the waiting tasks with changes that a person looks at before they
// land.
//
//ts:export TasksToLookAt
type tasksToLookAt struct {
	Files map[uuid.UUID][]look.File `json:"files"`
}

// ListTasksToLookAt answers GET …/tasks/to-look-at.
func (b *Board) ListTasksToLookAt(w http.ResponseWriter, r *http.Request) {
	var mu sync.Mutex
	answer := tasksToLookAt{map[uuid.UUID][]look.File{}}
	var each errgroup.Group
	each.SetLimit(8) // each runs git
	for _, task := range b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), false) {
		if task.Status != store.TaskStatusWaiting {
			continue
		}
		each.Go(func() error {
			// One whose changes cannot be read says so when its work is accepted.
			if files, _ := b.toLookAt(r.Context(), &task); len(files) > 0 {
				mu.Lock()
				answer.Files[task.ID] = files
				mu.Unlock()
			}
			return nil
		})
	}
	_ = each.Wait() // none returns an error
	httpjson.Write(w, http.StatusOK, answer)
}

// toLookAt returns the changes of a task that a person looks at before they land, and
// notes when they cannot be read.
func (b *Board) toLookAt(ctx context.Context, t *store.Task) ([]look.File, error) {
	files, err := b.runner.ToLookAt(ctx, t)
	if err != nil {
		logger.Handler.WarnContext(ctx, "what a person looks at in a task cannot be read", "task", t.ID, "error", err)
	}
	return files, err
}

// needsNoLook reports whether the work of a task is known to have nothing that a person
// looks at first.
func (b *Board) needsNoLook(ctx context.Context, t *store.Task) bool {
	files, err := b.toLookAt(ctx, t)
	return err == nil && len(files) == 0
}
