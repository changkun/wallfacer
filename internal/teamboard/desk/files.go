// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/teamboard/client"
)

// waiting has the files that are here and belong to no task yet. One of the board comes there
// first.
func (d *Desk) waiting() attachment.Waiting { return attachment.WaitingIn(d.tasks.DataDir()) }

// File returns a file of the board, or [attachment.ErrGone] when the server does not have it.
func (d *Desk) File(ctx context.Context, id uuid.UUID) (attachment.Source, error) {
	here, err := d.waiting().Find(id)
	if !errors.Is(err, attachment.ErrGone) {
		return here, err
	}
	name, content, err := d.at.OpenFile(ctx, d.board, id)
	if client.IsRefused(err, "not_found") {
		return attachment.Source{}, attachment.ErrGone
	}
	if err != nil {
		return attachment.Source{}, err
	}
	return d.waiting().Take(id, name, bytes.NewReader(content))
}

// GiveFiles has the server keep the files that wait here for a text that names them. It is
// that of a task on the board, or of a new one when task is empty.
func (d *Desk) GiveFiles(ctx context.Context, task string, files []teamboard.File) error {
	if len(files) == 0 {
		return nil
	}
	var there teamboard.Detail
	if task != "" {
		var err error
		if there, err = d.at.Task(ctx, d.board, task); err != nil {
			return err
		}
	}
	for _, f := range files {
		if slices.ContainsFunc(there.Wrote.Files, func(t teamboard.File) bool { return t.ID == f.ID && !t.Missing }) {
			continue
		}
		here, err := d.waiting().Find(f.ID)
		if errors.Is(err, attachment.ErrGone) {
			continue // the board says that it is missing
		}
		if err != nil {
			return err
		}
		if err := d.give(ctx, here); err != nil {
			return err
		}
	}
	return nil
}

func (d *Desk) give(ctx context.Context, f attachment.Source) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	content, err := io.ReadAll(in)
	if err := errors.Join(err, in.Close()); err != nil {
		return err
	}
	_, err = d.at.KeepFile(ctx, d.board, f.ID, f.Name, content)
	return err
}

// owesFiles reports whether a task here has files that the server was not given.
func owesFiles(t *store.Task) bool {
	return slices.ContainsFunc(t.Files, func(f attachment.File) bool { return !wasGiven(t.Shared, f.ID) })
}

func wasGiven(on *store.Shared, id uuid.UUID) bool {
	_, given := on.Files[id.String()]
	return given
}

// giveFiles has the server keep the files of a task before it is told of the text that names
// them, and notes in on which it has taken. Those that it had no room for are tried again
// with each text, which goes to the others without them until then.
func (r *round) giveFiles(ctx context.Context, t *store.Task, on *store.Shared) error {
	for _, f := range t.Files {
		id := f.ID.String()
		if on.Files[id] {
			continue
		}
		err := r.give(ctx, r.tasks.FilesOf(t.ID).Source(f))
		if isAway(ctx, err) {
			return err
		}
		if err != nil {
			logger.Handler.WarnContext(ctx, "a file of a task is not on the board of the team", "task", t.ID, "file", id, "error", err)
		}
		if on.Files == nil {
			on.Files = map[string]bool{}
		}
		on.Files[id] = err == nil
	}
	return nil
}

// takeFiles returns the files that a text on the board names, as a task here that is before or
// nil is to have them, and notes in on what the server has of them.
func (r *round) takeFiles(ctx context.Context, named []teamboard.File, before *store.Task, on *store.Shared) ([]attachment.Source, error) {
	var had, files []attachment.Source
	on.Files = map[string]bool{}
	if before != nil {
		had = r.filesOf(before)
	}
	for _, f := range named {
		i := slices.IndexFunc(had, func(h attachment.Source) bool { return h.ID == f.ID })
		if i >= 0 {
			files, on.Files[f.ID.String()] = append(files, had[i]), !f.Missing
			continue
		}
		got, err := attachment.Source{}, attachment.ErrGone
		if !f.Missing {
			got, err = r.File(ctx, f.ID)
		}
		switch {
		case errors.Is(err, attachment.ErrGone):
			on.Absent = append(on.Absent, f.File)
		case err != nil:
			return nil, err
		default:
			files, on.Files[f.ID.String()] = append(files, got), true
		}
	}
	// What the person has added here since is not in the text yet.
	for _, h := range had {
		if !wasGiven(before.Shared, h.ID) && !slices.ContainsFunc(files, func(f attachment.Source) bool { return f.ID == h.ID }) {
			files = append(files, h)
		}
	}
	return files, nil
}

func (r *round) filesOf(t *store.Task) []attachment.Source {
	files := make([]attachment.Source, len(t.Files))
	for i, f := range t.Files {
		files[i] = r.tasks.FilesOf(t.ID).Source(f)
	}
	return files
}

// sameFiles reports whether a task has these files, in any order.
func sameFiles(has []attachment.File, files []attachment.Source) bool {
	return len(has) == len(files) && !slices.ContainsFunc(files, func(f attachment.Source) bool {
		return !slices.ContainsFunc(has, func(h attachment.File) bool { return h.ID == f.ID })
	})
}

// byID names files by what is the same on every computer: a folder that has two files of one
// name gives the second another one.
func byID(files []teamboard.File) []teamboard.File {
	named := make([]teamboard.File, len(files))
	for i, f := range files {
		named[i].ID = f.ID
	}
	slices.SortFunc(named, func(a, b teamboard.File) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return named
}

// namedBy returns the files that the text of a task here names on the board.
func namedBy(t *store.Task, on *store.Shared) []teamboard.File {
	var named []teamboard.File
	for _, f := range t.Files {
		named = append(named, teamboard.File{File: f})
	}
	if on == nil {
		return named
	}
	for _, f := range on.Absent {
		if len(named) < attachment.MostFiles {
			named = append(named, teamboard.File{File: f})
		}
	}
	return named
}
