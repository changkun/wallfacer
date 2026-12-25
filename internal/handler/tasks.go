// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var failSearchTooShort = newFailure(http.StatusBadRequest, "task_search_too_short",
	"Type at least two characters to search the tasks.")

// SearchTasks answers GET /api/tasks/search with the tasks that q asks for:
// #tag and #"two words" name tags, and every other word has to be in the title,
// the prompt, the tags or the oversight, or begin the id.
func (h *Handler) SearchTasks(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		fail(w, r, failSearchTooShort, nil)
		return
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	results, err := s.SearchTasks(r.Context(), principalFromRequest(r), q)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	httpjson.Write(w, http.StatusOK, results)
}

// ListSummaries returns the immutable summaries of the completed tasks.
// Unlike ListTasks, it reads summary.json files directly without loading the
// full task.json, making it efficient for cost dashboards and analytics.
// Tasks that completed before summary.json was introduced are omitted.
func (h *Handler) ListSummaries(w http.ResponseWriter, r *http.Request) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	summaries, err := s.ListSummaries(r.Context(), principalFromRequest(r))
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	if summaries == nil {
		summaries = []store.TaskSummary{}
	}
	httpjson.Write(w, http.StatusOK, summaries)
}

// ListTasks answers GET /api/tasks: the live tasks, in the order of the board.
// With archived=true it answers a page of the archived tasks instead; before,
// limit and q belong to that list. include_archived=true adds all archived tasks
// to the live ones.
func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	if query.Get("archived") == "true" {
		h.listArchived(w, r, s, query)
		return
	}
	for _, field := range []string{"before", "limit", "q"} {
		if query.Has(field) {
			failWith(w, r, failTaskListQuery, nil, map[string]any{"field": field})
			return
		}
	}
	includeArchived := query.Get("include_archived") == "true"
	// GET /api/tasks applies org-scoped filtering in cloud mode when the
	// request carried JWT claims; local-mode callers (principal == nil)
	// get the unfiltered list identical to today's behavior.
	tasks := s.TasksForPrincipal(r.Context(), principalFromRequest(r), includeArchived)
	if tasks == nil {
		tasks = []store.Task{}
	}
	if q := r.URL.Query().Get("failure_category"); q != "" {
		category, ok2 := store.ParseFailureCategory(q)
		if !ok2 {
			fail(w, r, failTaskFailureCategory, nil)
			return
		}
		tasks = filterByFailureCategory(tasks, category)
	}
	httpjson.Write(w, http.StatusOK, tasks)
}

