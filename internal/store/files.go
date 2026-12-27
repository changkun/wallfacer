// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/comments"
	"latere.ai/x/wallfacer/internal/logger"
)

// FilesOf returns the folder with what people gave the agent of a task: the files
// of the task itself and those of the messages to it. It goes with the task.
func (s *Store) FilesOf(id uuid.UUID) attachment.Folder {
	return attachment.FolderIn(filepath.Join(s.dir, id.String()))
}

// CommentsOn returns the threads on the changes of a task. They go with the task.
func (s *Store) CommentsOn(id uuid.UUID) comments.Folder {
	return comments.In(filepath.Join(s.dir, id.String()))
}

// Comments returns the threads on the files of the workspace.
func (s *Store) Comments() comments.Folder { return comments.In(s.dir, s.commented) }

func (s *Store) commented() { s.comments.Publish(struct{}{}) }

// CommentsFor returns all threads that the agent of a task can be asked about.
func (s *Store) CommentsFor(id uuid.UUID) comments.Folders {
	return comments.Folders{s.CommentsOn(id), s.Comments()}
}

// editWithFiles makes the changes of e, among them that the task has the files that
// e names and no others. One that the task has already stays as it is.
func (s *Store) editWithFiles(ctx context.Context, id uuid.UUID, e TaskEdit, allowed func(*Task) error) error {
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return err
	}
	folder := s.FilesOf(id)
	// Before the task is locked, because a disk without links copies them.
	added, err := folder.Add(slices.DeleteFunc(slices.Clone(*e.Files), func(f attachment.Source) bool { return hasFile(task.Files, f.ID) }))
	if err != nil {
		return err
	}
	var dropped []attachment.File
	err = s.mutateTask(id, func(t *Task) error {
		if err := allowed(t); err != nil {
			return err
		}
		e.apply(t)
		t.Files, dropped = chooseFiles(append(t.Files, added...), *e.Files)
		return nil
	})
	if err != nil {
		return errors.Join(err, folder.Remove(added))
	}
	if err := folder.Remove(dropped); err != nil {
		logger.Store.Warn("a file that was taken off a task is still in its folder", "task", id, "error", err)
	}
	return nil
}

// chooseFiles returns those of the files that are wanted, in that order, and the others.
func chooseFiles(files []attachment.File, wanted []attachment.Source) (chosen, others []attachment.File) {
	for _, w := range wanted {
		if i := slices.IndexFunc(files, func(f attachment.File) bool { return f.ID == w.ID }); i >= 0 {
			chosen = append(chosen, files[i])
		}
	}
	return chosen, slices.DeleteFunc(files, func(f attachment.File) bool { return hasFile(chosen, f.ID) })
}

func hasFile(files []attachment.File, id uuid.UUID) bool {
	return slices.ContainsFunc(files, func(f attachment.File) bool { return f.ID == id })
}
