// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/statemachine"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskNotCancellable = newFailure(http.StatusConflict, "task_not_cancellable",
		"The task is over or its changes are being committed, so it cannot be cancelled. Look at its present state.")
	failTaskNotInTrash = newFailure(http.StatusNotFound, "task_not_in_trash",
		"This task is not in the trash. It was restored already or removed for good.")
	failTaskNotOver = newFailure(http.StatusConflict, "task_not_over",
		"Only a task that is done or cancelled can be archived.")
	failTaskTextChanged = newFailure(http.StatusConflict, "task_text_changed",
		"The text of this task was changed while you wrote. Read the other one, then choose which of them stays.")
	failTaskChatBusy = newFailure(http.StatusConflict, "task_chat_busy",
		"A chat about this task is at work and may change it. Wait until it is done, or stop it.")
	failTaskIsRoutine = newFailure(http.StatusUnprocessableEntity, "task_is_routine",
		"This is a routine, which runs by its schedule. Change the schedule instead.")
	failTaskDeleteByChange = newFailure(http.StatusBadRequest, "task_delete_by_change",
		"A change of a task cannot delete it. There is a request of its own for that.")
)

// taskRefusal is why the store did not change a task, and nil when it did.
func taskRefusal(err error) *refusal {
	if other, ok := errors.AsType[*store.TextChangedError](err); ok {
		return &refusal{failure: failTaskTextChanged, details: map[string]any{"prompt": other.Prompt, "criteria": other.Criteria}}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotDeleted):
		return &refusal{failure: failTaskNotInTrash}
	case errors.Is(err, store.ErrEditTask):
		return &refusal{failure: failTaskNotInBacklog}
	case errors.Is(err, errNotCancellable):
		return &refusal{failure: failTaskNotCancellable}
	case errors.Is(err, statemachine.ErrInvalidTransition):
		return &refusal{failure: failTaskStatus, cause: err}
	default:
		return &refusal{failure: failTaskNotSaved, cause: err}
	}
}

// taskChange is what a request to change a task asks for. What it leaves out
// stays as it is.
type taskChange struct {
	taskSettings
	Prompt         *string           `json:"prompt"`
	Files          *[]uuid.UUID      `json:"files"` // all that the task is to have
	Criteria       *string           `json:"criteria"`
	Was            store.TaskText    `json:"was,omitzero"` // the text that the new one was written for, which has to be there still
	FreshStart     *bool             `json:"fresh_start"`
	MountWorktrees *bool             `json:"mount_worktrees"`
	Flow           *string           `json:"flow"`
	ScheduledAt    jsontext.Value    `json:"scheduled_at"` // null takes the schedule away
	About          jsontext.Value    `json:"about"`        // null for a task that is for nothing outside
	Position       *int              `json:"position"`
	DependsOn      *[]string         `json:"depends_on"`
	Tags           *[]string         `json:"tags"`
	Status         *store.TaskStatus `json:"status"`
	Archived       *bool             `json:"archived"`
	Deleted        *bool             `json:"deleted"` // only false, which restores the task
}

// UpdateTask answers PATCH …/tasks/{id} with the task after the change.
func (b *Board) UpdateTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	c, ok := decodeBody[taskChange](w, r)
	if !ok {
		return
	}
	s := b.store
	if refused := b.changeTask(r.Context(), s, id, c); refused != nil {
		refused.answer(w, r)
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusOK, task)
}

// changeTask makes the change, or returns why it was not made. To restore a task
// and to archive one are changes of their own: the rest of c is then not made.
func (b *Board) changeTask(ctx context.Context, s *store.Store, id uuid.UUID, c *taskChange) *refusal {
	if c.Deleted != nil {
		return b.restoreTask(ctx, s, id, *c.Deleted)
	}
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return &refusal{failure: failTaskNotFound}
	}
	if refused := b.checkChange(ctx, s, id, c); refused != nil {
		return refused
	}
	if c.Archived != nil {
		return b.archiveTask(ctx, s, task, *c.Archived)
	}
	if c.Status == nil {
		return b.editTask(ctx, s, task, c)
	}
	if refused := b.checkMove(task, *c.Status); refused != nil {
		return refused
	}
	if refused := b.editTask(ctx, s, task, c); refused != nil {
		return refused
	}
	return b.moveTask(ctx, s, task, c)
}

