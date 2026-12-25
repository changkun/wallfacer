// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"sync"
)

// maxConcurrentTasks returns the configured parallel task limit. Per-group
// overrides (Group.MaxParallel in workspace-groups.json) take precedence
// over the env-file default; a 0 override means "unlimited" for that group.
func (h *Handler) maxConcurrentTasks() int {
	if override, ok := h.currentGroupParallelLimit(false); ok {
		return override
	}
	return h.cachedMaxParallel.Get()
}

// maxTestConcurrentTasks returns the configured parallel test-run limit.
// Same per-group override semantics as maxConcurrentTasks.
func (h *Handler) maxTestConcurrentTasks() int {
	if override, ok := h.currentGroupParallelLimit(true); ok {
		return override
	}
	return h.cachedMaxTestParallel.Get()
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
// transitions a task to in_progress or committing.
var promoteMu sync.Mutex
