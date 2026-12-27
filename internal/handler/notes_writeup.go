// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failNoteWriting = newFailure(http.StatusConflict, "note_being_written_up",
		"The note is being written up already.")
	failNoteWritten = newFailure(http.StatusConflict, "note_written_up",
		"The note was written up already.")
	failNoteEmpty = newFailure(http.StatusUnprocessableEntity, "note_empty",
		"There is nothing to write up yet. Type something or add a transcript first.")
)

// WriteUpNote has an agent write up a note. The answer comes at once, and the note says
// how far it is.
func (b *Board) WriteUpNote(w http.ResponseWriter, r *http.Request) {
	n, err := b.writeUp(r.Context(), r.PathValue("note"), nil)
	answerNote(w, r, http.StatusAccepted, n, err)
}

// writeUp has an agent write up a note in the background. ctx says who wants it, because
// the agent is told of the tasks that they may see; with nobody signed in that is all of
// them. The error is one of [notes.Folder.Begin]. How it ends is in the note, with which
// done is called unless it is nil.
func (b *Board) writeUp(ctx context.Context, id string, done func(context.Context, notes.Note)) (notes.Note, error) {
	folder, known := b.Notes(), b.knownWork(ctx)
	n, err := folder.Begin(id)
	if err != nil {
		return n, err
	}
	b.goBackground("note", func() {
		if err := folder.WriteUp(b.open, id, b.AnswerWithoutTools, known); err != nil && !errors.Is(err, notes.ErrNotFound) {
			logger.Handler.Warn("a note was not written up", "workspace", b.id, "note", id, "error", err)
		}
		if done == nil {
			return
		}
		if n, err := folder.Read(id); err == nil {
			done(b.open, n)
		}
	})
	return n, nil
}

// AnswerWithoutTools has an agent answer a prompt, and books what it used as work on the
// notes of the workspace. It is their [ask.Agent]. The prompt has all that the agent
// knows, so text of others can be in it.
func (b *Board) AnswerWithoutTools(ctx context.Context, prompt string) (string, error) {
	answer, err := b.runner.Answer(ctx, runner.AnswerTurn{Folders: b.Folders(), Activity: store.SandboxActivityNote, Prompt: prompt})
	if errors.Is(err, runner.ErrLimit) {
		return "", &ask.Error{Problem: ask.AtLimit, Err: err}
	}
	if _, missing := errors.AsType[*harness.NotInstalledError](err); missing {
		return "", &ask.Error{Problem: ask.NoAgent, Err: err}
	}
	if err != nil {
		return "", err
	}
	b.bookRound(ctx, b.key, b.Folders(), answer.Usage)
	return answer.Text, nil
}

// knownWork returns the open tasks that somebody may see, and the specs.
func (b *Board) knownWork(ctx context.Context) []notes.Link {
	var known []notes.Link
	for _, t := range b.store.TasksForPrincipal(ctx, principalFrom(ctx), false) {
		if !t.IsRoutine() && t.Status != store.TaskStatusDone && t.Status != store.TaskStatusCancelled {
			known = append(known, notes.Link{Kind: notes.KindTask, ID: t.ID.String(), Title: t.Label()})
		}
	}
	return append(known, b.knownSpecs()...)
}

// knownSpecs returns the specs of the workspace that are not archived.
func (b *Board) knownSpecs() []notes.Link {
	var known []notes.Link
	for _, node := range b.specTree().Nodes {
		if node.Spec.Status != spec.StatusArchived {
			known = append(known, notes.Link{Kind: notes.KindSpec, ID: node.Path, Folder: node.Workspace, Title: node.Spec.Title})
		}
	}
	return known
}

// withSpecs returns a note whose proposals name the specs that were written for them.
func (b *Board) withSpecs(id string) (notes.Note, error) {
	n, err := b.Notes().Read(id)
	if err != nil || !slices.ContainsFunc(n.Proposals, notes.Proposal.WantsSpec) {
		return n, err
	}
	return b.Notes().FindSpecs(id, b.knownSpecs())
}
