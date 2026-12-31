// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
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
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, fs.ErrNotExist):
		fail(w, r, core.FailFileNotFound, nil)
	case errors.Is(err, fs.ErrExist):
		fail(w, r, failEntryExists, nil)
	case errors.Is(err, syscall.ENAMETOOLONG):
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
	answerChanged(w, r, made.Change(r.Context(), func(root *os.Root) error {
		if req.Type == "dir" {
			return root.Mkdir(made.Path, 0o755)
		}
		file, err := root.OpenFile(made.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, syscall.EISDIR) { // only Windows tells a folder with this name from a file
			return fs.ErrExist
		}
		if err != nil {
			return err
		}
		return file.Close()
	}))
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
	answerChanged(w, r, from.Change(r.Context(), func(root *os.Root) error {
		// A system replaces a file by itself, also where it has nothing to do with this one.
		is, err := root.Lstat(from.Path)
		if err != nil {
			return err
		}
		if there, err := root.Lstat(to.Path); err == nil {
			// A disk that does not tell capitals apart finds the file itself by its new name.
			itself := os.SameFile(is, there) && strings.EqualFold(from.Path, to.Path)
			if !itself {
				return fs.ErrExist
			}
		}
		return root.Rename(from.Path, to.Path)
	}))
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
	err := gone.Change(r.Context(), func(root *os.Root) error { return root.Remove(gone.Path) })
	if !errors.Is(err, fs.ErrExist) { // the system says so of a folder that has something in it
		answerChanged(w, r, err)
		return
	}
	if query.Get("contents") != "true" {
		fail(w, r, failFolderNotEmpty, nil)
		return
	}
	switch has, err := gone.HasRepository(r.Context()); {
	case err != nil:
		fail(w, r, failEntryNotChanged, err)
		return
	case has:
		fail(w, r, failFolderHasRepository, nil)
		return
	}
	if err := gone.Change(r.Context(), func(root *os.Root) error { return root.RemoveAll(gone.Path) }); err != nil {
		fail(w, r, failFolderHalfDeleted, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
