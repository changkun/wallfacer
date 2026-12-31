// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// What can be in the way of a step with a spec.
var (
	FailSpecPathMissing = failure.New(failure.Invalid, "spec_path_missing",
		"Choose a spec first.")
	FailSpecNotFound = failure.New(failure.NotFound, "spec_not_found",
		"This spec does not exist or was moved.")
	failSpecUnreadable = failure.New(failure.Unprocessable, "spec_unreadable",
		"The header of a spec is not valid. Fix it in the file.")
	failSpecStatus = failure.New(failure.Unprocessable, "spec_status_not_allowed",
		"This is not possible with the current status of the spec.")
	failSpecTaskOpen = failure.New(failure.Conflict, "spec_task_open",
		"A task of this spec is still open. Finish or cancel it first.")
	failSpecOpenBelow = failure.New(failure.Conflict, "spec_open_below",
		"A spec below this one is not complete yet. Finish or archive it first.")
	failSpecHasHeader = failure.New(failure.Unprocessable, "spec_has_header",
		"This document is already a spec.")
	failSpecDependencyMissing = failure.New(failure.Unprocessable, "spec_dependency_missing",
		"This spec depends on a file that is not found. Correct its path in the header.")
	failSpecNotSaved = failure.New(failure.Fault, "spec_not_saved",
		"The spec could not be saved. Check the permissions of its folder.")
)

// SpecAction is a step in the life of a single spec. It changes and commits the
// spec and returns the status it has afterwards.
type SpecAction func(b *Board, ctx context.Context, f spec.File) (spec.Status, error)

// SpecActions are the steps that a person can take with a spec, by their names in a request.
var SpecActions = map[string]SpecAction{
	"validate": func(b *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return spec.StatusValidated, f.Validate(ctx, b.SpecPlaces())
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

func setSpecStatus(to spec.Status, from ...spec.Status) SpecAction {
	return func(_ *Board, ctx context.Context, f spec.File) (spec.Status, error) {
		return to, f.SetStatus(ctx, to, from...)
	}
}

// ActOnSpec takes a step with the spec at path, in the first of the places that has it.
func (b *Board) ActOnSpec(ctx context.Context, places []spec.Place, path string, act SpecAction) (spec.Status, *Refusal) {
	if path == "" {
		return "", &Refusal{Failure: FailSpecPathMissing}
	}
	f, found := spec.Find(places, path)
	if !found {
		return "", &Refusal{Failure: FailSpecNotFound}
	}
	status, err := act(b, ctx, f)
	if err != nil {
		return "", specRefusal(err)
	}
	return status, nil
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
	tasks := b.Store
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
func specRefusal(err error) *Refusal {
	if status, ok := errors.AsType[*spec.StatusError](err); ok {
		return &Refusal{Failure: failSpecStatus, Cause: err, Details: map[string]any{
			"spec_path": status.Path, "status": status.From, "wanted": status.To,
		}}
	}
	if unreadable, ok := errors.AsType[*spec.UnreadableError](err); ok {
		return &Refusal{Failure: failSpecUnreadable, Cause: err, Details: map[string]any{"spec_path": unreadable.Path}}
	}
	if missing, ok := errors.AsType[*spec.MissingDependencyError](err); ok {
		return &Refusal{Failure: failSpecDependencyMissing, Cause: err, Details: map[string]any{
			"spec_path": missing.Path, "missing": missing.Names,
		}}
	}
	if open, ok := errors.AsType[*openTaskError](err); ok {
		return &Refusal{Failure: failSpecTaskOpen, Cause: err, Details: map[string]any{
			"spec_path": open.path, "task_status": open.status,
		}}
	}
	for _, known := range []struct {
		err     error
		failure failure.Failure
	}{
		{spec.ErrNotFound, FailSpecNotFound},
		{spec.ErrAlreadyHasFrontmatter, failSpecHasHeader},
		{spec.ErrArchived, failSpecArchived},
		{spec.ErrComplete, failSpecComplete},
		{spec.ErrNotValidated, failSpecNotValidated},
		{spec.ErrDispatched, failSpecDispatched},
		{spec.ErrNoLeaves, failSpecNoLeaves},
		{spec.ErrOpenBelow, failSpecOpenBelow},
	} {
		if errors.Is(err, known.err) {
			return &Refusal{Failure: known.failure, Cause: err}
		}
	}
	return &Refusal{Failure: failSpecNotSaved, Cause: err}
}
