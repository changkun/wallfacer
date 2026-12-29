// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

// A PullRef names the pull request that the work of a task is in.
//
//ts:export
type PullRef struct {
	ID     string `json:"id"` // what the host calls it in its API
	Number int    `json:"number"`
	URL    string `json:"url"`
	// Branch is the one that it has on the host, and empty when that is the branch
	// of the task.
	Branch string `json:"branch,omitempty"`
	// Head is the last commit that a landing has pushed to it, or empty when
	// somebody else has opened it. Once it is merged, it is the last commit that
	// was merged.
	Head string `json:"head,omitempty"`
	// Merged is the commit as which it was merged, and empty before.
	Merged string `json:"merged,omitempty"`
	// Closed is set when it was closed without a merge.
	Closed bool `json:"closed,omitzero"`
	// Wanted is set when a person has chosen a pull request for this work, whatever the
	// workspace has chosen. As long as it is open, the work goes there and nowhere else.
	Wanted bool `json:"wanted,omitzero"`
	// Asked is the last commit that the host was asked to merge.
	Asked string `json:"asked,omitempty"`
}

// IsOpen reports whether there is a pull request that has not ended, as far as the
// host has said.
func (p PullRef) IsOpen() bool { return p.ID != "" && p.Merged == "" && !p.Closed }

// WantsPull reports whether the work in a folder goes into a pull request because a person has
// chosen that for the task.
func (t *Task) WantsPull(folder string) bool {
	pull := t.Pulls[folder]
	return pull.IsOpen() && pull.Wanted || t.Landing != nil && slices.Contains(t.Landing.InPull, folder)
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

// AskedToMerge stores that the host was asked to merge a pull request with this
// last commit. A landing can have opened another one meanwhile.
func (s *Store) AskedToMerge(_ context.Context, id uuid.UUID, folder, pull, commit string) error {
	return s.mutateTask(id, func(t *Task) error {
		if ref := t.Pulls[folder]; ref.ID == pull {
			ref.Asked = commit
			t.Pulls[folder] = ref
		}
		return nil
	})
}
