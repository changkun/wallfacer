// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failSpecsNotDispatched = newFailure(http.StatusBadRequest, "spec_dispatch_refused",
		"No tasks were created. The specs that prevented it are listed below.")
	failSpecsNotUndispatched = newFailure(http.StatusBadRequest, "spec_undispatch_refused",
		"No tasks were removed. The specs that prevented it are listed below.")

	// The reasons that are given for a single spec.
	failSpecArchived = newFailure(http.StatusUnprocessableEntity, "spec_archived",
		"This spec is archived. Unarchive it first.")
	failSpecComplete = newFailure(http.StatusUnprocessableEntity, "spec_complete",
		"This spec is already complete. Mark it as stale to build it again.")
	failSpecNotValidated = newFailure(http.StatusUnprocessableEntity, "spec_not_validated",
		"This spec is not validated. Validate it first.")
	failSpecDispatched = newFailure(http.StatusUnprocessableEntity, "spec_already_dispatched",
		"This spec already has a task on the board.")
	failSpecNoLeaves = newFailure(http.StatusUnprocessableEntity, "spec_without_leaves",
		"None of the specs below this one can be dispatched.")
	failSpecNotDispatched = newFailure(http.StatusUnprocessableEntity, "spec_not_dispatched",
		"This spec has no task on the board.")
	failSpecTaskCommitting = newFailure(http.StatusConflict, "spec_task_committing",
		"The task of this spec is being merged. Try again when that is done.")
	failSpecTaskNotCancelled = newFailure(http.StatusInternalServerError, "spec_task_not_cancelled",
		"The task of this spec could not be cancelled. Try again.")
	failSpecTaskNotStarted = newFailure(http.StatusInternalServerError, "spec_task_not_started",
		"The task is on the board but could not be started. Start it there.")
)

