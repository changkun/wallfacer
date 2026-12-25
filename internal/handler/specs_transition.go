// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failSpecAction = newFailure(http.StatusBadRequest, "spec_action_unknown",
		"This action does not exist for a spec. Reload the page and try again.")
	failSpecPathMissing = newFailure(http.StatusBadRequest, "spec_path_missing",
		"No spec was named. Choose a spec first.")
	failSpecNotFound = newFailure(http.StatusNotFound, "spec_not_found",
		"This spec does not exist or was moved.")
	failSpecUnreadable = newFailure(http.StatusUnprocessableEntity, "spec_unreadable",
		"The header of a spec cannot be read. Correct it in the file, then try again.")
	failSpecStatus = newFailure(http.StatusUnprocessableEntity, "spec_status_not_allowed",
		"This is not possible from the status the spec has now. Look at its status and choose another action.")
	failSpecTaskOpen = newFailure(http.StatusConflict, "spec_task_open",
		"A task of this spec is still open. Finish or cancel the task before you archive the spec.")
	failSpecHasHeader = newFailure(http.StatusUnprocessableEntity, "spec_has_header",
		"This document is a spec with a header already, so there is nothing to add.")
	failSpecEditsStashed = newFailure(http.StatusConflict, "spec_edits_stashed",
		"The spec is back, but your uncommitted edits to it did not fit. They are kept in the git stash.")
	failSpecNotSaved = newFailure(http.StatusInternalServerError, "spec_not_saved",
		"The spec could not be written. Check that its folder can be written to, then try again.")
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

// specActions are the actions on a single spec. Each changes and commits the
// spec and returns the status it has afterwards.
var specActions = map[string]func(h *Handler, ctx context.Context, f spec.File) (spec.Status, error){
	"validate": setSpecStatus(spec.StatusValidated),
	"stale":    setSpecStatus(spec.StatusStale),
	"unstale":  setSpecStatus(spec.StatusDrafted, spec.StatusStale),
	"dismiss-stale": func(_ *Handler, ctx context.Context, f spec.File) (spec.Status, error) {
		return f.ConfirmCurrent(ctx)
	},
	"force-complete": func(_ *Handler, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusComplete, f.CompleteUnchecked(ctx)
	},
	"migrate": func(_ *Handler, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusDrafted, f.Adopt(ctx)
	},
	"archive": func(h *Handler, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusArchived, f.Archive(ctx, func(path string, s *spec.Spec) error {
			return h.checkNoOpenTask(ctx, path, s)
		})
	},
	"unarchive": func(_ *Handler, ctx context.Context, f spec.File) (spec.Status, error) {
		if err := f.Unarchive(ctx); err != nil {
			return "", err
		}
		live, _ := spec.Find([]string{f.Folder}, f.Path)
		s, err := live.Read()
		if err != nil {
			return "", err
		}
		return s.Status, nil
	},
}

func setSpecStatus(to spec.Status, from ...spec.Status) func(*Handler, context.Context, spec.File) (spec.Status, error) {
	return func(_ *Handler, ctx context.Context, f spec.File) (spec.Status, error) {
		return to, f.SetStatus(ctx, to, from...)
	}
}

// SpecTransition is the one entry point for every step in the life of a spec
// (POST /api/specs/transition).
func (h *Handler) SpecTransition(w http.ResponseWriter, r *http.Request) {
	if !h.requireVisibleWorkspace(w, r) {
		return
	}
	req, ok := decodeBody[specTransitionRequest](w, r)
	if !ok {
		return
	}
	folders, ok := h.requireSpecFolders(w, r, req.Workspace)
	if !ok {
		return
	}
	switch act := specActions[req.Action]; {
	case req.Action == "dispatch":
		h.dispatchSpecs(w, r, folders, req)
	case req.Action == "undispatch":
		h.undispatchSpecs(w, r, folders, req)
	case act == nil:
		failWith(w, r, failSpecAction, nil, map[string]any{"action": req.Action})
	case req.Path == "":
		fail(w, r, failSpecPathMissing, nil)
	default:
		f, found := spec.Find(folders, req.Path)
		if !found {
			fail(w, r, failSpecNotFound, nil)
			return
		}
		status, err := act(h, r.Context(), f)
		if err != nil {
			specRefusal(err).answer(w, r)
			return
		}
		httpjson.Write(w, http.StatusOK, specTransitionResponse{Path: req.Path, Status: status})
	}
}

// requireSpecFolders returns the folders of the workspace to look for specs in:
// the named one, or all of them. It answers the request when it returns false.
func (h *Handler) requireSpecFolders(w http.ResponseWriter, r *http.Request, named string) ([]string, bool) {
	folders := h.currentWorkspaces()
	switch {
	case len(folders) == 0:
		fail(w, r, failNoWorkspace, nil)
		return nil, false
	case named == "":
		return folders, true
	case !slices.Contains(folders, named):
		fail(w, r, failFolderNotInWorkspace, nil)
		return nil, false
	}
	return []string{named}, true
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
func (h *Handler) checkNoOpenTask(ctx context.Context, path string, s *spec.Spec) error {
	if s.DispatchedTaskID == nil {
		return nil
	}
	id, err := uuid.Parse(*s.DispatchedTaskID)
	if err != nil {
		return nil //nolint:nilerr // not a link to any task
	}
	tasks, ok := h.currentStore()
	if !ok {
		return nil
	}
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
		{gitcommit.ErrEditsStashed, failSpecEditsStashed},
		{spec.ErrArchived, failSpecArchived},
		{spec.ErrComplete, failSpecComplete},
		{spec.ErrNotValidated, failSpecNotValidated},
		{spec.ErrDispatched, failSpecDispatched},
		{spec.ErrNoLeaves, failSpecNoLeaves},
	} {
		if errors.Is(err, known.err) {
			return &refusal{failure: known.failure, cause: err}
		}
	}
	return &refusal{failure: failSpecNotSaved, cause: err}
}
