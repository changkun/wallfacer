// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failSpecsNotDispatched = newFailure(http.StatusBadRequest, "spec_dispatch_refused",
		"Nothing was sent to the board. Each spec that stood in the way is listed with its reason.")
	failSpecsNotUndispatched = newFailure(http.StatusBadRequest, "spec_undispatch_refused",
		"Nothing was taken back from the board. Each spec is listed with its reason.")

	// The reasons that are given for a single spec.
	failSpecArchived = newFailure(http.StatusUnprocessableEntity, "spec_archived",
		"This spec is archived. Unarchive it first.")
	failSpecComplete = newFailure(http.StatusUnprocessableEntity, "spec_complete",
		"This spec is complete already. Mark it stale first if it has to be built again.")
	failSpecNotValidated = newFailure(http.StatusUnprocessableEntity, "spec_not_validated",
		"This spec is not validated. Validate it first.")
	failSpecDispatched = newFailure(http.StatusUnprocessableEntity, "spec_already_dispatched",
		"This spec has a task on the board already.")
	failSpecNoLeaves = newFailure(http.StatusUnprocessableEntity, "spec_without_leaves",
		"There is no spec below this one that can become a task.")
	failSpecNotDispatched = newFailure(http.StatusUnprocessableEntity, "spec_not_dispatched",
		"This spec has no task on the board.")
	failSpecTaskCommitting = newFailure(http.StatusConflict, "spec_task_committing",
		"The changes of this spec's task are being committed. Take the spec back when that is done.")
	failSpecTaskNotCancelled = newFailure(http.StatusInternalServerError, "spec_task_not_cancelled",
		"The task of this spec could not be cancelled, so the spec keeps it. Try again.")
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
	return specError{SpecPath: path, Code: why.failure.Code(), Message: why.failure.Message()}
}

// dispatchSpecs makes a task of each spec, with the text of the spec as its
// prompt, and links the spec to it. Specs that cannot be dispatched are left out
// and listed, unless one of the paths is a parent: then it is all or nothing.
func (b *Board) dispatchSpecs(w http.ResponseWriter, r *http.Request, folders []string, req *specTransitionRequest) {
	if len(req.Paths) == 0 {
		fail(w, r, failSpecPathMissing, nil)
		return
	}
	plan := spec.PlanDispatch(folders, req.Paths)
	refused := make([]specError, 0, len(plan.Refused))
	for _, ref := range plan.Refused {
		refused = append(refused, newSpecError(ref.Path, specRefusal(ref.Err)))
	}
	if len(plan.Specs) == 0 || (plan.Whole && len(refused) > 0) {
		failWith(w, r, failSpecsNotDispatched, nil, map[string]any{"errors": refused})
		return
	}
	s := b.store
	undo, err := plan.Link()
	if err != nil {
		fail(w, r, failSpecNotSaved, err)
		return
	}
	tasks, err := b.create(r.Context(), b.dispatchedTasks(r, plan)...)
	if err != nil {
		fail(w, r, failTaskNotSaved, errors.Join(err, undo()))
		return
	}
	plan.Commit(r.Context())

	dispatched := make([]specTask, len(tasks))
	for i, task := range tasks {
		b.insertEventOrLog(r.Context(), s, task.ID, store.EventTypeStateChange,
			store.NewStateChangeData("", store.TaskStatusBacklog, store.TriggerUser, nil))
		b.runner.GenerateTitleBackground(task.ID, task.Prompt)
		dispatched[i] = specTask{SpecPath: task.SpecSourcePath, TaskID: task.ID.String()}
		if !req.Run {
			continue
		}
		if err := b.startDispatched(r.Context(), s, task); err != nil {
			refused = append(refused, newSpecError(task.SpecSourcePath, &refusal{failure: failSpecTaskNotStarted, cause: err}))
		}
	}
	reply.JSON(w, http.StatusCreated, dispatchResponse{Dispatched: dispatched, Errors: refused})
}

// dispatchedTasks describes the tasks that a plan makes.
func (b *Board) dispatchedTasks(r *http.Request, plan spec.DispatchPlan) []store.TaskCreateOptions {
	options := make([]store.TaskCreateOptions, len(plan.Specs))
	for i, p := range plan.Specs {
		tags := []string{"spec-dispatched"}
		if track := spec.Track(p.File.Path); track != "" {
			tags = append(tags, track)
		}
		options[i] = store.TaskCreateOptions{
			ID:               p.TaskID,
			Prompt:           p.Spec.Body,
			Tags:             tags,
			SpecSourcePath:   p.File.Path,
			SpecSourceFolder: p.File.Folder,
			Project:          b.projectAfter(b.projectOfSpec(p.File.Folder, p.File.Path)),
			DependsOn:        p.WaitsFor,
		}
		setOwner(r.Context(), &options[i])
	}
	return options
}

// startDispatched starts the agent on a new task. A task whose status cannot be
// stored is not started, because the board would show it as waiting.
func (h *Handler) startDispatched(ctx context.Context, s *store.Store, task store.Task) error {
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		return err
	}
	h.insertEventOrLog(ctx, s, task.ID, store.EventTypeStateChange,
		store.NewStateChangeData(store.TaskStatusBacklog, store.TaskStatusInProgress, store.TriggerUser, nil))
	h.runner.RunBackground(task.ID)
	return nil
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
	var changed []spec.File
	for _, path := range req.Paths {
		f, taskID, refused := b.undispatchSpec(r.Context(), s, folders, path)
		if refused != nil {
			resp.Errors = append(resp.Errors, newSpecError(path, refused))
			continue
		}
		changed = append(changed, f)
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
// without a commit. It returns the file and the id of the task.
func (b *Board) undispatchSpec(ctx context.Context, s *store.Store, folders []string, path string) (spec.File, string, *refusal) {
	f, found := spec.Find(folders, path)
	if !found {
		return f, "", &refusal{failure: failSpecNotFound}
	}
	parsed, err := f.Read()
	if err != nil {
		return f, "", specRefusal(err)
	}
	if parsed.DispatchedTaskID == nil {
		return f, "", &refusal{failure: failSpecNotDispatched}
	}
	id := *parsed.DispatchedTaskID
	if err := b.cancelLinkedTask(ctx, s, id); errors.Is(err, errTaskHidden) {
		return f, "", &refusal{failure: failTaskNotFound}
	} else if _, landing := errors.AsType[*work.StatusError](err); landing {
		return f, "", &refusal{failure: failSpecTaskCommitting, cause: err}
	} else if err != nil {
		return f, "", &refusal{failure: failSpecTaskNotCancelled, cause: err}
	}
	if err := f.Unlink(); err != nil {
		return f, "", specRefusal(err)
	}
	return f, id, nil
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
