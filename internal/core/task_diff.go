// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// FailTaskDiff is a task whose changes git cannot tell.
var FailTaskDiff = failure.New(failure.Fault, "task_diff_failed",
	"The changes of this task could not be loaded. Check that its working copy is intact.")

// readPatches returns what a task has changed, and the task that this is of: it may be changed
// meanwhile, and its working copy can go while it is read.
func (b *Board) readPatches(ctx context.Context, task *store.Task) (*store.Task, []place.Patch, error) {
	for {
		patches, err := b.place.Work(task).Patches(ctx)
		if err == nil {
			return task, patches, nil
		}
		now, getErr := b.Store.GetTask(ctx, task.ID)
		if getErr != nil || now.UpdatedAt.Equal(task.UpdatedAt) {
			return task, nil, err
		}
		task = now
	}
}
