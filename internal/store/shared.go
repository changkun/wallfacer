// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"maps"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
)

// Shared ties a task to the one on a board of a team that it is, see internal/teamboard.
// The server has the last word on the text, and this computer on everything else.
//
//ts:export
type Shared struct {
	Board string `json:"board"` // its ID at the server
	// ID is that of the task at the server. It is that of the task here unless the task
	// has been here before.
	ID string `json:"id"`
	// Version and Sum are those of the text that both sides had last.
	Version int64  `json:"version"`
	Sum     string `json:"sum"`
	// Messages is how many of those at the server are among the remarks here.
	Messages int `json:"messages,omitzero"`
	// Needs are the tasks of others that have to be over before this one starts, by
	// their IDs at the server. Those that are here are in DependsOn.
	Needs []string `json:"needs,omitempty"`
	// Files are those of the task that the server was given, by their IDs, and whether it has
	// taken them: it has no room without end.
	Files map[string]bool `json:"files,omitempty"`
	// Absent are the files that the text names and the server does not have.
	Absent []attachment.File `json:"absent,omitempty"`
	// ChangedBy is the ID of the person who has changed what the agent reads since the one
	// whose task it is has looked at it.
	ChangedBy string `json:"changed_by,omitempty"`
	// Left is set once somebody else has the task, or nobody. What is here is not on the
	// board then.
	Left bool `json:"left,omitzero"`
}

func (s *Shared) clone() *Shared {
	if s == nil {
		return nil
	}
	c := *s
	c.Needs, c.Files, c.Absent = slices.Clone(s.Needs), maps.Clone(s.Files), slices.Clone(s.Absent)
	return &c
}

// IsOn reports whether the task is one of this board.
func (t *Task) IsOn(board string) bool {
	return t.Shared != nil && t.Shared.Board == board && !t.Shared.Left
}

// HasLeft reports whether the task is somebody else's now, so that nothing goes on with
// it here by itself.
func (t *Task) HasLeft() bool { return t.Shared != nil && t.Shared.Left }

// SetShared stores what ties a task to the board of a team, and with nil that nothing does.
func (s *Store) SetShared(_ context.Context, id uuid.UUID, to *Shared) error {
	return s.annotate(id, func(t *Task) { t.Shared = to.clone() })
}

// A SharedText is what the board of a team says about a task.
type SharedText struct {
	Title, Prompt, Criteria string
	Project                 string
	Tags, DependsOn         []string
	Files                   []attachment.Source // all that the task is to have
}

// TakeText gives a task the text that it has on the board of its team, whatever its status
// is: the server has the last word on it.
func (s *Store) TakeText(ctx context.Context, id uuid.UUID, text SharedText, from Shared) error {
	return s.mutateWithFiles(ctx, id, text.Files, func(t *Task) error {
		t.Title, t.Prompt, t.Criteria, t.Project = text.Title, text.Prompt, text.Criteria, text.Project
		t.Tags, t.DependsOn = slices.Clone(text.Tags), slices.Clone(text.DependsOn)
		t.Shared = from.clone()
		return nil
	})
}

// TextSeen says that the person has looked at a text that somebody else has changed.
func (s *Store) TextSeen(_ context.Context, id uuid.UUID) error {
	return s.annotate(id, func(t *Task) {
		if t.Shared != nil {
			t.Shared.ChangedBy = ""
		}
	})
}
