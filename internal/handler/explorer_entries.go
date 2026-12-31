// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A person makes, renames and deletes the files and folders of a workspace here. Only the disk
// changes: git sees it as it sees the same from any other program.

// What can be wrong with a new name, or in the way of a change.
var (
	failEntryName = newFailure(http.StatusUnprocessableEntity, "file_name_invalid",
		"This name is too long or has a character that a name cannot have, such as a slash.")
	failEntryExists = newFailure(http.StatusConflict, "file_exists",
		"There is already a file or folder with this name.")
	failEntryIsRoot = newFailure(http.StatusConflict, "file_is_workspace_folder",
		"This is a folder of the workspace. Change it in the workspace settings.")
	failFolderNotEmpty = newFailure(http.StatusConflict, "folder_not_empty",
		"This folder is not empty. Reload the list and look at what is in it.")
	failFolderHasRepository = newFailure(http.StatusConflict, "folder_has_repository",
		"This folder contains a git repository. Delete it in a terminal.")
	failFolderHalfDeleted = newFailure(http.StatusInternalServerError, "folder_half_deleted",
		"Some of its files could not be deleted. Check their permissions.")
	failEntryNotChanged = newFailure(http.StatusInternalServerError, "file_not_changed",
		"The disk refused the change. Check the permissions and the free disk space.")
)

// An entry is a file, a folder or a link, by its name in the folder that has it. Links on the
// way to it are resolved and it is not itself, so that a link is renamed or deleted and never
// what it leads to.
type entry struct {
	workspace string // the folder of the workspace, without links
	path      string // from there on
}

// findEntry finds what a request names in a folder of the workspace, which need not exist, and
// refuses what may not be changed: git's own data, and the folders of the workspace themselves.
// The pages that Wallfacer keeps are not files of the workspace, and have a route of their own.
func (b *Board) findEntry(folder, name, workspace string) (entry, *refusal) {
	switch {
	case folder == "" || name == "" || workspace == "":
		return entry{}, &refusal{failure: failFilePathMissing}
	case !b.hasFolder(workspace):
		return entry{}, &refusal{failure: failFolderNotInWorkspace}
	case !isEntryName(name):
		return entry{}, &refusal{failure: failEntryName}
	case b.hasFolder(filepath.Join(folder, name)):
		return entry{}, &refusal{failure: failEntryIsRoot}
	}
	folder, err := isWithinWorkspace(folder, workspace)
	if err != nil {
		return entry{}, &refusal{failure: failFileOutside, cause: err}
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return entry{}, unreadable(err)
	}
	whole := filepath.Join(folder, name)
	if isGitPath(whole) {
		return entry{}, &refusal{failure: failFileProtected}
	}
	// One folder of the workspace can be in another one.
	for _, own := range b.Folders() {
		if holds, err := relpath.Contains(whole, own); err == nil && holds {
			return entry{}, &refusal{failure: failEntryIsRoot}
		}
	}
	path, err := filepath.Rel(workspace, whole)
	if err != nil {
		return entry{}, &refusal{failure: failFileOutside, cause: err}
	}
	return entry{workspace: workspace, path: path}, nil
}

// findEntryAt is [Board.findEntry] for a whole path.
func (b *Board) findEntryAt(path, workspace string) (entry, *refusal) {
	folder, name := filepath.Split(path)
	return b.findEntry(folder, name, workspace)
}

// longestOnWindows is how long a name can be on every disk of Windows. Other systems are asked, as
// their disks differ, and have an error for it; Windows only says that something about it is wrong.
const longestOnWindows = 255

// isEntryName reports whether name can be the name of a file, and is no path.
func isEntryName(name string) bool {
	never := `/\`
	if runtime.GOOS == "windows" {
		never += `<>:"|?*`
		if strings.TrimRight(name, ". ") != name {
			return false // Windows drops them, and the file has another name
		}
		if len(utf16.Encode([]rune(name))) > longestOnWindows {
			return false
		}
	}
	return name != "." && filepath.IsLocal(name) &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(never, r) })
}

// change does something in the folder of the workspace. Whatever a path becomes meanwhile, it
// leads to nothing outside of it.
func (e entry) change(ctx context.Context, do func(*os.Root) error) error {
	root, err := os.OpenRoot(e.workspace)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // nothing was written through it
	_, err = wholefile.WhenFree(ctx.Done(), func() (struct{}, error) { return struct{}{}, do(root) })
	return err
}

// answerChanged answers a request that has changed an entry, or has not because of err.
func answerChanged(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, fs.ErrNotExist):
		fail(w, r, failFileNotFound, nil)
	case errors.Is(err, fs.ErrExist):
		fail(w, r, failEntryExists, nil)
	case errors.Is(err, syscall.ENAMETOOLONG):
		fail(w, r, failEntryName, err)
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
	made, refused := b.findEntry(req.Folder, req.Name, req.Workspace)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	answerChanged(w, r, made.change(r.Context(), func(root *os.Root) error {
		if req.Type == "dir" {
			return root.Mkdir(made.path, 0o755)
		}
		file, err := root.OpenFile(made.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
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
	from, refused := b.findEntryAt(req.Path, req.Workspace)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	to, refused := b.findEntry(filepath.Dir(req.Path), req.Name, req.Workspace)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	answerChanged(w, r, from.change(r.Context(), func(root *os.Root) error {
		// A system replaces a file by itself, also where it has nothing to do with this one.
		is, err := root.Lstat(from.path)
		if err != nil {
			return err
		}
		if there, err := root.Lstat(to.path); err == nil {
			// A disk that does not tell capitals apart finds the file itself by its new name.
			itself := os.SameFile(is, there) && strings.EqualFold(from.path, to.path)
			if !itself {
				return fs.ErrExist
			}
		}
		return root.Rename(from.path, to.path)
	}))
}

// ExplorerDelete deletes the file or folder at ?path= for good. A folder that is not empty goes
// only with ?contents=true, so that nobody loses what they have not seen.
func (b *Board) ExplorerDelete(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	gone, refused := b.findEntryAt(query.Get("path"), query.Get("workspace"))
	if refused != nil {
		refused.answer(w, r)
		return
	}
	err := gone.change(r.Context(), func(root *os.Root) error { return root.Remove(gone.path) })
	if !errors.Is(err, fs.ErrExist) { // the system says so of a folder that has something in it
		answerChanged(w, r, err)
		return
	}
	if query.Get("contents") != "true" {
		fail(w, r, failFolderNotEmpty, nil)
		return
	}
	switch has, err := gone.hasRepository(r.Context()); {
	case err != nil:
		fail(w, r, failEntryNotChanged, err)
		return
	case has:
		fail(w, r, failFolderHasRepository, nil)
		return
	}
	if err := gone.change(r.Context(), func(root *os.Root) error { return root.RemoveAll(gone.path) }); err != nil {
		fail(w, r, failFolderHalfDeleted, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hasRepository reports whether there is git's own data in a folder: a repository in it, or a
// working copy.
func (e entry) hasRepository(ctx context.Context) (has bool, err error) {
	err = e.change(ctx, func(root *os.Root) error {
		return fs.WalkDir(root.FS(), filepath.ToSlash(e.path), func(path string, _ fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return fmt.Errorf("look into %s: %w", path, err)
			case isGitPath(path):
				has = true
				return fs.SkipAll
			}
			return ctx.Err()
		})
	})
	return has, err
}
