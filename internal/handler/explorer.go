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
	slashpath "path"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
)

// maxFileWriteSize is the size of the largest text that ExplorerWriteFile saves.
const maxFileWriteSize = 2 << 20

// What can be wrong with a file that a person opens or saves.
var (
	failFileNotFolder = failure.New(failure.Invalid, "file_not_folder",
		"This is a file, not a folder.")
	failFileIsFolder = failure.New(failure.Invalid, "file_is_folder",
		"This is a folder. Open a file in it.")
	failFileTooLarge = failure.New(failure.TooLarge, "file_too_large",
		"This file is too large to edit here. Open it in another editor.")
	failFileFolderMissing = failure.New(failure.Invalid, "file_folder_missing",
		"The folder of this file does not exist. Create it first.")
	failFileNotSaved = failure.New(failure.Fault, "file_not_saved",
		"The file could not be saved. Check its permissions and the free disk space.")
	failFilePromptStatus = failure.New(failure.Unprocessable, "file_prompt_status_invalid",
		"Only tasks in the backlog and waiting ones are listed here.")
)

// findFile returns the file that the query names, see FindNamed.
func (b *Board) findFile(r *http.Request) (core.ExplorerPath, fs.FileInfo, *core.Refusal) {
	path, refused := b.FindNamed(r.URL.Query())
	if refused != nil {
		return path, nil, refused
	}
	info, err := path.Files.Stat(path.Name)
	switch {
	case err != nil:
		return path, nil, core.UnreadableFile(err)
	case info.IsDir():
		return path, nil, &core.Refusal{Failure: failFileIsFolder}
	}
	return path, info, nil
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
	path, refused := b.FindPath(query.Get("path"), query.Get("workspace"))
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	if info, err := path.Files.Stat(path.Name); err == nil && !info.IsDir() {
		fail(w, r, failFileNotFolder, nil)
		return
	}
	entries, err := path.Files.ReadDir(path.Name)
	if err != nil {
		refuse(w, r, core.UnreadableFile(err))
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
		refuse(w, r, refused)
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
	data, err := path.Files.ReadFile(path.Name)
	if err != nil {
		refuse(w, r, core.UnreadableFile(err))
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
	path, refused := b.FindPath(req.Path, req.Workspace)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	if len(req.Content) > maxFileWriteSize {
		failWith(w, r, failFileTooLarge, nil, map[string]any{"size": len(req.Content), "max": maxFileWriteSize})
		return
	}
	// A link can lead into the folder of git under another name.
	if place.IsGitPath(path.Named) || place.IsGitPath(path.Real()) {
		fail(w, r, core.FailFileProtected, nil)
		return
	}
	if _, err := path.Files.Stat(slashpath.Dir(path.Name)); errors.Is(err, fs.ErrNotExist) {
		fail(w, r, failFileFolderMissing, nil)
		return
	}

	data := []byte(req.Content)
	err := saveIn(r.Header.Get("If-Match"),
		func() ([]byte, error) { return path.Files.ReadFile(path.Name) },
		func() error { return path.Files.Write(path.Name, data) })
	switch {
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
	if path.Repository != "" {
		b.CommitExplorerWrite(context.WithoutCancel(r.Context()), path.Repository, path.Real())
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
	s := b.Store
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