// restoreTask takes a task out of the trash, with the chats about it.
func (b *Board) restoreTask(ctx context.Context, s *store.Store, id uuid.UUID, deleted bool) *refusal {
	if deleted {
		return &refusal{failure: failTaskDeleteByChange}
	}
	if err := s.RestoreTask(ctx, id); err != nil {
		return taskRefusal(err)
	}
	b.cascadeUnarchiveThreadsForTask(id.String())
	return nil
}

// checkChange returns why a value in c cannot be used, or nil.
func (h *Handler) checkChange(ctx context.Context, s *store.Store, id uuid.UUID, c *taskChange) *refusal {
	if refused := h.checkSettings(c.taskSettings); refused != nil {
		return refused
	}
	if c.Prompt != nil && strings.TrimSpace(*c.Prompt) == "" {
		return &refusal{failure: failTaskPromptMissing}
	}
	if refused := h.checkWorkflow(value(c.Flow)); refused != nil {
		return refused
	}
	return checkDependencies(ctx, s, id, value(c.DependsOn))
}

// archiveTask puts a task that is over into the archive, or takes one out of it.
func (b *Board) archiveTask(ctx context.Context, s *store.Store, task *store.Task, archived bool) *refusal {
	if archived && task.Status != store.TaskStatusDone && task.Status != store.TaskStatusCancelled {
		return &refusal{failure: failTaskNotOver}
	}
	return taskRefusal(b.applyArchive(ctx, s, *task, archived))
}

// editTask stores what c changes besides the status.
func (b *Board) editTask(ctx context.Context, s *store.Store, task *store.Task, c *taskChange) *refusal {
	edit, err := c.edit(task)
	if err != nil {
		return &refusal{failure: failTaskSchedule, cause: err}
	}
	if c.Files != nil {
		files, refused := b.chosenFiles(*c.Files, s.FilesOf(task.ID), task.Files)
		if refused != nil {
			return refused
		}
		edit.Files = &files
	}
	if c.About != nil {
		about, refused := parseAbout(c.About)
		if refused != nil {
			return refused
		}
		edit.About = &about
	}
	if !edit.Empty() {
		err = s.EditTask(ctx, task.ID, edit)
	}
	if err == nil && c.Position != nil {
		err = s.UpdateTaskPosition(ctx, task.ID, *c.Position)
	}
	if err == nil && c.DependsOn != nil {
		err = s.UpdateTaskDependsOn(ctx, task.ID, *c.DependsOn)
	}
	if err == nil && c.Tags != nil {
		err = s.UpdateTaskTags(ctx, task.ID, *c.Tags)
	}
	return taskRefusal(err)
}

// edit is the part of c that only a task in the backlog takes, except for its
// limits. It fails when the schedule cannot be read.
func (c *taskChange) edit(task *store.Task) (store.TaskEdit, error) {
	edit := c.taskSettings.edit()
	edit.Was, edit.Criteria, edit.MountWorktrees, edit.FlowID = c.Was, c.Criteria, c.MountWorktrees, c.Flow
	if !c.retries(task) { // a retry takes these two itself
		edit.Prompt, edit.FreshStart = c.Prompt, c.FreshStart
	}
	schedule, err := parseSchedule(c.ScheduledAt)
	edit.Schedule = schedule
	return edit, err
}

// retries reports whether c sends a task that has run back to the backlog.
func (c *taskChange) retries(task *store.Task) bool {
	return value(c.Status) == store.TaskStatusBacklog && retryableStatuses[task.Status]
}

// retryableStatuses are those from which a task can go back to the backlog.
var retryableStatuses = map[store.TaskStatus]bool{
	store.TaskStatusDone: true, store.TaskStatusFailed: true,
	store.TaskStatusCancelled: true, store.TaskStatusWaiting: true,
}

// checkMove returns what stands in the way of moving the task, or nil. A request
// can only start, retry or cancel a task. Every other status is where an agent
// or a commit brings it: storing one would leave an agent at work on a task that
// seems to wait, or a commit that never begins.
func (b *Board) checkMove(task *store.Task, to store.TaskStatus) *refusal {
	if to == store.TaskStatusCancelled { // the store knows what can be cancelled
		return nil
	}
	if task.IsRoutine() {
		return &refusal{failure: failTaskIsRoutine}
	}
	if to == store.TaskStatusInProgress && len(b.Folders()) == 0 {
		return &refusal{failure: failNoWorkspace}
	}
	if locked, thread := b.isTaskLockedByAgent(task.ID.String()); locked && to != task.Status {
		return &refusal{failure: failTaskChatBusy, details: map[string]any{"thread_id": thread}}
	}
	switch {
	case to == store.TaskStatusBacklog && retryableStatuses[task.Status],
		to == store.TaskStatusInProgress && task.Status == store.TaskStatusBacklog:
		return nil
	case to == store.TaskStatusInProgress:
		return &refusal{failure: failTaskStartByAction}
	default:
		return &refusal{failure: failTaskStatus}
	}
}

