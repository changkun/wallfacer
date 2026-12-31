// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"math"
	"net/http"
)

// unlimitedTasks is the limit of a workspace that has none, which is stored as
// 0: more tasks than can ever run.
const unlimitedTasks = math.MaxInt32

// maxConcurrentTasks returns how many tasks of the board may run at once: the
// limit of the workspace, or else that of the settings.
func (b *Board) maxConcurrentTasks() int {
	return cmp.Or(ownLimit(b.record().MaxParallel), b.cachedMaxParallel.Get())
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

// What a task does not allow at the moment.
var (
	failTaskStatus = newFailure(http.StatusConflict, "task_status_not_allowed",
		"The task cannot be moved there from its current status.")
	failTaskStartByAction = newFailure(http.StatusConflict, "task_start_needs_action",
		"Moving this task does not start its agent. Send a message or resume it instead.")
	failTaskPartsOpen = newFailure(http.StatusConflict, "task_parts_open",
		"Parts of this task are not finished.")
	failTaskIsPart = newFailure(http.StatusConflict, "task_is_part",
		"This is only possible for the whole task.")
	failTaskChanged = newFailure(http.StatusConflict, "task_changed",
		"The task has changed in the meantime. Check it and try again.")
)