// filterByFailureCategory returns only those tasks whose FailureCategory
// matches cat. The input slice is not modified; a new slice is returned.
func filterByFailureCategory(tasks []store.Task, cat store.FailureCategory) []store.Task {
	filtered := make([]store.Task, 0, len(tasks))
	for _, t := range tasks {
		if t.FailureCategory == cat {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

// CreateTask creates a new task in backlog status, with everything the request
// asks for or, when some of it cannot be used, not at all.
func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		taskText
		taskSettings
	}](w, r)
	if !ok {
		return
	}
	if refused := cmp.Or(h.checkText(req.taskText), h.checkSettings(req.taskSettings)); refused != nil {
		refused.answer(w, r)
		return
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	if refused := checkDependencies(r.Context(), s, uuid.Nil, req.DependsOn); refused != nil {
		refused.answer(w, r)
		return
	}
	opts := req.options(r)
	req.apply(&opts)
	task, err := s.CreateTaskWithOptions(r.Context(), opts)
	if err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	h.afterCreate(r.Context(), task)
	httpjson.Write(w, http.StatusCreated, task)
}

// afterCreate records that a person created the task and has it named.
func (h *Handler) afterCreate(ctx context.Context, task *store.Task) {
	h.insertEventOrLog(ctx, task.ID, store.EventTypeStateChange,
		store.NewStateChangeData("", store.TaskStatusBacklog, store.TriggerUser, nil))
	h.runner.GenerateTitleBackground(task.ID, task.Prompt)
}

// UpdateTask handles PATCH requests: status transitions, position, prompt, etc.
func (h *Handler) UpdateTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeBody[struct {
		taskSettings
		Status         *store.TaskStatus `json:"status"`
		Position       *int              `json:"position"`
		Prompt         *string           `json:"prompt"`
		Criteria       *string           `json:"criteria"`
		FreshStart     *bool             `json:"fresh_start"`
		MountWorktrees *bool             `json:"mount_worktrees"`
		DependsOn      *[]string         `json:"depends_on"`
		Tags           *[]string         `json:"tags"`
		// Archived flips the archived flag (replaces POST /archive,/unarchive).
		Archived *bool `json:"archived"`
		// Deleted=false restores a soft-deleted task (replaces POST /restore).
		// Soft-delete itself uses DELETE /api/tasks/{id}, not PATCH.
		Deleted *bool `json:"deleted"`
		// ScheduledAt uses json.RawMessage so we can distinguish "absent" (nil)
		// from explicitly-sent "null" (clear the schedule) or a valid time (set it).
		ScheduledAt jsontext.Value `json:"scheduled_at"`
	}](w, r)
	if !ok {
		return
	}

	s, ok2 := h.requireStore(w, r)
	if !ok2 {
		return
	}

	// Restore (deleted=false) operates on a tombstoned task, which the
	// GetTask lookup below would not find. Handle it up front. Only
	// deleted=false is accepted; soft-delete uses DELETE /api/tasks/{id}.
	if req.Deleted != nil {
		if *req.Deleted {
			fail(w, r, failTaskDeleteByChange, nil)
			return
		}
		if err := h.applyRestore(r.Context(), id); errors.Is(err, store.ErrNotDeleted) {
			fail(w, r, failTaskNotInTrash, nil)
			return
		} else if err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
		restored, err := s.GetTask(r.Context(), id)
		if err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
		httpjson.Write(w, http.StatusOK, restored)
		return
	}

	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}

	if refused := h.checkSettings(req.taskSettings); refused != nil {
		refused.answer(w, r)
		return
	}
	if req.Prompt != nil && strings.TrimSpace(*req.Prompt) == "" {
		fail(w, r, failTaskPromptMissing, nil)
		return
	}
	if refused := checkDependencies(r.Context(), s, id, value(req.DependsOn)); refused != nil {
		refused.answer(w, r)
		return
	}

	// Archived flag flip (replaces POST /archive and /unarchive). It is a
	// standalone mutation, independent of status, so it short-circuits.
	if req.Archived != nil {
		if *req.Archived && task.Status != store.TaskStatusDone && task.Status != store.TaskStatusCancelled {
			fail(w, r, failTaskNotOver, nil)
			return
		}
		if err := h.applyArchive(r.Context(), s, *task, *req.Archived); err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
		updated, err := s.GetTask(r.Context(), id)
		if err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
		httpjson.Write(w, http.StatusOK, updated)
		return
	}

	edit := req.edit()
	edit.Prompt, edit.Criteria = req.Prompt, req.Criteria
	edit.FreshStart, edit.MountWorktrees = req.FreshStart, req.MountWorktrees
	if edit.Schedule, err = parseSchedule(req.ScheduledAt); err != nil {
		fail(w, r, failTaskSchedule, err)
		return
	}
	if value(req.Status) == store.TaskStatusBacklog && retryableStatuses[task.Status] {
		edit.Prompt, edit.FreshStart = nil, nil // part of the retry below
	}
	if !edit.Empty() {
		if err := s.EditTask(r.Context(), id, edit); errors.Is(err, store.ErrEditTask) {
			fail(w, r, failTaskNotInBacklog, nil)
			return
		} else if err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
	}

	if req.Position != nil {
		if err := s.UpdateTaskPosition(r.Context(), id, *req.Position); err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
	}

	if req.DependsOn != nil {
		if err := s.UpdateTaskDependsOn(r.Context(), id, *req.DependsOn); err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
	}

	if req.Tags != nil {
		if err := s.UpdateTaskTags(r.Context(), id, *req.Tags); err != nil {
			fail(w, r, failTaskNotSaved, err)
			return
		}
	}

	if req.Status != nil {
		oldStatus := task.Status
		newStatus := *req.Status

		// Cancel is a side-effecting transition (kill container, clean
		// worktrees, cascade to routine children) that bypasses the state
		// machine. Intercept it before the routine guard and agent-session-lock
		// check below so cancelling a routine card still runs its cascade,
		// matching the old POST /api/tasks/{id}/cancel behavior.
		if newStatus == store.TaskStatusCancelled {
			switch err := h.applyCancel(r.Context(), s, id); {
			case errors.Is(err, errNotCancellable):
				fail(w, r, failTaskNotCancellable, nil)
				return
			case err != nil:
				fail(w, r, failTaskNotSaved, err)
				return
			}
			updated, err := s.GetTask(r.Context(), id)
			if err != nil {
				fail(w, r, failTaskNotSaved, err)
				return
			}
			httpjson.Write(w, http.StatusOK, updated)
			return
		}

		// Routine cards are schedule templates, not executable work. They
		// live outside the normal lifecycle and must stay in backlog; any
		// attempt to move them via the generic PATCH is a programmer
		// error on the client.
		if task.IsRoutine() {
			fail(w, r, failTaskIsRoutine, nil)
			return
		}

		if newStatus == store.TaskStatusInProgress && len(h.currentWorkspaces()) == 0 {
			fail(w, r, failNoWorkspace, nil)
			return
		}

		// A chat about the task may be changing its prompt.
		if oldStatus != newStatus {
			if locked, threadID := h.isTaskLockedByAgent(id.String()); locked {
				failWith(w, r, failTaskChatBusy, nil, map[string]any{"thread_id": threadID})
				return
			}
		}

		// Handle retry: done/failed/waiting/cancelled → backlog
		if newStatus == store.TaskStatusBacklog && retryableStatuses[oldStatus] {
			newPrompt := task.Prompt
			if req.Prompt != nil {
				newPrompt = *req.Prompt
			}
			// Default to resuming the previous session; the client can opt out by sending fresh_start=true.
			freshStart := false
			if req.FreshStart != nil {
				freshStart = *req.FreshStart
			}
			// Only delete the worktree directory and branch on fresh_start.
			// For normal retries the branch holds Claude's committed work;
			// ensureTaskWorktrees will reattach it on the next run.
			if freshStart && len(task.WorktreePaths) > 0 {
				h.runner.CleanupWorktrees(id, task.WorktreePaths, task.BranchName)
			}
			if err := s.ResetTaskForRetry(r.Context(), id, newPrompt, freshStart); err != nil {
				fail(w, r, failTaskNotSaved, err)
				return
			}
			h.insertEventOrLog(r.Context(), id, store.EventTypeStateChange,
				store.NewStateChangeData(oldStatus, store.TaskStatusBacklog, store.TriggerUser, nil))
			h.diffCache.invalidate(id)

			updated, err := s.GetTask(r.Context(), id)
			if err != nil {
				fail(w, r, failTaskNotSaved, err)
				return
			}
			httpjson.Write(w, http.StatusOK, updated)
			return
		}
		// Enforce concurrency limit for manual backlog → in_progress transitions.
		if newStatus == store.TaskStatusInProgress && oldStatus == store.TaskStatusBacklog && !task.IsTestRun {
			if !h.checkConcurrencyAndUpdateStatus(w, r, id, newStatus) {
				return
			}
			h.insertEventOrLog(r.Context(), id, store.EventTypeStateChange,
				store.NewStateChangeData(oldStatus, newStatus, store.TriggerUser, nil))
			h.diffCache.invalidate(id)
			h.cascadeArchiveThreadsForTask(id.String())
			sessionID := ""
			if !task.FreshStart && task.SessionID != nil {
				sessionID = *task.SessionID
			}
			h.runner.RunBackground(id, task.Prompt, sessionID, false)
			updated, err := s.GetTask(r.Context(), id)
			if err != nil {
				fail(w, r, failTaskNotSaved, err)
				return
			}
			httpjson.Write(w, http.StatusOK, updated)
			return
		}

		// Reject any other direct PATCH to in_progress (i.e. from waiting or
		// failed; backlog is handled above). These transitions only flip the
		// status and consume a concurrency slot — they do NOT launch an agent
		// worker, leaving the task stuck in_progress with no worker. Resuming a
		// waiting/failed task must go through ResumeTask/TestTask/SubmitFeedback,
		// which pair the status flip with a RunBackground launch.
		if newStatus == store.TaskStatusInProgress && !task.IsTestRun {
			fail(w, r, failTaskStartByAction, nil)
			return
		}

		if err := s.UpdateTaskStatus(r.Context(), id, newStatus); err != nil {
			failStatusChange(w, r, err)
			return
		}
		h.insertEventOrLog(r.Context(), id, store.EventTypeStateChange,
			store.NewStateChangeData(oldStatus, newStatus, store.TriggerUser, nil))
		h.diffCache.invalidate(id)
		if oldStatus == store.TaskStatusBacklog || oldStatus == store.TaskStatusWaiting {
			h.cascadeArchiveThreadsForTask(id.String())
		}

		if newStatus == store.TaskStatusInProgress && oldStatus == store.TaskStatusBacklog {
			sessionID := ""
			if !task.FreshStart && task.SessionID != nil {
				sessionID = *task.SessionID
			}
			h.runner.RunBackground(id, task.Prompt, sessionID, false)
		}

	}

	updated, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	httpjson.Write(w, http.StatusOK, updated)
}

