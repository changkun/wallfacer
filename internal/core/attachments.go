// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// What can be wrong with the files that a person gives an agent.
var (
	failGivenFilesTooMany = failure.New(failure.Unprocessable, "attached_files_too_many",
		fmt.Sprintf("You can attach up to %d files. Remove some of them.", attachment.MostFiles))
	failGivenFileGone = failure.New(failure.Unprocessable, "attached_file_gone",
		"An attachment has expired. Remove it and attach it again.")
	FailGivenFileNotKept = failure.New(failure.Fault, "attached_file_not_kept",
		"The file could not be saved. Check the free disk space and try again.")
	FailGivenFileUnreadable = failure.New(failure.Fault, "attached_file_unreadable",
		"The file could not be read. See the server log.")
)

// WaitingFiles are the files that people have chosen and not sent.
func (b *Board) WaitingFiles() attachment.Waiting {
	return attachment.WaitingIn(b.Store.DataDir())
}

// SweepFiles removes the files that nobody has sent for a long time.
func (b *Board) SweepFiles() {
	if err := b.WaitingFiles().Sweep(time.Now()); err != nil {
		logger.Core.Warn("files that nobody has sent are still there", "workspace", b.id, "error", err)
	}
}

// ChosenFiles returns the files with these IDs, which wait, or are in the folder of
// what is changed: a task that keeps a file names it again. It answers why a request
// with them cannot be served, or nil.
func (b *Board) ChosenFiles(ids []uuid.UUID, has attachment.Folder, already []attachment.File) ([]attachment.Source, *Refusal) {
	if len(ids) > attachment.MostFiles {
		return nil, &Refusal{Failure: failGivenFilesTooMany, Details: map[string]any{"most": attachment.MostFiles}}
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
		file, err := b.WaitingFiles().Find(id)
		if errors.Is(err, attachment.ErrGone) {
			return nil, &Refusal{Failure: failGivenFileGone, Details: map[string]any{"file": id}}
		}
		if err != nil {
			return nil, &Refusal{Failure: FailGivenFileUnreadable, Cause: err}
		}
		chosen = append(chosen, file)
	}
	return chosen, nil
}

// promptOf returns the prompt of a task as an agent gets it, with the files that came
// with it.
func promptOf(s *store.Store, t *store.Task) string {
	return s.FilesOf(t.ID).Tell(t.Prompt, t.Files)
}
