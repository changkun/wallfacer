// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/reply"
)

var failGivenFileNotFound = failure.New(failure.NotFound, "attached_file_not_found",
	"This file does not exist or was removed.")

// KeepFile stores the body of the request as a file that waits to be sent.
func (b *Board) KeepFile(w http.ResponseWriter, r *http.Request) {
	b.SweepFiles()
	file, err := b.WaitingFiles().Keep(r.URL.Query().Get("name"), r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		failWith(w, r, attachment.TooLarge, nil, map[string]any{"most_bytes": attachment.MostBytes})
		return
	}
	if err != nil {
		fail(w, r, core.FailGivenFileNotKept, err)
		return
	}
	reply.JSON(w, http.StatusCreated, file)
}

// ServeWaitingFile answers with a file that waits to be sent.
func (b *Board) ServeWaitingFile(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("file"))
	if err != nil {
		fail(w, r, core.FailInvalidID, err)
		return
	}
	file, err := b.WaitingFiles().Find(id)
	serveFile(w, r, file, err)
}

// ServeTaskFile answers with a file of a task or of a message to it.
func (b *Board) ServeTaskFile(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	file, err := b.Store.FilesOf(id).Find(r.PathValue("name"))
	serveFile(w, r, file, err)
}

// ServeChatFile answers with a file of a message in a chat.
func (b *Board) ServeChatFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	chat := b.LookupThreadStore(id)
	if chat == nil {
		fail(w, r, core.FailChatNotFound, nil)
		return
	}
	file, err := chat.Files().Find(r.PathValue("name"))
	serveFile(w, r, file, err)
}

// serveFile answers with a file that was looked for with the result err.
func serveFile(w http.ResponseWriter, r *http.Request, file attachment.Source, err error) {
	if errors.Is(err, attachment.ErrGone) {
		fail(w, r, failGivenFileNotFound, nil)
		return
	}
	if err != nil {
		fail(w, r, core.FailGivenFileUnreadable, err)
		return
	}
	content, err := file.Open()
	if err != nil {
		fail(w, r, core.FailGivenFileUnreadable, err)
		return
	}
	defer func() { _ = content.Close() }() // it was only read
	info, err := content.Stat()
	if err != nil {
		fail(w, r, core.FailGivenFileUnreadable, err)
		return
	}
	file.Serve(w, r, info.ModTime(), content)
}
