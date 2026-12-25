// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"

	"github.com/google/uuid"
)

// A PullRef names the pull request that the work of a task is in.
//
//ts:export
type PullRef struct {
	ID     string `json:"id"` // what the host calls it in its API
	Number int    `json:"number"`
	URL    string `json:"url"`
}

// SetPull stores the pull request that the work in a folder is in.
func (s *Store) SetPull(_ context.Context, id uuid.UUID, folder string, pull PullRef) error {
	return s.mutateTask(id, func(t *Task) error {
		if t.Pulls == nil {
			t.Pulls = map[string]PullRef{}
		}
		t.Pulls[folder] = pull
		return nil
	})
}
