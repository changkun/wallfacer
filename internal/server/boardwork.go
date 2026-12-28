// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"cmp"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// These are the requests about what goes with the tasks of a board: files, projects, notes.

// keepFile stores the body of the request. A computer says which ID the file has there.
func (s *Server) keepFile(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	about := r.URL.Query()
	id, err := uuid.Parse(cmp.Or(about.Get("id"), uuid.NewString()))
	if err != nil {
		failure.InvalidBody.Answer(w, r, err)
		return
	}
	content, err := io.ReadAll(r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		attachment.TooLarge.Answer(w, r, nil)
		return
	}
	if err != nil {
		failure.InvalidBody.Answer(w, r, err)
		return
	}
	f, err := s.boards.KeepFile(r.Context(), c, r.PathValue("board"), id, about.Get("name"), content)
	give(w, r, http.StatusCreated, f, err)
}

func (s *Server) showFile(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	id, err := uuid.Parse(r.PathValue("file"))
	if err != nil {
		failNotFound.Answer(w, r, nil)
		return
	}
	f, content, err := s.boards.OpenFile(r.Context(), c, r.PathValue("board"), id)
	if err != nil {
		refuse(w, r, err, failNotFound)
		return
	}
	f.Serve(w, r, time.Time{}, bytes.NewReader(content))
}

func (s *Server) putProject(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.Project](w, r); ok {
		p, err := s.boards.PutProject(r.Context(), c, r.PathValue("board"), *req)
		give(w, r, http.StatusOK, p, err)
	}
}

func (s *Server) handOnProject(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.NewLead](w, r); ok {
		done(w, r, s.boards.HandOnProject(r.Context(), c, r.PathValue("board"), r.PathValue("project"), req.Person))
	}
}

func (s *Server) listNotes(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	list, err := s.boards.Notes(r.Context(), c, r.PathValue("board"))
	give(w, r, http.StatusOK, teamboard.NoteVersions{Notes: list}, err)
}

func (s *Server) showNote(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	n, err := s.boards.Note(r.Context(), c, r.PathValue("board"), r.PathValue("note"))
	give(w, r, http.StatusOK, n, err)
}

func (s *Server) putNote(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	if req, ok := failure.Decode[teamboard.NoteChange](w, r); ok {
		n, err := s.boards.PutNote(r.Context(), c, r.PathValue("board"), r.PathValue("note"), *req)
		give(w, r, http.StatusOK, n, err)
	}
}

func (s *Server) takeNoteBack(w http.ResponseWriter, r *http.Request, c boards.Caller) {
	done(w, r, s.boards.TakeNoteBack(r.Context(), c, r.PathValue("board"), r.PathValue("note")))
}
