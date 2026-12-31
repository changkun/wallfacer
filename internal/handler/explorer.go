// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// maxFileWriteSize is the size of the largest text that ExplorerWriteFile saves.
const maxFileWriteSize = 2 << 20

// What can be wrong with a file that a person opens or saves.
var (
	failFilePathMissing = newFailure(http.StatusBadRequest, "file_path_missing",
		"Choose a file or folder.")
	failFileOutside = newFailure(http.StatusBadRequest, "file_outside_workspace",
		"This file is outside the workspace and cannot be opened here.")
	failFileNotFound = newFailure(http.StatusNotFound, "file_not_found",
		"This file or folder no longer exists. Reload the list.")
	failFileNotFolder = newFailure(http.StatusBadRequest, "file_not_folder",
		"This is a file, not a folder.")
	failFileIsFolder = newFailure(http.StatusBadRequest, "file_is_folder",
		"This is a folder. Open a file in it.")
	failFileUnreadable = newFailure(http.StatusInternalServerError, "file_unreadable",
		"This file or folder could not be read. Check its permissions and try again.")
	failFileTooLarge = newFailure(http.StatusRequestEntityTooLarge, "file_too_large",
		"This file is too large to edit here. Open it in another editor.")
	failFileProtected = newFailure(http.StatusBadRequest, "file_protected",
		"Files in the .git folder cannot be changed here.")
	failFileFolderMissing = newFailure(http.StatusBadRequest, "file_folder_missing",
		"The folder of this file does not exist. Create it first.")
	failFileNotSaved = newFailure(http.StatusInternalServerError, "file_not_saved",
		"The file could not be saved. Check its permissions and the free disk space.")
	failFilePromptStatus = newFailure(http.StatusUnprocessableEntity, "file_prompt_status_invalid",
		"Only tasks in the backlog and waiting ones are listed here.")
)

// isWithinWorkspace verifies that requestedPath is workspace or lies inside
// it once symlinks are resolved. This is the primary path-traversal guard for
// the file explorer: all read/write/tree operations pass through it so user
// input cannot escape the workspace, and a symlink inside the workspace
// cannot redirect an operation outside it.
//
// The path need not exist: a file about to be written is judged by the
// directory it will land in. It returns the symlink-resolved path when the
// target or its parent exists, and the cleaned absolute path otherwise.
// Callers can stat or write the returned path directly.
func isWithinWorkspace(requestedPath, workspace string) (string, error) {
	// Resolve before checking containment: cleaning link/.. first changes
	// which file the filesystem addresses. For a new file, resolve its parent
	// so downstream restrictions (including .git protection) see the real path.
	resolved, err := filepath.EvalSymlinks(requestedPath)
	if err != nil {
		parent, name := filepath.Split(requestedPath)
		if dir, parentErr := filepath.EvalSymlinks(parent); parentErr == nil {
			resolved = filepath.Join(dir, name)
		} else {
			resolved, err = filepath.Abs(requestedPath)
			if err != nil {
				return "", errors.New("workspace path not accessible")
			}
		}
	}
	inside, err := relpath.Contains(workspace, resolved)
	if err != nil {
		return "", errors.New("workspace path not accessible")
	}
	if !inside {
		return "", errors.New("path is outside workspace")
	}
	return resolved, nil
}

// opensFilesOf reports whether the files of a folder can be read and changed: those of the
// workspace, and the pages and specs that are kept for it in the app.
func (b *Board) opensFilesOf(folder string) bool {
	return b.repositoryOf(folder) != "" || folder == b.pages().Dir()
}

// explorerPath is a path that a request names, inside a folder whose files can be opened.
type explorerPath struct {
	named string // as the browser knows it, in specs/.archive for an archived spec
	real  string // without symbolic links
	// repository takes the changes to it. It is empty for a file that has no versions.
	repository string
}

// findPath checks a path from a request and finds the file or folder it stands
// for, which need not exist.
func (b *Board) findPath(path, folder string) (explorerPath, *refusal) {
	if path == "" || folder == "" {
		return explorerPath{}, &refusal{failure: failFilePathMissing}
	}
	if !b.opensFilesOf(folder) {
		return explorerPath{}, &refusal{failure: failFolderNotInWorkspace}
	}
	if f, found := b.specInsteadOf(path, folder); found {
		return pathOfSpecFile(f)
	}
	found, refused := pathWithin(path, folder)
	found.repository = b.repositoryOf(folder)
	return found, refused
}

