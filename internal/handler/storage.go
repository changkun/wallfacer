// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failFilesInUse = newFailure(http.StatusConflict, "task_files_in_use",
		"An agent, a review or a preview works with the files of this task now. Try again when it has ended.")
	failFilesOnlyHere = newFailure(http.StatusConflict, "task_files_only_here",
		"This task works in a copy of a folder without Git, so its files could not be brought back.")
	failFilesNested = newFailure(http.StatusConflict, "task_files_nested",
		"The agent has made a Git repository inside the working copy, and its files could not be brought back.")
	failStorage = newFailure(http.StatusInternalServerError, "storage_unreadable",
		"The working copies of the tasks could not be read.")
)

// storage is what the working copies of the tasks take on the disk.
//
//ts:export Storage
type storage struct {
	Copies []storedCopy `json:"copies"` // the largest first
	// Others is what belongs to tasks of workspaces that are not open.
	Others int64 `json:"others"`
}

// storedCopy is what the working copies of one task take.
//
//ts:export StoredCopy
type storedCopy struct {
	Task      uuid.UUID        `json:"task"`
	Title     string           `json:"title"`
	Status    store.TaskStatus `json:"status"`
	Workspace string           `json:"workspace"` // its id
	Name      string           `json:"name"`      // of the workspace
	UsedAt    time.Time        `json:"used_at"`
	Bytes     int64            `json:"bytes"`
	// Here is whether there are files that can be put away. Without them the repository of
	// the copy is left.
	Here bool `json:"here"`
}

// GetStorage lists what the working copies of all open workspaces take.
func (h *Handler) GetStorage(w http.ResponseWriter, r *http.Request) {
	known, others, err := h.runner.DiskUse(r.Context())
	if err != nil {
		fail(w, r, failStorage, err)
		return
	}
	of := make(map[uuid.UUID]runner.TaskFiles, len(known))
	for _, k := range known {
		of[k.Task] = k
		others += k.Bytes // until the task is found below
	}
	answer := storage{Copies: []storedCopy{}}
	for _, open := range h.workspace.Opened() {
		name := h.workspaceName(open.WorkspaceID, open.Workspaces)
		for _, t := range open.Store.TasksForPrincipal(r.Context(), principalFromRequest(r), true) {
			files, ok := of[t.ID]
			if !ok {
				continue
			}
			others -= files.Bytes
			answer.Copies = append(answer.Copies, storedCopy{
				Task: t.ID, Title: cmp.Or(t.Title, t.ID.String()[:8]), Status: t.Status,
				Workspace: open.WorkspaceID, Name: name, UsedAt: t.UpdatedAt, Bytes: files.Bytes, Here: files.Here,
			})
		}
	}
	answer.Others = others
	slices.SortFunc(answer.Copies, func(a, b storedCopy) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), a.UsedAt.Compare(b.UsedAt), cmp.Compare(a.Task.String(), b.Task.String()))
	})
	reply.JSON(w, http.StatusOK, answer)
}

// workspaceName returns how a person calls a workspace.
func (h *Handler) workspaceName(id string, folders []string) string {
	if ws, found, err := h.workspace.WorkspaceByID(id); err == nil && found && ws.Name != "" {
		return ws.Name
	}
	if len(folders) == 0 {
		return id
	}
	return filepath.Base(folders[0])
}

// FreeStorage deletes the files of a task's working copies until something needs them again.
// What the task has changed is kept.
func (h *Handler) FreeStorage(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		fail(w, r, failInvalidID, err)
		return
	}
	ctx, who := r.Context(), principalFromRequest(r)
	if !slices.ContainsFunc(h.workspace.Opened(), func(open workspace.Snapshot) bool {
		task, ok := open.Store.FindTask(ctx, who, id)
		return ok && task.DeletedAt == nil
	}) {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	err = h.runner.PutFilesAway(r.Context(), id)
	_, half := errors.AsType[*runner.Unfinished](err)
	_, nested := errors.AsType[*runner.Nested](err)
	switch {
	case err == nil:
		reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
	case errors.Is(err, runner.ErrFilesInUse):
		fail(w, r, failFilesInUse, nil)
	case errors.Is(err, runner.ErrFilesOnlyHere):
		fail(w, r, failFilesOnlyHere, nil)
	case half:
		fail(w, r, failTaskGitUnfinished, err)
	case nested:
		fail(w, r, failFilesNested, err)
	default:
		fail(w, r, failInternal, err)
	}
}
