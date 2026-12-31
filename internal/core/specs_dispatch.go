// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failSpecsNotDispatched = failure.New(failure.Invalid, "spec_dispatch_refused",
		"No tasks were created. The specs that prevented it are listed below.")

	// The reasons that are given for a single spec.
	failSpecArchived = failure.New(failure.Unprocessable, "spec_archived",
		"This spec is archived. Unarchive it first.")
	failSpecComplete = failure.New(failure.Unprocessable, "spec_complete",
		"This spec is already complete. Reopen it to build it again.")
	failSpecNotValidated = failure.New(failure.Unprocessable, "spec_not_validated",
		"This spec is not validated. Validate it first.")
	failSpecDispatched = failure.New(failure.Unprocessable, "spec_already_dispatched",
		"This spec already has a task on the board.")
	failSpecNoLeaves = failure.New(failure.Unprocessable, "spec_without_leaves",
		"None of the specs below this one can be dispatched.")
	failSpecNotDispatched = failure.New(failure.Unprocessable, "spec_not_dispatched",
		"This spec has no task on the board.")
	failSpecTaskCommitting = failure.New(failure.Conflict, "spec_task_committing",
		"The task of this spec is being merged. Try again when that is done.")
	failSpecTaskNotCancelled = failure.New(failure.Fault, "spec_task_not_cancelled",
		"The task of this spec could not be cancelled. Try again.")
	failSpecTaskNotStarted = failure.New(failure.Fault, "spec_task_not_started",
		"The task is on the board but could not be started. Start it there.")
)

