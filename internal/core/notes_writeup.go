// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"slices"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// WriteUp has an agent write up a note in the background. The error is one of [notes.Folder.Begin]. How it ends is in the note, with which
// done is called unless it is nil.
func (b *Board) WriteUp(ctx context.Context, id string, done func(context.Context, notes.Note)) (notes.Note, error) {
	folder, known := b.Notes(), b.knownWork(ctx)
	n, err := folder.Begin(id)
	if err != nil {
		return n, err
	}
	b.GoBackground("note", func() {
		if err := folder.WriteUp(b.open, id, b.withoutTools(atNote(n), store.SandboxActivityNote, false), known); err != nil && !errors.Is(err, notes.ErrNotFound) {
			logger.Core.Warn("a note was not written up", "workspace", b.id, "note", id, "error", err)
		}
		b.ToldOfNotes()
		if done == nil {
			return
		}
		if n, err := folder.Read(id); err == nil {
			done(b.open, n)
		}
	})
	return n, nil
}

func atNote(n notes.Note) atwork.Piece {
	return atwork.Piece{Kind: atwork.Note, ID: n.ID, Name: n.Title}
}

// knownWork returns the open tasks and the specs.
func (b *Board) knownWork(ctx context.Context) []notes.Link {
	var known []notes.Link
	for _, t := range b.Store.ListTasks(ctx, false) {
		if !t.IsRoutine() && !t.Status.IsFinished() {
			known = append(known, notes.Link{Kind: notes.KindTask, ID: t.ID.String(), Title: t.Label()})
		}
	}
	return append(known, b.knownSpecs()...)
}

// knownSpecs returns the specs of the workspace that are not archived.
func (b *Board) knownSpecs() []notes.Link {
	var known []notes.Link
	for _, node := range b.SpecTree().Nodes {
		if node.Spec.Status != spec.StatusArchived {
			known = append(known, notes.Link{Kind: notes.KindSpec, ID: node.Path, Folder: node.Workspace, Title: node.Spec.Title})
		}
	}
	return known
}

// NoteWithSpecs returns a note whose proposals name the specs that were written for them.
func (b *Board) NoteWithSpecs(id string) (notes.Note, error) {
	n, err := b.Notes().Read(id)
	if err != nil || !slices.ContainsFunc(n.Proposals, notes.Proposal.WantsSpec) {
		return n, err
	}
	return b.Notes().FindSpecs(id, b.knownSpecs())
}
