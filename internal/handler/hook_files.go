// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failHookFiles = failure.New(failure.Fault, "hook_file_unreadable",
		"The hooks of a repository could not be read.")
	failHookFileChanged = failure.New(failure.Conflict, "hook_file_changed",
		"This file has changed. Read it again.")
	failHookFileFault = failure.New(failure.Unprocessable, "hook_file_invalid",
		"This file cannot be used. Fix it in the repository first.")
	failHookAnswer = failure.New(failure.Unprocessable, "hook_answer_invalid",
		"Choose to allow the hooks, or never for this repository.")
	failHookAnswerNotSaved = failure.New(failure.Fault, "hook_answer_not_saved",
		"Your answer could not be saved. Try again.")
)

// hookFiles has the files with hooks of the repositories of a workspace.
//
//ts:export HookFiles
type hookFiles struct {
	Files []hookFile `json:"files"`
}

// hookFile is the file with hooks of a repository, in the version that the person is asked
// about, or in the one that counts for new work.
//
//ts:export HookFile
type hookFile struct {
	Folder string         `json:"folder"`
	Hash   string         `json:"hash"` // of the version, for the answer
	State  hookfile.State `json:"state"`
	Fault  string         `json:"fault,omitempty"` // why it cannot be used, in a sentence
	Hooks  hooks.Hooks    `json:"hooks"`
	// Before are the hooks of the version that was allowed last. It is missing when none was.
	Before *hooks.Hooks `json:"before,omitzero"`
}

// ListHookFiles answers GET …/hooks.
func (b *Board) ListHookFiles(w http.ResponseWriter, r *http.Request) {
	answer := hookFiles{Files: []hookFile{}}
	for _, folder := range b.Folders() {
		all, err := b.HookVersions(r.Context(), folder)
		if err != nil {
			fail(w, r, failHookFiles, err)
			return
		}
		// The workspace decides about a repository whose file has nothing that runs.
		all = slices.DeleteFunc(all, func(f *hookfile.File) bool { return f.Fault == "" && len(f.Hooks) == 0 })
		if len(all) == 0 {
			continue
		}
		file := all[max(0, slices.IndexFunc(all, func(f *hookfile.File) bool { return b.HookFiles().To(f) == hookfile.Asks }))]
		one := hookFile{Folder: folder, Hash: file.Sum, State: b.HookFiles().To(file), Fault: file.Fault, Hooks: file.Hooks}
		if before, had := b.HookFiles().Before(folder); had {
			one.Before = &before
		}
		answer.Files = append(answer.Files, one)
	}
	reply.JSON(w, http.StatusOK, answer)
}

// AnswerHookFile answers PUT …/hooks/trust.
func (b *Board) AnswerHookFile(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string         `json:"folder"`
		Hash   string         `json:"hash"`   // of the version that the person has read
		Answer hookfile.State `json:"answer"` // allowed or never
	}](w, r)
	if !ok {
		return
	}
	var all []*hookfile.File
	if slices.Contains(b.Folders(), req.Folder) {
		var err error
		if all, err = b.HookVersions(r.Context(), req.Folder); err != nil {
			fail(w, r, failHookFiles, err)
			return
		}
	}
	read := slices.IndexFunc(all, func(f *hookfile.File) bool { return f.Sum == req.Hash })
	if read < 0 {
		fail(w, r, failHookFileChanged, nil)
		return
	}
	var err error
	switch req.Answer {
	case hookfile.Allowed:
		err = b.HookFiles().Allow(all[read])
	case hookfile.Never:
		err = b.HookFiles().Refuse(req.Folder)
	default:
		fail(w, r, failHookAnswer, nil)
		return
	}
	switch {
	case errors.Is(err, hookfile.ErrFault):
		fail(w, r, failHookFileFault, err)
		return
	case err != nil:
		fail(w, r, failHookAnswerNotSaved, err)
		return
	}
	b.BoardsChanged() // another workspace can have the same folder
	reply.JSON(w, http.StatusOK, statusAnswer{Status: "ok"})
}