// retryableStatuses are those from which a task can go back to the backlog.
var retryableStatuses = map[store.TaskStatus]bool{
	store.TaskStatusDone: true, store.TaskStatusFailed: true,
	store.TaskStatusCancelled: true, store.TaskStatusWaiting: true,
}

// parseSchedule reads the scheduled_at of a request: absent for no change, null
// or a zero time to start at any time.
func parseSchedule(raw jsontext.Value) (*store.Schedule, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var at *time.Time
	if err := json.Unmarshal(raw, &at, jsonopt.Read); err != nil {
		return nil, err
	}
	if at != nil && at.IsZero() {
		at = nil
	}
	return &store.Schedule{At: at}, nil
}

var (
	failTaskNotCancellable = newFailure(http.StatusConflict, "task_not_cancellable",
		"The task is over or its changes are being committed, so it cannot be cancelled. Look at its present state.")
	failTaskNotInTrash = newFailure(http.StatusNotFound, "task_not_in_trash",
		"This task is not in the trash. It was restored already or removed for good.")
	failTaskNotOver = newFailure(http.StatusConflict, "task_not_over",
		"Only a task that is done or cancelled can be archived.")
	failTaskChatBusy = newFailure(http.StatusConflict, "task_chat_busy",
		"A chat about this task is at work and may change it. Wait until it is done, or stop it.")
	failTaskIsRoutine = newFailure(http.StatusUnprocessableEntity, "task_is_routine",
		"This is a routine, which runs by its schedule. Change the schedule instead.")
	failTaskDeleteByChange = newFailure(http.StatusBadRequest, "task_delete_by_change",
		"A change of a task cannot delete it. There is a request of its own for that.")
	failTaskFailureCategory = newFailure(http.StatusBadRequest, "task_failure_category_unknown",
		"There is no such kind of failure to show the tasks of.")
	failTaskCommitting = newFailure(http.StatusConflict, "task_committing",
		"The changes of the task are being committed. Delete it when that is done.")
)

