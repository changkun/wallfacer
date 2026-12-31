// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var failProposalNotFound = failure.New(failure.NotFound, "note_proposal_not_found",
	"This proposal no longer exists. Reload the page.")

// AcceptProposal makes a task of a proposal and answers with the note, which names it.
func (b *Board) AcceptProposal(w http.ResponseWriter, r *http.Request) {
	n, err := b.Notes().Accept(r.PathValue("note"), r.PathValue("proposal"), noteTasks{b, r})
	if err != nil {
		failNote(w, r, err, core.FailTaskNotSaved)
		return
	}
	reply.JSON(w, http.StatusOK, n)
}

// DismissProposal puts a proposal aside or takes it back.
func (b *Board) DismissProposal(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Dismissed bool `json:"dismissed"`
	}](w, r)
	if !ok {
		return
	}
	n, err := b.Notes().Dismiss(r.PathValue("note"), r.PathValue("proposal"), req.Dismissed)
	answerNote(w, r, http.StatusOK, n, err)
}

// noteTasks is the board as a place for the tasks of a person who accepts proposals.
type noteTasks struct {
	*Board
	r *http.Request
}

func (t noteTasks) Has(id string) bool {
	task, err := uuid.Parse(id)
	if err != nil {
		return false
	}
	_, err = t.Store.GetTask(t.r.Context(), task)
	return err == nil
}

func (t noteTasks) Make(note notes.Note, p notes.Proposal) error {
	id, err := uuid.Parse(p.Task)
	if err != nil {
		return err
	}
	opts := store.TaskCreateOptions{ID: id, Title: p.Title, Prompt: p.Prompt, NoteID: note.ID, Project: t.ProjectAfter(note.Project), CreatedBy: core.PersonIn(t.r.Context())}
	_, err = t.MakeTasks(t.r.Context(), store.TriggerUser, work.Wait, opts)
	return err
}
