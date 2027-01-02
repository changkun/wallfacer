// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/place"
)

// A person makes, renames and deletes the files and folders of a workspace here. Only the disk
// changes: git sees it as it sees the same from any other program.

// What can be wrong with a new name, or in the way of a change.
var (
	failEntryExists = failure.New(failure.Conflict, "file_exists",
		"There is already a file or folder with this name.")
	failFolderNotEmpty = failure.New(failure.Conflict, "folder_not_empty",
		"This folder is not empty. Reload the list and look at what is in it.")
	failFolderHasRepository = failure.New(failure.Conflict, "folder_has_repository",
		"This folder contains a git repository. Delete it in a terminal.")
	failFolderHalfDeleted = failure.New(failure.Fault, "folder_half_deleted",
		"Some of its files could not be deleted. Check their permissions.")
	failEntryNotChanged = failure.New(failure.Fault, "file_not_changed",
		"The disk refused the change. Check the permissions and the free disk space.")
)

// answerChanged answers a request that has changed an entry, or has not because of err.
func answerChanged(w http.ResponseWriter, r *http.Request, err error) {
	_, nameTooLong := errors.AsType[*place.NameTooLong](err)
	_, halfDeleted := errors.AsType[*place.HalfDeleted](err)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case halfDeleted: // whatever the reason is
		fail(w, r, failFolderHalfDeleted, err)
	case errors.Is(err, place.ErrNotEmpty):
		fail(w, r, failFolderNotEmpty, nil)
	case errors.Is(err, place.ErrHasRepository):
		fail(w, r, failFolderHasRepository, nil)
	case errors.Is(err, fs.ErrNotExist):
		fail(w, r, core.FailFileNotFound, nil)
	case errors.Is(err, fs.ErrExist):
		fail(w, r, failEntryExists, nil)
	case nameTooLong:
		fail(w, r, core.FailEntryName, err)
	default:
		fail(w, r, failEntryNotChanged, err)
	}
}

type newEntryRequest struct {
	Workspace string `json:"workspace"`
	Folder    string `json:"folder"`
	Name      string `json:"name"`
	Type      string `json:"type"` // "file" or "dir", as in a list
}

// ExplorerCreate makes an empty file or folder. What is there already stays as it is.
func (b *Board) ExplorerCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[newEntryRequest](w, r)
	if !ok {
		return
	}
	made, refused := b.FindEntry(req.Folder, req.Name, req.Workspace)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	if req.Type == "dir" {
		answerChanged(w, r, made.Files.MakeFolder(r.Context(), made.Name))
		return
	}
	answerChanged(w, r, made.Files.MakeFile(r.Context(), made.Name))
}

type renameEntryRequest struct {
	Workspace string `json:"workspace"`
	Path      string `json:"path"`
	Name      string `json:"name"`
}

// ExplorerRename gives a file or folder another name in the same folder.
func (b *Board) ExplorerRename(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[renameEntryRequest](w, r)
	if !ok {
		return
	}
	from, refused := b.FindEntryAt(req.Path, req.Workspace)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	to, refused := b.FindEntry(filepath.Dir(req.Path), req.Name, req.Workspace)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	answerChanged(w, r, from.Files.Rename(r.Context(), from.Name, to.Name))
}

// ExplorerDelete deletes the file or folder at ?path= for good. A folder that is not empty goes
// only with ?contents=true, so that nobody loses what they have not seen.
func (b *Board) ExplorerDelete(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	gone, refused := b.FindEntryAt(query.Get("path"), query.Get("workspace"))
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	answerChanged(w, r, gone.Files.Delete(r.Context(), gone.Name, query.Get("contents") == "true"))
}
