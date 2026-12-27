// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/project"
)

// Projects returns the projects of the workspace.
func (s *Store) Projects() project.Folder { return project.Of(s.dir) }

// MoveToProject has a task belong to another project, in whatever state it is.
func (s *Store) MoveToProject(_ context.Context, id uuid.UUID, to string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Project = to
		return nil
	})
}