// specError says why one spec of a request was left out.
//
//ts:export SpecRefusal
type specError struct {
	SpecPath string `json:"spec_path"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	// Missing are the names in depends_on that do not exist, when this is the reason.
	Missing []string `json:"missing,omitempty"`
}

// missing returns the names in depends_on that do not exist, when a change was refused for them.
func (f *refusal) missing() []string {
	if missing, ok := errors.AsType[*spec.MissingDependencyError](f.cause); ok {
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

//ts:export SpecTask
type specTask struct {
	SpecPath string `json:"spec_path"`
	TaskID   string `json:"task_id"`
}

//ts:export SpecDispatchResult
type dispatchResponse struct {
	Dispatched []specTask  `json:"dispatched"`
	Errors     []specError `json:"errors"`
}

//ts:export SpecUndispatchResult
type undispatchResponse struct {
	Undispatched []specTask  `json:"undispatched"`
	Errors       []specError `json:"errors"`
}

// newSpecError lists a spec with the reason for leaving it out. A fault of the
// server is logged, because the answer to the request does not tell of it.
func newSpecError(path string, why *refusal) specError {
	if why.failure.Status() >= http.StatusInternalServerError {
		logger.Handler.Error("spec left out of a request", "spec", path, "code", why.failure.Code(), "error", why.cause)
	}
	return specError{SpecPath: path, Code: why.failure.Code(), Message: why.failure.Message(), Missing: why.missing()}
}

// dispatchSpecs makes a task of each spec, with the text of the spec as its
// prompt, and links the spec to it. Specs that cannot be dispatched are left out
// and listed, unless one of the paths is a parent: then it is all or nothing. So
// is one whose task stays in the backlog although it was to start with run.
func (b *Board) dispatchSpecs(ctx context.Context, folders, paths []string, run bool) (dispatchResponse, *refusal) {
	if len(paths) == 0 {
		return dispatchResponse{}, &refusal{failure: failSpecPathMissing}
	}
	plan := spec.PlanDispatch(folders, b.Folders(), paths)
	refused := make([]specError, 0, len(plan.Refused))
	for _, ref := range plan.Refused {
		refused = append(refused, newSpecError(ref.Path, specRefusal(ref.Err)))
	}
	if len(plan.Specs) == 0 || (plan.Whole && len(refused) > 0) {
		return dispatchResponse{Errors: refused}, &refusal{failure: failSpecsNotDispatched, details: map[string]any{"errors": refused}}
	}
	undo, err := plan.Link()
	if err != nil {
		return dispatchResponse{}, &refusal{failure: failSpecNotSaved, cause: err}
	}
	then := work.Wait
	if run {
		then = work.Start
	}
	tasks, err := b.create(ctx, store.TriggerUser, then, b.dispatchedTasks(ctx, plan)...)
	if len(tasks) == 0 {
		return dispatchResponse{}, &refusal{failure: failTaskNotSaved, cause: errors.Join(err, undo())}
	}
	plan.Commit(ctx)

	dispatched := make([]specTask, len(tasks))
	for i, task := range tasks {
		dispatched[i] = specTask{SpecPath: task.SpecSourcePath, TaskID: task.ID.String()}
		if run && task.Status == store.TaskStatusBacklog {
			why := &refusal{failure: failParallelLimit}
			if err != nil {
				why = &refusal{failure: failSpecTaskNotStarted, cause: err}
			}
			refused = append(refused, newSpecError(task.SpecSourcePath, why))
		}
	}
	return dispatchResponse{Dispatched: dispatched, Errors: refused}, nil
}

// dispatchedTasks describes the tasks that a plan makes.
func (b *Board) dispatchedTasks(ctx context.Context, plan spec.DispatchPlan) []store.TaskCreateOptions {
	options := make([]store.TaskCreateOptions, len(plan.Specs))
	for i, p := range plan.Specs {
		options[i] = store.TaskCreateOptions{
			ID:               p.TaskID,
			Title:            cmp.Or(p.Spec.Title, spec.TitleFromFilename(p.File.Path)),
			Prompt:           p.Spec.Body,
			SpecSourcePath:   p.File.Path,
			SpecSourceFolder: p.File.Folder,
			Project:          b.projectAfter(b.projectOfSpec(p.File.Folder, p.File.Path)),
			DependsOn:        p.WaitsFor,
		}
		setOwner(ctx, &options[i])
	}
	return options
}

// undispatchSpecs cancels the tasks of dispatched specs and makes the specs
// validated and free of a task again.
func (b *Board) undispatchSpecs(w http.ResponseWriter, r *http.Request, folders []string, req *specTransitionRequest) {
	if len(req.Paths) == 0 {
		fail(w, r, failSpecPathMissing, nil)
		return
	}
	s := b.store
	resp := undispatchResponse{Undispatched: []specTask{}, Errors: []specError{}}
	var changed []spec.Change
	for _, path := range req.Paths {
		change, taskID, refused := b.undispatchSpec(r.Context(), s, folders, path)
		if refused != nil {
			resp.Errors = append(resp.Errors, newSpecError(path, refused))
			continue
		}
		changed = append(changed, change)
		resp.Undispatched = append(resp.Undispatched, specTask{SpecPath: path, TaskID: taskID})
	}
	spec.CommitAll(r.Context(), changed, "undispatch")
	if len(changed) == 0 {
		failWith(w, r, failSpecsNotUndispatched, nil, map[string]any{"errors": resp.Errors})
		return
	}
	reply.JSON(w, http.StatusOK, resp)
}

// undispatchSpec cancels the task of one spec and takes it out of the spec,
// without a commit. It returns the change and the id of the task.
func (b *Board) undispatchSpec(ctx context.Context, s *store.Store, folders []string, path string) (change spec.Change, taskID string, refused *refusal) {
	f, found := spec.Find(folders, path)
	if !found {
		return change, "", &refusal{failure: failSpecNotFound}
	}
	parsed, err := f.Read()
	if err != nil {
		return change, "", specRefusal(err)
	}
	if parsed.DispatchedTaskID == nil {
		return change, "", &refusal{failure: failSpecNotDispatched}
	}
	id := *parsed.DispatchedTaskID
	if err := b.cancelLinkedTask(ctx, s, id); errors.Is(err, errTaskHidden) {
		return change, "", &refusal{failure: failTaskNotFound}
	} else if _, landing := errors.AsType[*work.StatusError](err); landing {
		return change, "", &refusal{failure: failSpecTaskCommitting, cause: err}
	} else if err != nil {
		return change, "", &refusal{failure: failSpecTaskNotCancelled, cause: err}
	}
	if change, err = f.Unlink(); err != nil {
		return change, "", specRefusal(err)
	}
	return change, id, nil
}

// errTaskHidden is returned for a task that the caller may not see.
var errTaskHidden = errors.New("the task belongs to somebody else")

// cancelLinkedTask cancels the task that a spec names, with the agent that works
// on it. Nothing is left to do for a task that is finished or gone. It fails with
// errTaskHidden for one that the caller may not see.
func (b *Board) cancelLinkedTask(ctx context.Context, s *store.Store, link string) error {
	id, err := uuid.Parse(link)
	if err != nil {
		return nil //nolint:nilerr // not a link to any task
	}
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil //nolint:nilerr // the task was deleted
	}
	if !principalFrom(ctx).Sees(task) {
		return errTaskHidden
	}
	if task.Status == store.TaskStatusDone || task.Status == store.TaskStatusCancelled {
		return nil
	}
	if _, err := b.work.Cancel(ctx, id); err != nil {
		return fmt.Errorf("cancel task %s: %w", id, err)
	}
	return nil
}
