// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
)

var (
	failStorage = failure.New(failure.Fault, "storage_unreadable",
		"The working copies could not be read.")
	failFreeing = failure.New(failure.Fault, "storage_not_freed",
		"Not all files could be deleted. See the server log.")
)

// storage is what the working copies of all tasks take on the disk.
//
//ts:export Storage
type storage struct {
	Bytes int64 `json:"bytes"`
	// Tasks is how many tasks of the open workspaces have files that can be deleted now.
	Tasks int `json:"tasks"`
}

// freed is what became of the files that were to be deleted.
//
//ts:export FreedStorage
type freed struct {
	Freed int `json:"freed"` // tasks whose files are gone until they are needed
	Kept  int `json:"kept"`  // tasks whose files are used, or could not come back
}

// GetStorage returns what the working copies take.
func (h *Handler) GetStorage(w http.ResponseWriter, r *http.Request) {
	answer, idle, err := h.stored(r)
	if err != nil {
		fail(w, r, failStorage, err)
		return
	}
	answer.Tasks = len(idle)
	reply.JSON(w, http.StatusOK, answer)
}

// FreeStorage deletes the files of all working copies that nothing works with, until something
// needs them again. What the tasks have changed is kept.
func (h *Handler) FreeStorage(w http.ResponseWriter, r *http.Request) {
	_, idle, err := h.stored(r)
	if err != nil {
		fail(w, r, failStorage, err)
		return
	}
	var answer freed
	var broken error
	for _, task := range idle {
		switch err := h.Runner.PutFilesAway(r.Context(), task); {
		case err == nil:
			answer.Freed++
		case stays(err):
			answer.Kept++
			logger.Handler.Info("the files of a task stay", "task", task, "why", err)
		default:
			broken = errors.Join(broken, fmt.Errorf("task %s: %w", task, err))
		}
	}
	if broken != nil {
		fail(w, r, failFreeing, broken)
		return
	}
	reply.JSON(w, http.StatusOK, answer)
}

// stays is whether the files of a task were kept on purpose.
func stays(err error) bool {
	_, half := errors.AsType[*place.Unfinished](err)
	_, nested := errors.AsType[*place.Nested](err)
	return half || nested || errors.Is(err, runner.ErrFilesInUse) || errors.Is(err, place.ErrFilesOnlyHere)
}

// stored returns what all working copies take, and the tasks of the asking person that have
// files and no agent at work.
func (h *Handler) stored(r *http.Request) (answer storage, idle []uuid.UUID, err error) {
	known, others, err := h.Runner.DiskUse(r.Context())
	if err != nil {
		return storage{}, nil, err
	}
	here := make(map[uuid.UUID]bool, len(known))
	answer.Bytes = others
	for _, k := range known {
		answer.Bytes += k.Bytes
		here[k.Task] = k.Here
	}
	for _, open := range h.Workspaces.Opened() {
		for _, t := range open.Store.ListTasks(r.Context(), true) {
			if here[t.ID] && !t.Status.IsAtWork() {
				idle = append(idle, t.ID)
			}
		}
	}
	return answer, idle, nil
}