// pathOfSpecFile returns where the file of a spec is.
func pathOfSpecFile(f spec.File) (explorerPath, *refusal) {
	path, refused := pathWithin(f.Abs, f.Versioned())
	path.repository = f.Versioned()
	return path, refused
}

func pathWithin(path, folder string) (explorerPath, *refusal) {
	resolved, err := isWithinWorkspace(path, folder)
	if err != nil {
		return explorerPath{}, &refusal{failure: failFileOutside, cause: err}
	}
	return explorerPath{named: path, real: resolved}, nil
}

// findNamed returns the path that a request names in "workspace", with "path", or with "spec"
// when it is that of a spec and holds wherever its file is.
func (b *Board) findNamed(query url.Values) (explorerPath, *refusal) {
	address, folder := query.Get("spec"), query.Get("workspace")
	if address == "" {
		return b.findPath(query.Get("path"), folder)
	}
	f, found := b.findSpec(folder, address)
	if !found {
		return explorerPath{}, &refusal{failure: failFileNotFound}
	}
	return pathOfSpecFile(f)
}

// findFile returns the file that the query names, see findNamed.
func (b *Board) findFile(r *http.Request) (explorerPath, fs.FileInfo, *refusal) {
	path, refused := b.findNamed(r.URL.Query())
	if refused != nil {
		return path, nil, refused
	}
	info, err := os.Stat(path.real)
	switch {
	case err != nil:
		return path, nil, unreadable(err)
	case info.IsDir():
		return path, nil, &refusal{failure: failFileIsFolder}
	}
	return path, info, nil
}

// unreadable is the refusal of a file that cannot be read.
func unreadable(err error) *refusal {
	if errors.Is(err, fs.ErrNotExist) {
		return &refusal{failure: failFileNotFound}
	}
	return &refusal{failure: failFileUnreadable, cause: err}
}

//ts:export FileEntry
type explorerEntry struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"` // "dir" or "file"
	Size     int64     `json:"size,omitzero"`
	Modified time.Time `json:"modified"`
}

// ExplorerTree lists what is in a folder: folders first, each group by name.
func (b *Board) ExplorerTree(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	path, refused := b.findPath(query.Get("path"), query.Get("workspace"))
	if refused != nil {
		refused.answer(w, r)
		return
	}
	if info, err := os.Stat(path.real); err == nil && !info.IsDir() {
		fail(w, r, failFileNotFolder, nil)
		return
	}
	entries, err := os.ReadDir(path.real)
	if err != nil {
		unreadable(err).answer(w, r)
		return
	}
	list := make([]explorerEntry, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue // it was deleted since the folder was read
		}
		entry := explorerEntry{Name: e.Name(), Type: "dir", Modified: info.ModTime().UTC().Truncate(time.Second)}
		if !e.IsDir() {
			entry.Type, entry.Size = "file", info.Size()
		}
		list = append(list, entry)
	}
	slices.SortFunc(list, func(a, b explorerEntry) int {
		return cmp.Or(
			strings.Compare(a.Type, b.Type),
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
		)
	})
	reply.JSON(w, http.StatusOK, list)
}

// binaryFile takes the place of the content of a file that is no text.
//
//ts:export BinaryFile
type binaryFile struct {
	Binary bool  `json:"binary"` // always true
	Size   int64 `json:"size"`
}

// pictureType returns the content type of a file that a browser shows as a picture, and ""
// for any other. The text of an SVG is one that a person can change.
func pictureType(name string) string {
	ctype := page.TypeOf(name)
	if !strings.HasPrefix(ctype, "image/") || ctype == "image/svg+xml" {
		return ""
	}
	return ctype
}

