// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// What can be in the way of a step with a spec.
var (
	failSpecAction = newFailure(http.StatusBadRequest, "spec_action_unknown",
		"This action is not available. Reload the page.")
	failSpecPathMissing = newFailure(http.StatusBadRequest, "spec_path_missing",
		"Choose a spec first.")
	failSpecNotFound = newFailure(http.StatusNotFound, "spec_not_found",
		"This spec does not exist or was moved.")
	failSpecUnreadable = newFailure(http.StatusUnprocessableEntity, "spec_unreadable",
		"The header of a spec is not valid. Fix it in the file.")
	failSpecStatus = newFailure(http.StatusUnprocessableEntity, "spec_status_not_allowed",
		"This is not possible with the current status of the spec.")
	failSpecTaskOpen = newFailure(http.StatusConflict, "spec_task_open",
		"A task of this spec is still open. Finish or cancel it first.")
	failSpecOpenBelow = newFailure(http.StatusConflict, "spec_open_below",
		"A spec below this one is not complete yet. Finish or archive it first.")
	failSpecHasHeader = newFailure(http.StatusUnprocessableEntity, "spec_has_header",
		"This document is already a spec.")
	failSpecDependencyMissing = newFailure(http.StatusUnprocessableEntity, "spec_dependency_missing",
		"This spec depends on a file that is not found. Correct its path in the header.")
	failSpecNotSaved = newFailure(http.StatusInternalServerError, "spec_not_saved",
		"The spec could not be saved. Check the permissions of its folder.")
)

