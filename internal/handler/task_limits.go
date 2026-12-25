// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/google/uuid"
	"latere.ai/x/pkg/statemachine"

	"latere.ai/x/wallfacer/internal/store"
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

// failStatusChange answers a change of status that the store did not make.
func failStatusChange(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, statemachine.ErrInvalidTransition) {
		fail(w, r, failTaskStatus, err)
		return
	}
	fail(w, r, failTaskNotSaved, err)
}

// checkConcurrencyAndUpdateStatus acquires promoteMu, enforces the regular
// in-progress concurrency limit, and calls store.UpdateTaskStatus. It writes
// the appropriate HTTP error response and returns false on any failure;
// on success it returns true with the mutex already released.
func (h *Handler) checkConcurrencyAndUpdateStatus(w http.ResponseWriter, r *http.Request, id uuid.UUID, newStatus store.TaskStatus) bool {
	promoteMu.Lock()
	defer promoteMu.Unlock()

	regularInProgress := h.countGlobalInProgress()
	if regularInProgress >= h.maxConcurrentTasks() {
		failWith(w, r, failParallelLimit, nil, map[string]any{"limit": h.maxConcurrentTasks()})
		return false
	}
	s := h.currentStore()
	if err := s.UpdateTaskStatus(r.Context(), id, newStatus); err != nil {
		failStatusChange(w, r, err)
		return false
	}
	return true
}

// promoteMu serializes auto-promotion so two simultaneous state changes
// cannot both promote a task, exceeding the concurrency limit. It is shared
// across tryAutoPromote, tryAutoTest, tryAutoSubmit, SubmitFeedback,
// ResumeTask, SyncTask, and checkAndSyncWaitingTasks — any code path that
// transitions a task to in_progress or committing.
var promoteMu sync.Mutex

// countGlobalInProgress returns the number of non-test in-progress tasks in
// the currently viewed workspace group. Parallel limits
// (WALLFACER_MAX_PARALLEL) are scoped per group so each group has its own
// independent concurrency budget; tasks still running in other groups after
// a switch do not consume this budget.
func (h *Handler) countGlobalInProgress() int {
	total := 0
	h.forCurrentStore(func(s *store.Store, _ []string) {
		total += s.CountRegularInProgress()
	})
	return total
}

// countGlobalTestsInProgress returns the number of test-run in-progress tasks
// in the currently viewed workspace group. Scoped per-group for the same
// reason as countGlobalInProgress.
func (h *Handler) countGlobalTestsInProgress(ctx context.Context) int {
	total := 0
	h.forCurrentStore(func(s *store.Store, _ []string) {
		inProgress, _ := s.ListTasksByStatus(ctx, store.TaskStatusInProgress)
		for i := range inProgress {
			if inProgress[i].IsTestRun {
				total++
			}
		}
	})
	return total
}
