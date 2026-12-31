// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/specplace"
)

var (
	failSpecsFolder = failure.New(failure.Unprocessable, "specs_folder_invalid",
		"Enter a folder inside the repository, such as docs/specs.")
	failSpecsKept = failure.New(failure.Conflict, "specs_in_app",
		"This repository has specs in the app. Move them to the repository first.")
	failSpecsIgnored = failure.New(failure.Unprocessable, "specs_folder_ignored",
		"Git ignores this folder. Choose another one.")
	failSpecsTaken = failure.New(failure.Conflict, "specs_files_taken",
		"The repository has other files with the same names. Choose another folder, or rename the files.")
	failSpecsAtWork = failure.New(failure.Conflict, "specs_chat_running",
		"An agent is answering a chat about this repository. Try again when it is done.")
	failSpecsNotMoved = failure.New(failure.Fault, "specs_not_moved",
		"The specs could not be moved. They are still in the app.")
)

// specsFailure says what is wrong with a folder for specs, and reports false when err is about
// something else.
func specsFailure(err error) (failure.Failure, bool) {
	switch {
	case errors.Is(err, specplace.ErrFolder), errors.Is(err, spec.ErrLeadsOut):
		return failSpecsFolder, true
	case errors.Is(err, core.ErrSpecsKept):
		return failSpecsKept, true
	case errors.Is(err, spec.ErrIgnored):
		return failSpecsIgnored, true
	default:
		return failure.Failure{}, false
	}
}

// MoveSpecs writes the specs that the app has of a repository into a folder of it, and commits
// them there. They are in that folder for every workspace that has the repository. It does
// nothing when the app has none, so a request can be sent again.
func (h *Handler) MoveSpecs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ws, found := h.FindWorkspace(r.Context(), id)
	if !found {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	req, ok := decodeBody[struct {
		Repository string `json:"repository"` // the folder of the workspace
		Folder     string `json:"folder"`     // in the repository
	}](w, r)
	if !ok {
		return
	}
	if !slices.Contains(ws.Folders, req.Repository) {
		fail(w, r, core.FailFolderNotInWorkspace, nil)
		return
	}
	choice, err := specplace.Choice{Folder: req.Folder}.Tidy()
	if err != nil || choice.Folder == "" {
		fail(w, r, failSpecsFolder, err)
		return
	}
	if err := h.RelocateSpecs(r.Context(), id, req.Repository, choice); err != nil {
		failMove(w, r, err)
		return
	}
	h.WorkspaceChanged()
	if ws, found = h.FindWorkspace(r.Context(), id); !found {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	reply.JSON(w, http.StatusOK, h.ShownWorkspace(ws))
}

func failMove(w http.ResponseWriter, r *http.Request, err error) {
	if taken, ok := errors.AsType[*spec.TakenError](err); ok {
		failWith(w, r, failSpecsTaken, err, map[string]any{"files": taken.Files})
		return
	}
	if f, ok := specsFailure(err); ok {
		fail(w, r, f, err)
		return
	}
	if errors.Is(err, core.ErrChatRuns) {
		fail(w, r, failSpecsAtWork, nil)
		return
	}
	fail(w, r, failSpecsNotMoved, err)
}