// SpecError says why one spec of a request was left out.
//
//ts:export SpecRefusal
type SpecError struct {
	SpecPath string `json:"spec_path"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	// Missing are the names in depends_on that do not exist, when this is the reason.
	Missing []string `json:"missing,omitempty"`
}

// missing returns the names in depends_on that do not exist, when a change was refused for them.
func (f *Refusal) missing() []string {
	if missing, ok := errors.AsType[*spec.MissingDependencyError](f.Cause); ok {
		return missing.Names
	}
	return nil
}

// naming is what a chat says of a refusal: its sentence, with the names that it is about.
func naming(message string, names []string) string {
	if len(names) == 0 {
		return message
	}
	return message + " (" + strings.Join(names, ", ") + ")"
}

// SpecTask is a spec with the task that was created from it.
//
//ts:export SpecTask
type SpecTask struct {
	SpecPath string `json:"spec_path"`
	TaskID   string `json:"task_id"`
}

// DispatchResult has the specs that got a task, and those that were left out.
//
//ts:export SpecDispatchResult
type DispatchResult struct {
	Dispatched []SpecTask  `json:"dispatched"`
	Errors     []SpecError `json:"errors"`
}

// NewSpecError lists a spec with the reason for leaving it out. A fault of the
// server is logged, because the answer to the request does not tell of it.
func NewSpecError(path string, why *Refusal) SpecError {
	if why.Failure.OfServer() {
		logger.Core.Error("spec left out of a request", "spec", path, "code", why.Failure.Code(), "error", why.Cause)
	}
	return SpecError{SpecPath: path, Code: why.Failure.Code(), Message: why.Failure.Message(), Missing: why.missing()}
}

// DispatchSpecs makes a task of each spec, with the text of the spec as its
// prompt, and links the spec to it. Specs that cannot be dispatched are left out
// and listed, unless one of the paths is a parent: then it is all or nothing. So
// is one whose task stays in the backlog although it was to start with run.
func (b *Board) DispatchSpecs(ctx context.Context, places []spec.Place, paths []string, run bool) (DispatchResult, *Refusal) {
	if len(paths) == 0 {
		return DispatchResult{}, &Refusal{Failure: FailSpecPathMissing}
	}
	plan := spec.PlanDispatch(places, b.SpecPlaces(), paths)
	refused := make([]SpecError, 0, len(plan.Refused))
	for _, ref := range plan.Refused {
		refused = append(refused, NewSpecError(ref.Path, specRefusal(ref.Err)))
	}
	if len(plan.Specs) == 0 || (plan.Whole && len(refused) > 0) {
		return DispatchResult{Errors: refused}, &Refusal{Failure: failSpecsNotDispatched, Details: map[string]any{"errors": refused}}
	}
	undo, err := plan.Link()
	if err != nil {
		return DispatchResult{}, &Refusal{Failure: failSpecNotSaved, Cause: err}
	}
	tasks, err := b.MakeTasks(ctx, store.TriggerUser, WhenMade(run), b.dispatchedTasks(ctx, plan)...)
	if len(tasks) == 0 {
		return DispatchResult{}, &Refusal{Failure: FailTaskNotSaved, Cause: errors.Join(err, undo())}
	}
	plan.Commit(ctx)

	dispatched := make([]SpecTask, len(tasks))
	for i, task := range tasks {
		dispatched[i] = SpecTask{SpecPath: task.SpecSourcePath, TaskID: task.ID.String()}
		if run && task.Status == store.TaskStatusBacklog && task.QueuedAt == nil {
			refused = append(refused, NewSpecError(task.SpecSourcePath, &Refusal{Failure: failSpecTaskNotStarted, Cause: err}))
		}
	}
	return DispatchResult{Dispatched: dispatched, Errors: refused}, nil
}

// dispatchedTasks describes the tasks that a plan makes.
func (b *Board) dispatchedTasks(ctx context.Context, plan spec.DispatchPlan) []store.TaskCreateOptions {
	options := make([]store.TaskCreateOptions, len(plan.Specs))
	for i, p := range plan.Specs {
		options[i] = store.TaskCreateOptions{
			ID:               p.TaskID,
			CreatedBy:        PersonIn(ctx),
			Title:            cmp.Or(p.Spec.Title, spec.TitleFromFilename(p.File.Path)),
			Prompt:           p.Spec.Body,
			SpecSourcePath:   p.File.Path,
			SpecSourceFolder: p.File.Folder,
			Project:          b.ProjectAfter(b.projectOfSpec(p.File.Folder, p.File.Path)),
			DependsOn:        p.WaitsFor,
		}
	}
	return options
}

// UndispatchSpec cancels the task of one spec and takes it out of the spec,
// without a commit. It returns the change and the id of the task.
func (b *Board) UndispatchSpec(ctx context.Context, s *store.Store, places []spec.Place, path string) (change spec.Change, taskID string, refused *Refusal) {
	f, found := spec.Find(places, path)
	if !found {
		return change, "", &Refusal{Failure: FailSpecNotFound}
	}
	parsed, err := f.Read()
	if err != nil {
		return change, "", specRefusal(err)
	}
	if parsed.DispatchedTaskID == nil {
		return change, "", &Refusal{Failure: failSpecNotDispatched}
	}
	id := *parsed.DispatchedTaskID
	if err := b.cancelLinkedTask(ctx, s, id); err != nil {
		if _, landing := errors.AsType[*work.StatusError](err); landing {
			return change, "", &Refusal{Failure: failSpecTaskCommitting, Cause: err}
		}
		return change, "", &Refusal{Failure: failSpecTaskNotCancelled, Cause: err}
	}
	if change, err = f.Unlink(); err != nil {
		return change, "", specRefusal(err)
	}
	return change, id, nil
}

// cancelLinkedTask cancels the task that a spec names, with the agent that works
// on it. Nothing is left to do for a task that is finished or gone.
func (b *Board) cancelLinkedTask(ctx context.Context, s *store.Store, link string) error {
	id, err := uuid.Parse(link)
	if err != nil {
		return nil //nolint:nilerr // not a link to any task
	}
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil //nolint:nilerr // the task was deleted
	}
	if task.Status.IsFinished() {
		return nil
	}
	if _, err := b.Work.Cancel(ctx, id); err != nil {
		return fmt.Errorf("cancel task %s: %w", id, err)
	}
	return nil
}
