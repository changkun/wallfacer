// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failGivenFileTooLarge = newFailure(http.StatusRequestEntityTooLarge, "attached_file_too_large",
		fmt.Sprintf("A file can have %d MB at most.", attachment.MostBytes>>20))
	failGivenFilesTooMany = newFailure(http.StatusUnprocessableEntity, "attached_files_too_many",
		fmt.Sprintf("At most %d files can go with one text. Remove some of them.", attachment.MostFiles))
	failGivenFileGone = newFailure(http.StatusUnprocessableEntity, "attached_file_gone",
		"A file is not there any more, because it was added long ago and never sent. Remove it and add it again.")
	failGivenFileNotFound = newFailure(http.StatusNotFound, "attached_file_not_found",
		"This file does not exist or was removed.")
	failGivenFileNotKept = newFailure(http.StatusInternalServerError, "attached_file_not_kept",
		"The file could not be stored. Check the free space on the disk, then try again.")
	failGivenFileUnreadable = newFailure(http.StatusInternalServerError, "attached_file_unreadable",
		"The file could not be read. The server log has the reason.")
)

// waitingFiles are the files that people have chosen and not sent.
func (b *Board) waitingFiles() attachment.Waiting {
	return attachment.WaitingIn(b.store.DataDir())
}

// sweepFiles removes the files that nobody has sent for a long time.
func (b *Board) sweepFiles() {
	if err := b.waitingFiles().Sweep(time.Now()); err != nil {
		logger.Handler.Warn("files that nobody has sent are still there", "workspace", b.id, "error", err)
	}
}

// KeepFile stores the body of the request as a file that waits to be sent.
func (b *Board) KeepFile(w http.ResponseWriter, r *http.Request) {
	b.sweepFiles()
	file, err := b.waitingFiles().Keep(r.URL.Query().Get("name"), r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		failWith(w, r, failGivenFileTooLarge, nil, map[string]any{"most_bytes": attachment.MostBytes})
		return
	}
	if err != nil {
		fail(w, r, failGivenFileNotKept, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, file)
}

// chosenFiles returns the files with these IDs, which wait, or are in the folder of
// what is changed: a task that keeps a file names it again. It answers why a request
// with them cannot be served, or nil.
func (b *Board) chosenFiles(ids []uuid.UUID, has attachment.Folder, already []attachment.File) ([]attachment.Source, *refusal) {
	if len(ids) > attachment.MostFiles {
		return nil, &refusal{failure: failGivenFilesTooMany, details: map[string]any{"most": attachment.MostFiles}}
	}
	var chosen []attachment.Source
	for _, id := range ids {
		if slices.ContainsFunc(chosen, func(f attachment.Source) bool { return f.ID == id }) {
			continue
		}
		if i := slices.IndexFunc(already, func(f attachment.File) bool { return f.ID == id }); i >= 0 {
			chosen = append(chosen, has.Source(already[i]))
			continue
		}
		file, err := b.waitingFiles().Find(id)
		if errors.Is(err, attachment.ErrGone) {
			return nil, &refusal{failure: failGivenFileGone, details: map[string]any{"file": id}}
		}
		if err != nil {
			return nil, &refusal{failure: failGivenFileUnreadable, cause: err}
		}
		chosen = append(chosen, file)
	}
	return chosen, nil
}

// ServeWaitingFile answers with a file that waits to be sent.
func (b *Board) ServeWaitingFile(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("file"))
	if err != nil {
		fail(w, r, failInvalidID, err)
		return
	}
	file, err := b.waitingFiles().Find(id)
	serveFile(w, r, file, err)
}

// ServeTaskFile answers with a file of a task or of a message to it.
func (b *Board) ServeTaskFile(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	file, err := b.store.FilesOf(id).Find(r.PathValue("name"))
	serveFile(w, r, file, err)
}

// ServeChatFile answers with a file of a message in a chat.
func (b *Board) ServeChatFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	chat := b.lookupThreadStore(id)
	if chat == nil || b.chatHidden(r, id) {
		fail(w, r, failChatNotFound, nil)
		return
	}
	file, err := chat.Files().Find(r.PathValue("name"))
	serveFile(w, r, file, err)
}

// filePolicy keeps what is in a file from running and from asking anybody for
// anything, also when it is opened as a page of its own.
const filePolicy = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

// serveFile answers with a file that was looked for with the result err.
func serveFile(w http.ResponseWriter, r *http.Request, file attachment.Source, err error) {
	if errors.Is(err, attachment.ErrGone) {
		fail(w, r, failGivenFileNotFound, nil)
		return
	}
	if err != nil {
		fail(w, r, failGivenFileUnreadable, err)
		return
	}
	content, err := file.Open()
	if err != nil {
		fail(w, r, failGivenFileUnreadable, err)
		return
	}
	defer func() { _ = content.Close() }() // it was only read
	info, err := content.Stat()
	if err != nil {
		fail(w, r, failGivenFileUnreadable, err)
		return
	}
	how := "attachment"
	if file.Shown() {
		how = "inline"
	}
	w.Header().Set("Content-Type", file.Type)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(how, map[string]string{"filename": file.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", filePolicy)
	w.Header().Set("Cache-Control", "private, no-cache") // another file can get the name of one that was removed
	http.ServeContent(w, r, "", info.ModTime(), content)
}

// promptOf returns the prompt of a task as an agent gets it, with the files that came
// with it.
func promptOf(s *store.Store, t *store.Task) string {
	return s.FilesOf(t.ID).Tell(t.Prompt, t.Files)
}