// specTransitionRequest asks for one step in the life of specs. Dispatch and
// undispatch take Paths, every other action takes Path.
type specTransitionRequest struct {
	Action string `json:"action"`
	// Workspace is the folder that the paths are relative to. Without it the
	// first folder of the workspace that has the path is used.
	Workspace string   `json:"workspace,omitempty"`
	Path      string   `json:"path,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Run       bool     `json:"run,omitzero"` // start the tasks of dispatched specs
}

// specTransitionResponse is the answer to every action on a single spec.
//
//ts:export SpecTransitionResult
type specTransitionResponse struct {
	Path   string      `json:"path"`
	Status spec.Status `json:"status"` // the one the spec has now
}

// specAction is a step in the life of a single spec. It changes and commits the
// spec and returns the status it has afterwards.
type specAction func(b *Board, ctx context.Context, f spec.File) (spec.Status, error)

// specActions are the steps that a person can take with a spec, by their names in a request.
var specActions = map[string]specAction{
	"validate": func(b *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusValidated, f.Validate(ctx, b.specPlaces())
	},
	"stale":   setSpecStatus(spec.StatusStale),
	"unstale": setSpecStatus(spec.StatusDrafted, spec.StatusStale),
	"dismiss-stale": func(_ *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return f.ConfirmCurrent(ctx)
	},
	"force-complete": func(_ *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusComplete, f.CompleteUnchecked(ctx)
	},
	"migrate": func(_ *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusDrafted, f.Adopt(ctx)
	},
	"archive": func(b *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusArchived, f.Archive(ctx, func(path string, s *spec.Spec) error {
			return b.checkNoOpenTask(ctx, path, s)
		})
	},
	"unarchive": func(_ *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		if err := f.Unarchive(ctx); err != nil {
			return "", err
		}
		live, _ := spec.Find([]spec.Place{f.Place}, f.Path)
		s, err := live.Read()
		if err != nil {
			return "", err
		}
		return s.Status, nil
	},
}

func setSpecStatus(to spec.Status, from ...spec.Status) specAction {
	return func(_ *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return to, f.SetStatus(ctx, to, from...)
	}
}

// SpecTransition is the one entry point for every step in the life of a spec
// (POST …/specs/transition).
func (b *Board) SpecTransition(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	places, ok := b.requireSpecPlaces(w, r, req.Workspace)
	if !ok {
		return
	}
	defer b.sharesSpecs(r.Context(), places)()
	switch act := specActions[req.Action]; {
	case req.Action == "dispatch":
		answer, refused := b.dispatchSpecs(r.Context(), places, req.Paths, req.Run)
		if refused != nil {
			refused.answer(w, r)
			return
		}
		reply.JSON(w, http.StatusCreated, answer)
	case req.Action == "undispatch":
		b.undispatchSpecs(w, r, places, req)
	case act == nil:
		failWith(w, r, failSpecAction, nil, map[string]any{"action": req.Action})
	default:
		status, refused := b.actOnSpec(r.Context(), places, req.Path, act)
		if refused != nil {
			refused.answer(w, r)
			return
		}
		reply.JSON(w, http.StatusOK, specTransitionResponse{Path: req.Path, Status: status})
	}
}

// actOnSpec takes a step with the spec at path, in the first of the places that has it.
func (b *Board) actOnSpec(ctx context.Context, places []spec.Place, path string, act specAction) (spec.Status, *refusal) {
	if path == "" {
		return "", &refusal{failure: failSpecPathMissing}
	}
	f, found := spec.Find(places, path)
	if !found {
		return "", &refusal{failure: failSpecNotFound}
	}
	status, err := act(b, ctx, f)
	if err != nil {
		return "", specRefusal(err)
	}
	return status, nil
}

// requireSpecPlaces returns where to look for the specs of a request: at those of the named
// folder, or of all folders. It answers the request when it returns false.
func (b *Board) requireSpecPlaces(w http.ResponseWriter, r *http.Request, named string) ([]spec.Place, bool) {
	places := b.specPlaces()
	switch i := slices.IndexFunc(places, func(p spec.Place) bool { return p.Folder == named }); {
	case len(places) == 0:
		fail(w, r, failNoWorkspace, nil)
		return nil, false
	case named == "":
		return places, true
	case i < 0:
		fail(w, r, failFolderNotInWorkspace, nil)
		return nil, false
	default:
		return places[i : i+1], true
	}
}

// openTaskError is returned for a spec whose task is not finished.
type openTaskError struct {
	path   string
	status store.TaskStatus
}

func (e *openTaskError) Error() string {
	return e.path + ": its task is " + string(e.status)
}

// checkNoOpenTask returns an error when the spec is linked to a task that is not
// finished. A link to a task that no longer exists is only history.
func (b *Board) checkNoOpenTask(ctx context.Context, path string, s *spec.Spec) error {
	if s.DispatchedTaskID == nil {
		return nil
	}
	id, err := uuid.Parse(*s.DispatchedTaskID)
	if err != nil {
		return nil //nolint:nilerr // not a link to any task
	}
	tasks := b.store
	task, err := tasks.GetTask(ctx, id)
	if err != nil {
		return nil //nolint:nilerr // the task was deleted
	}
	switch task.Status {
	case store.TaskStatusDone, store.TaskStatusFailed, store.TaskStatusCancelled:
		return nil
	}
	return &openTaskError{path, task.Status}
}

// specRefusal tells the person why a change to a spec was not made.
func specRefusal(err error) *refusal {
	if status, ok := errors.AsType[*spec.StatusError](err); ok {
		return &refusal{failure: failSpecStatus, cause: err, details: map[string]any{
			"spec_path": status.Path, "status": status.From, "wanted": status.To,
		}}
	}
	if unreadable, ok := errors.AsType[*spec.UnreadableError](err); ok {
		return &refusal{failure: failSpecUnreadable, cause: err, details: map[string]any{"spec_path": unreadable.Path}}
	}
	if missing, ok := errors.AsType[*spec.MissingDependencyError](err); ok {
		return &refusal{failure: failSpecDependencyMissing, cause: err, details: map[string]any{
			"spec_path": missing.Path, "missing": missing.Names,
		}}
	}
	if open, ok := errors.AsType[*openTaskError](err); ok {
		return &refusal{failure: failSpecTaskOpen, cause: err, details: map[string]any{
			"spec_path": open.path, "task_status": open.status,
		}}
	}
	for _, known := range []struct {
		err     error
		failure failure
	}{
		{spec.ErrNotFound, failSpecNotFound},
		{spec.ErrAlreadyHasFrontmatter, failSpecHasHeader},
		{spec.ErrArchived, failSpecArchived},
		{spec.ErrComplete, failSpecComplete},
		{spec.ErrNotValidated, failSpecNotValidated},
		{spec.ErrDispatched, failSpecDispatched},
		{spec.ErrNoLeaves, failSpecNoLeaves},
		{spec.ErrOpenBelow, failSpecOpenBelow},
	} {
		if errors.Is(err, known.err) {
			return &refusal{failure: known.failure, cause: err}
		}
	}
	return &refusal{failure: failSpecNotSaved, cause: err}
}