// moveTask cancels, retries or starts a task. checkMove has allowed it.
func (b *Board) moveTask(ctx context.Context, s *store.Store, task *store.Task, c *taskChange) *refusal {
	switch *c.Status {
	case store.TaskStatusCancelled:
		return taskRefusal(b.applyCancel(ctx, s, task.ID))
	case store.TaskStatusBacklog:
		return b.retryTask(ctx, s, task, c)
	default:
		return b.startTask(ctx, s, task.ID)
	}
}

// retryTask puts a task that has run back in the backlog, with a new prompt if c
// has one. Its next run goes on where the last one stopped, unless c asks for a
// fresh start: the branch with the work so far is removed only then.
func (b *Board) retryTask(ctx context.Context, s *store.Store, task *store.Task, c *taskChange) *refusal {
	prompt, fresh := task.Prompt, value(c.FreshStart)
	if c.Prompt != nil {
		prompt = *c.Prompt
	}
	if fresh && len(task.WorktreePaths) > 0 {
		b.runner.CleanupWorktrees(task.ID, task.WorktreePaths, task.BranchName)
	}
	if err := s.ResetTaskForRetry(ctx, task.ID, prompt, fresh); err != nil {
		return taskRefusal(err)
	}
	b.recordMove(ctx, s, task, store.TaskStatusBacklog, store.TriggerUser)
	return nil
}

// startTask starts the agent of a task in the backlog if one more may run. Tests
// have a limit of their own.
func (b *Board) startTask(ctx context.Context, s *store.Store, id uuid.UUID) *refusal {
	// The watchers count and start tasks under the same lock. Without it, both
	// could take the last place.
	promoteMu.Lock()
	defer promoteMu.Unlock()
	task, err := s.GetTask(ctx, id) // the request may have changed it
	if err != nil {
		return &refusal{failure: failTaskNotFound}
	}
	if !task.IsTestRun && !b.hasRoom(s) {
		return &refusal{failure: failParallelLimit, details: map[string]any{"limit": b.maxConcurrentTasks()}}
	}
	if task.Shared != nil { // whoever starts it has read what it says
		if err := s.TextSeen(ctx, id); err != nil {
			return &refusal{failure: failTaskNotSaved, cause: err}
		}
	}
	return taskRefusal(b.startFromBacklog(ctx, s, task, store.TriggerUser))
}

// startNew starts a task that was just made. Without room for one more, the task stays in the
// backlog, where the person finds it.
func (b *Board) startNew(ctx context.Context, id uuid.UUID) (started bool, refused *refusal) {
	refused = b.startTask(ctx, b.store, id)
	if refused != nil && refused.failure == failParallelLimit {
		return false, nil
	}
	return refused == nil, refused
}

// startFromBacklog starts the agent of a task. The caller holds promoteMu and has seen
// that there is room for one more.
func (b *Board) startFromBacklog(ctx context.Context, s *store.Store, task *store.Task, trigger store.Trigger) error {
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		return err
	}
	b.recordMove(ctx, s, task, store.TaskStatusInProgress, trigger)
	b.runner.RunBackground(task.ID)
	return nil
}

// recordMove does what every change of status needs once it is stored. task is
// as it was before. The chats about it are archived when its prompt can no longer
// be changed, which it can in the backlog and while it waits.
func (b *Board) recordMove(ctx context.Context, s *store.Store, task *store.Task, to store.TaskStatus, trigger store.Trigger) {
	if task.Status == store.TaskStatusWaiting {
		b.closeFeedbackWaitingSpan(ctx, s, task.ID)
	}
	b.insertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange,
		store.NewStateChangeData(task.Status, to, trigger, nil))
	b.diffCache.invalidate(task.ID)
	if to != store.TaskStatusBacklog && (task.Status == store.TaskStatusBacklog || task.Status == store.TaskStatusWaiting) {
		b.cascadeArchiveThreadsForTask(task.ID.String())
	}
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