// DeleteTask puts a task in the trash, where it stays until it is purged. Its
// agent is stopped, and its working copy does not go into the trash.
func (h *Handler) DeleteTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	req, ok := decodeOptionalBody[struct {
		Reason string `json:"reason"`
	}](w, r)
	if !ok {
		return
	}
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	if _, err := s.GetTask(r.Context(), id); err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	task, err := h.moveToTrash(r.Context(), s, id, req.Reason)
	if task != nil && task.Status == store.TaskStatusInProgress {
		h.runner.StopAgents(id) // also when only the cancellation was stored
	}
	switch {
	case errors.Is(err, errCommitting):
		fail(w, r, failTaskCommitting, nil)
		return
	case err != nil:
		fail(w, r, failTaskNotSaved, err)
		return
	}
	if len(task.WorktreePaths) > 0 {
		h.runner.CleanupWorktrees(id, task.WorktreePaths, task.BranchName)
	}
	h.cascadeArchiveThreadsForTask(id.String())
	w.WriteHeader(http.StatusNoContent)
}

// errCommitting refuses to delete a task whose working copy is in use.
var errCommitting = errors.New("the task is being committed")

// moveToTrash stores that the task is deleted and answers how it was. A running
// one is cancelled as well, because nothing works on it when it is restored. It
// holds promoteMu, so that no automation starts or submits the task meanwhile.
func (h *Handler) moveToTrash(ctx context.Context, s *store.Store, id uuid.UUID, reason string) (*store.Task, error) {
	promoteMu.Lock()
	defer promoteMu.Unlock()
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	switch task.Status {
	case store.TaskStatusCommitting:
		return nil, errCommitting
	case store.TaskStatusInProgress:
		if err := s.CancelTask(ctx, id); err != nil {
			return nil, err
		}
		h.insertEventOrLogTo(ctx, s, id, store.EventTypeStateChange,
			store.NewStateChangeData(task.Status, store.TaskStatusCancelled, store.TriggerUser, nil))
	}
	return task, s.DeleteTask(ctx, id, reason)
}

// applyRestore removes the tombstone from a soft-deleted task, making it
// active again, and reverses the lifecycle-cascade thread archiving.
// Invoked from the PATCH deleted=false path (UpdateTask).
func (h *Handler) applyRestore(ctx context.Context, id uuid.UUID) error {
	s, ok := h.currentStore()
	if !ok {
		return errors.New("no workspaces configured")
	}
	if err := s.RestoreTask(ctx, id); err != nil {
		return err
	}
	h.cascadeUnarchiveThreadsForTask(id.String())
	return nil
}
