// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/statemachine"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/optional"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failTaskNotCancellable = failure.New(failure.Conflict, "task_not_cancellable",
		"This task is finished or being merged and cannot be cancelled.")
	failTaskNotInTrash = failure.New(failure.NotFound, "task_not_in_trash",
		"This task is not in the trash. It was restored or permanently deleted.")
	failTaskNotOver = failure.New(failure.Conflict, "task_not_over",
		"Only done or cancelled tasks can be archived.")
	failTaskTextChanged = failure.New(failure.Conflict, "task_text_changed",
		"This text was changed while you were editing. Choose which version to keep.")
	failTaskChatBusy = failure.New(failure.Conflict, "task_chat_busy",
		"A chat is currently working on this task. Wait until it is done, or stop it.")
	failTaskIsRoutine = failure.New(failure.Unprocessable, "task_is_routine",
		"This is a routine. Edit its schedule instead.")
	failTaskDeleteByChange = failure.New(failure.Invalid, "task_delete_by_change",
		"An update cannot delete a task. Use the delete request.")
)

// taskRefusal is why the store did not change a task, and nil when it did.
func taskRefusal(err error) *Refusal {
	if other, ok := errors.AsType[*store.TextChangedError](err); ok {
		return &Refusal{Failure: failTaskTextChanged, Details: map[string]any{"prompt": other.Prompt, "criteria": other.Criteria}}
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotDeleted):
		return &Refusal{Failure: failTaskNotInTrash}
	case errors.Is(err, store.ErrEditTask):
		return &Refusal{Failure: failTaskNotInBacklog}
	case errors.Is(err, statemachine.ErrIllegalTransition):
		return &Refusal{Failure: failTaskStatus, Cause: err}
	default:
		return &Refusal{Failure: FailTaskNotSaved, Cause: err}
	}
}

// TaskChange is what a request to change a task asks for. What it leaves out
// stays as it is.
type TaskChange struct {
	TaskSettings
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

// ChangeTask makes the change, or returns why it was not made. To restore a task
// and to archive one are changes of their own: the rest of c is then not made.
func (b *Board) ChangeTask(ctx context.Context, s *store.Store, id uuid.UUID, c *TaskChange) *Refusal {
	if c.Deleted != nil {
		return b.restoreTask(ctx, s, id, *c.Deleted)
	}
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return &Refusal{Failure: FailTaskNotFound}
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
func (b *Board) restoreTask(ctx context.Context, s *store.Store, id uuid.UUID, deleted bool) *Refusal {
	if deleted {
		return &Refusal{Failure: failTaskDeleteByChange}
	}
	if err := s.RestoreTask(ctx, id); err != nil {
		return taskRefusal(err)
	}
	b.cascadeUnarchiveThreadsForTask(id.String())
	return nil
}

// checkChange returns why a value in c cannot be used, or nil.
func (b *Board) checkChange(ctx context.Context, s *store.Store, id uuid.UUID, c *TaskChange) *Refusal {
	if refused := b.CheckSettings(c.TaskSettings); refused != nil {
		return refused
	}
	if c.Prompt != nil && strings.TrimSpace(*c.Prompt) == "" {
		return &Refusal{Failure: failTaskPromptMissing}
	}
	if refused := b.CheckWorkflow(optional.Value(c.Flow)); refused != nil {
		return refused
	}
	return CheckDependencies(ctx, s, id, optional.Value(c.DependsOn))
}

// archiveTask puts a task that is over into the archive, or takes one out of it.
func (b *Board) archiveTask(ctx context.Context, s *store.Store, task *store.Task, archived bool) *Refusal {
	if archived && !task.Status.IsFinished() {
		return &Refusal{Failure: failTaskNotOver}
	}
	return taskRefusal(b.applyArchive(ctx, s, *task, archived))
}

// editTask stores what c changes besides the status.
func (b *Board) editTask(ctx context.Context, s *store.Store, task *store.Task, c *TaskChange) *Refusal {
	edit, err := c.edit(task)
	if err != nil {
		return &Refusal{Failure: failTaskSchedule, Cause: err}
	}
	if c.Files != nil {
		files, refused := b.ChosenFiles(*c.Files, s.FilesOf(task.ID), task.Files)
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
func (c *TaskChange) edit(task *store.Task) (store.TaskEdit, error) {
	edit := c.Edit()
	edit.Was, edit.Criteria, edit.MountWorktrees, edit.FlowID = c.Was, c.Criteria, c.MountWorktrees, c.Flow
	if !c.retries(task) { // a retry takes these two itself
		edit.Prompt, edit.FreshStart = c.Prompt, c.FreshStart
	}
	schedule, err := parseSchedule(c.ScheduledAt)
	edit.Schedule = schedule
	return edit, err
}

// retries reports whether c sends a task that has run back to the backlog.
func (c *TaskChange) retries(task *store.Task) bool {
	return optional.Value(c.Status) == store.TaskStatusBacklog && work.CanBeginAgain(task.Status)
}

// checkMove returns what stands in the way of moving the task, or nil. A request
// can only start, retry or cancel a task, put it back into the backlog, or take back that it
// starts when there is room. Every other status is where an agent or a commit brings it:
// storing one would leave an agent at work on a task that seems to wait, or a commit that
// never begins.
func (b *Board) checkMove(task *store.Task, to store.TaskStatus) *Refusal {
	if to == store.TaskStatusCancelled { // the store knows what can be cancelled
		return nil
	}
	if task.IsRoutine() {
		return &Refusal{Failure: failTaskIsRoutine}
	}
	if to == store.TaskStatusInProgress && len(b.Folders()) == 0 {
		return &Refusal{Failure: FailNoWorkspace}
	}
	if locked, thread := b.isTaskLockedByAgent(task.ID.String()); locked && to != task.Status {
		return &Refusal{Failure: failTaskChatBusy, Details: map[string]any{"thread_id": thread}}
	}
	switch {
	case to == store.TaskStatusBacklog && (work.CanBeginAgain(task.Status) || task.QueuedAt != nil || task.StartsWhenReady != ""),
		to == store.TaskStatusInProgress && (task.Status == store.TaskStatusBacklog || runsAgain(task)):
		return nil
	case to == store.TaskStatusInProgress:
		return &Refusal{Failure: failTaskStartByAction}
	default:
		return &Refusal{Failure: failTaskStatus}
	}
}

// runsAgain reports whether to start the task is to run it once more. One that waits is not
// over: its agent goes on by a message.
func runsAgain(task *store.Task) bool {
	return work.CanBeginAgain(task.Status) && task.Status != store.TaskStatusWaiting
}

// moveTask cancels, retries or starts a task. checkMove has allowed it.
func (b *Board) moveTask(ctx context.Context, s *store.Store, task *store.Task, c *TaskChange) *Refusal {
	switch *c.Status {
	case store.TaskStatusCancelled:
		return WorkRefusal(b.applyCancel(ctx, s, task.ID), failTaskNotCancellable)
	case store.TaskStatusBacklog:
		if task.Status == store.TaskStatusBacklog {
			return WorkRefusal(b.Work.Unqueue(ctx, task.ID), failTaskStatus)
		}
		return WorkRefusal(b.Work.BeginAgain(ctx, task.ID, optional.Value(c.Prompt), optional.Value(c.FreshStart)), failTaskStatus)
	default:
		if runsAgain(task) {
			return WorkRefusal(b.Work.RunAgain(ctx, task.ID), failTaskStatus)
		}
		return WorkRefusal(b.Work.Start(ctx, task.ID, store.TriggerUser, nil), failTaskStatus)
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
