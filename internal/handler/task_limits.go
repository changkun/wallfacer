// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"math"
	"net/http"
	"sync"

	"latere.ai/x/wallfacer/internal/store"
)

// unlimitedTasks is the limit of a workspace that has none, which is stored as
// 0: more tasks than can ever run.
const unlimitedTasks = math.MaxInt32

// maxConcurrentTasks returns how many tasks of the board may run at once: the
// limit of the workspace, or else that of the settings.
func (b *Board) maxConcurrentTasks() int {
	return cmp.Or(ownLimit(b.record().MaxParallel), b.cachedMaxParallel.Get())
}

// maxTestConcurrentTasks returns how many tasks of the board may be tested at
// once, in the same way.
func (b *Board) maxTestConcurrentTasks() int {
	return cmp.Or(ownLimit(b.record().MaxTestParallel), b.cachedMaxTestParallel.Get())
}

// ownLimit returns the limit that a workspace has of its own, 0 when it has none
// of its own.
func ownLimit(stored *int) int {
	switch {
	case stored == nil:
		return 0
	case *stored == 0:
		return unlimitedTasks
	default:
		return *stored
	}
}

var (
	failParallelLimit = newFailure(http.StatusConflict, "parallel_limit",
		"As many tasks are running as may run at the same time. Wait for one to finish, or raise the limit.")
	failTaskStatus = newFailure(http.StatusConflict, "task_status_not_allowed",
		"The task cannot go there from its present state. Look at where it is now.")
	failTaskStartByAction = newFailure(http.StatusConflict, "task_start_needs_action",
		"Moving the task does not start its agent. Send feedback, resume or test it instead.")
)

// promoteMu serializes auto-promotion so two simultaneous state changes
// cannot both promote a task, exceeding the concurrency limit. It is shared
// across tryAutoPromote, tryAutoTest, tryAutoSubmit, SubmitFeedback,
// ResumeTask, SyncTask, and checkAndSyncWaitingTasks — any code path that
// transitions a task to in_progress or committing, on any board: the limit of the
// server is that of all of them together.
//
// Git is asked before it is taken, because one slow repository would hold up every
// workspace. What was found out counts only for a task that has not changed since, see
// [Board.unchanged].
var promoteMu sync.Mutex

var failTaskChanged = newFailure(http.StatusConflict, "task_changed",
	"The task has changed in the meantime, so nothing was done. Look at its present state, and try again.")

// unchanged refuses a task that is not as it was when the caller read it. The caller holds
// promoteMu.
func (b *Board) unchanged(ctx context.Context, read *store.Task) *refusal {
	now, err := b.store.GetTask(ctx, read.ID)
	switch {
	case err != nil:
		return &refusal{failure: failTaskNotFound}
	case now.Status != read.Status || !now.UpdatedAt.Equal(read.UpdatedAt):
		return &refusal{failure: failTaskChanged}
	}
	return nil
}