// ExplorerReadFile returns the text of a file as it is, with its version in the
// ETag. For a file that is no text the answer has the header X-File-Binary and
// the picture that it is, or else a [binaryFile].
func (b *Board) ExplorerReadFile(w http.ResponseWriter, r *http.Request) {
	path, info, refused := b.findFile(r)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	w.Header().Set("X-File-Size", strconv.FormatInt(info.Size(), 10))
	picture, limit := pictureType(info.Name()), constants.ExplorerMaxFileSize
	if picture != "" {
		limit = constants.ExplorerMaxPictureSize
	}
	if info.Size() > limit {
		failWith(w, r, failFileTooLarge, nil, map[string]any{"size": info.Size(), "max": limit})
		return
	}
	data, err := wholefile.Read(path.real)
	if err != nil {
		unreadable(err).answer(w, r)
		return
	}
	if bytes.IndexByte(data, 0) >= 0 {
		w.Header().Set("X-File-Binary", "true")
		if picture != "" {
			w.Header().Set("Content-Type", picture)
			_, _ = w.Write(data) // it fails when the client has gone
			return
		}
		reply.JSON(w, http.StatusOK, binaryFile{Binary: true, Size: info.Size()})
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("ETag", fileVersion(data))
	_, _ = w.Write(data) // it fails when the client has gone
}

// isGitPath reports whether p is git's own data or in it. A disk that does not tell capitals
// apart finds that as ".GIT" as well.
func isGitPath(p string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }),
		func(part string) bool { return strings.EqualFold(part, ".git") })
}

type writeFileRequest struct {
	Path      string `json:"path"`
	Workspace string `json:"workspace"`
	Content   string `json:"content"`
}

//ts:export FileSaved
type fileSavedResponse struct {
	Status string `json:"status"` // always "ok"
	Size   int    `json:"size"`
}

// ExplorerWriteFile saves the text of a file, also of a new one, and commits it in a
// repository of the workspace.
// If-Match names the version that the text started from; the answer is 409 when
// the file has changed since.
func (b *Board) ExplorerWriteFile(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[writeFileRequest](w, r)
	if !ok {
		return
	}
	path, refused := b.findPath(req.Path, req.Workspace)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	if len(req.Content) > maxFileWriteSize {
		failWith(w, r, failFileTooLarge, nil, map[string]any{"size": len(req.Content), "max": maxFileWriteSize})
		return
	}
	// A link can lead into the folder of git under another name.
	if isGitPath(path.named) || isGitPath(path.real) {
		fail(w, r, failFileProtected, nil)
		return
	}
	if _, err := os.Stat(filepath.Dir(path.real)); errors.Is(err, fs.ErrNotExist) {
		fail(w, r, failFileFolderMissing, nil)
		return
	}

	data := []byte(req.Content)
	switch err := saveFile(path.real, data, r.Header.Get("If-Match")); {
	case errors.Is(err, errFileChanged):
		fail(w, r, failFileChanged, nil)
		return
	case errors.Is(err, errFileNotText):
		fail(w, r, failFileNotText, nil)
		return
	case err != nil:
		fail(w, r, failFileNotSaved, err)
		return
	}
	// A page that Wallfacer keeps is in no repository, also when the folder of its data lies in
	// one of the person. A file is saved, whether or not git takes the commit.
	if path.repository != "" {
		b.commitExplorerWrite(context.WithoutCancel(r.Context()), path.repository, path.real)
	}

	w.Header().Set("ETag", fileVersion(data))
	reply.JSON(w, http.StatusOK, fileSavedResponse{Status: "ok", Size: len(data)})
}

// taskPromptEntry is the prompt of a task, listed like a file.
//
//ts:export TaskPromptEntry
type taskPromptEntry struct {
	TaskID    string    `json:"task_id"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ExplorerTaskPrompts lists the tasks whose prompt can still be changed, the one
// that changed last first. ?status= has the statuses to list, separated by
// commas: "backlog", which is the default, and "waiting".
func (b *Board) ExplorerTaskPrompts(w http.ResponseWriter, r *http.Request) {
	var statuses []store.TaskStatus
	for name := range strings.SplitSeq(cmp.Or(r.URL.Query().Get("status"), string(store.TaskStatusBacklog)), ",") {
		status := store.TaskStatus(strings.TrimSpace(name))
		if status != store.TaskStatusBacklog && status != store.TaskStatusWaiting {
			fail(w, r, failFilePromptStatus, nil)
			return
		}
		statuses = append(statuses, status)
	}
	s := b.store
	entries := []taskPromptEntry{}
	for _, t := range s.ListTasks(r.Context(), false) {
		if !slices.Contains(statuses, t.Status) {
			continue
		}
		entries = append(entries, taskPromptEntry{
			TaskID:    t.ID.String(),
			Title:     t.Label(),
			Status:    string(t.Status),
			UpdatedAt: t.UpdatedAt.UTC(),
		})
	}
	slices.SortFunc(entries, func(a, b taskPromptEntry) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	reply.JSON(w, http.StatusOK, entries)
}
