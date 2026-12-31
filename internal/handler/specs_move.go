// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/workspace"
)

var (
	failSpecsFolder = newFailure(http.StatusUnprocessableEntity, "specs_folder_invalid",
		"Enter a folder inside the repository, such as docs/specs.")
	failSpecsKept = newFailure(http.StatusConflict, "specs_in_app",
		"This repository has specs in the app. Move them to the repository first.")
	failSpecsIgnored = newFailure(http.StatusUnprocessableEntity, "specs_folder_ignored",
		"Git ignores this folder. Choose another one.")
	failSpecsTaken = newFailure(http.StatusConflict, "specs_files_taken",
		"The repository has other files with the same names. Choose another folder, or rename the files.")
	failSpecsAtWork = newFailure(http.StatusConflict, "specs_chat_running",
		"An agent is answering a chat about this repository. Try again when it is done.")
	failSpecsNotMoved = newFailure(http.StatusInternalServerError, "specs_not_moved",
		"The specs could not be moved. They are still in the app.")
)

// specsAt is where the specs of a repository are.
//
//ts:export SpecsPlace
type specsAt struct {
	Folder string `json:"folder"` // from the repository on, and empty for specs in the app
	Dir    string `json:"dir"`    // the directory with the files, which need not be there
	Kept   int    `json:"kept"`   // how many specs are in the app, and 1 when it has only a roadmap
	// Found is set when the repository has a folder with specs that nobody sees, because its
	// specs in the app count.
	Found bool `json:"found,omitzero"`
}

// specsOf says for each repository of a workspace where its specs are.
func (h *Handler) specsOf(ws workspace.Workspace) map[string]specsAt {
	keeper, all := h.workspace.Specs(), make(map[string]specsAt, len(ws.Folders))
	for _, folder := range ws.Folders {
		choices := ws.SpecsChoices(folder)
		place := keeper.Of(folder, choices)
		within, _ := place.Within()
		inApp := keeper.InApp(folder)
		kept := inApp.Count()
		if kept == 0 && inApp.HasFiles() {
			kept = 1
		}
		all[folder] = specsAt{
			Folder: within, Dir: place.Dir, Kept: kept,
			Found: place.Outside() && choices.Own == nil && spec.In(folder, spec.Usual).HasFiles(),
		}
	}
	return all
}

// errSpecsKept is returned for the choice of a folder that would hide the specs in the app.
var errSpecsKept = errors.New("the repository has specs in the app")

// checkSpecsShown returns errSpecsKept when the choices for single repositories hide specs in
// the app. before are those that were stored.
func (h *Handler) checkSpecsShown(before, now map[string]specplace.Choice) error {
	for folder, choice := range now {
		if choice.Folder != "" && choice != before[folder] && h.workspace.Specs().InApp(folder).HasFiles() {
			return errSpecsKept
		}
	}
	return nil
}

// specsFailure says what is wrong with a folder for specs, and reports false when err is about
// something else.
func specsFailure(err error) (failure, bool) {
	switch {
	case errors.Is(err, specplace.ErrFolder), errors.Is(err, spec.ErrLeadsOut):
		return failSpecsFolder, true
	case errors.Is(err, errSpecsKept):
		return failSpecsKept, true
	case errors.Is(err, spec.ErrIgnored):
		return failSpecsIgnored, true
	default:
		return failure{}, false
	}
}

// MoveSpecs writes the specs that the app has of a repository into a folder of it, and commits
// them there. They are in that folder for every workspace that has the repository. It does
// nothing when the app has none, so a request can be sent again.
func (h *Handler) MoveSpecs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ws, found := h.findWorkspace(r.Context(), id)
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
		fail(w, r, failFolderNotInWorkspace, nil)
		return
	}
	choice, err := specplace.Choice{Folder: req.Folder}.Tidy()
	if err != nil || choice.Folder == "" {
		fail(w, r, failSpecsFolder, err)
		return
	}
	if err := h.moveSpecs(r.Context(), id, req.Repository, choice); err != nil {
		failMove(w, r, err)
		return
	}
	h.boards.tellSettings()
	if ws, found = h.findWorkspace(r.Context(), id); !found {
		fail(w, r, failWorkspaceNotFound, nil)
		return
	}
	reply.JSON(w, http.StatusOK, h.workspaceDTO(r, ws))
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
	if errors.Is(err, errChatRuns) {
		fail(w, r, failSpecsAtWork, nil)
		return
	}
	fail(w, r, failSpecsNotMoved, err)
}

// errChatRuns is returned while an agent answers a chat that can write specs of a repository.
var errChatRuns = errors.New("an agent answers a chat")

// moveSpecs moves the specs of a repository while no agent can write one, and shares them where
// the work of the workspace is pushed.
func (h *Handler) moveSpecs(ctx context.Context, id, repository string, to specplace.Choice) error {
	b, leave, err := h.openBoard(id)
	if err != nil {
		return err
	}
	defer leave()
	resume, err := h.holdChats(repository)
	if err != nil {
		return err
	}
	defer resume()
	place := spec.In(repository, to.Folder)
	defer b.sharesSpecs(ctx, []spec.Place{place})()
	_, err = spec.Move(context.WithoutCancel(ctx), h.workspace.Specs().InApp(repository), place, func() error {
		return h.workspace.KeepSpecsIn(repository, to)
	})
	return err
}

// holdChats keeps the agents of all open workspaces with a repository from answering, until
// resume is called. It fails with errChatRuns when one does.
func (h *Handler) holdChats(repository string) (resume func(), err error) {
	var resumes []func()
	resume = func() {
		for _, f := range resumes {
			f()
		}
	}
	h.eachBoard(func(b *Board) {
		if err != nil || !b.hasFolder(repository) {
			return
		}
		turn, free := b.agentSession.Begin("")
		if !free {
			err = errChatRuns
			return
		}
		resumes = append(resumes, func() {
			turn.End()
			b.answerNext()
		})
	})
	if err != nil {
		resume()
		return nil, err
	}
	return resume, nil
}
