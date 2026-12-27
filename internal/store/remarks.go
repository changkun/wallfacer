// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

// A Remark is what people say to each other about a task: a member of the organization
// that sees it, or the person whose task it is. The agent is not told of it.
//
//ts:export
type Remark struct {
	ID uuid.UUID `json:"id"`
	// Person is the ID of the member at their server, and Name what they were called
	// then. Both are empty for the person whose task it is.
	Person string    `json:"person,omitempty"`
	Name   string    `json:"name,omitempty"`
	Text   string    `json:"text"`
	Sent   time.Time `json:"sent"`
	// Unread is set until the person whose task it is has seen it.
	Unread bool `json:"unread,omitzero"`
}

// mostRemarks is how many a task keeps, the latest.
const mostRemarks = 50

// AddRemark puts a remark on a task, which a remark that has come before does not do
// again. Without a time it was sent now. Who answers has read what was there.
func (s *Store) AddRemark(_ context.Context, id uuid.UUID, r Remark) error {
	return s.annotate(id, func(t *Task) {
		if slices.ContainsFunc(t.Remarks, func(has Remark) bool { return has.ID == r.ID }) {
			return
		}
		if r.Sent.IsZero() {
			r.Sent = time.Now()
		}
		r.Unread = r.Person != ""
		if !r.Unread {
			t.readRemarks()
		}
		t.Remarks = append(t.Remarks, r)
		t.Remarks = t.Remarks[max(0, len(t.Remarks)-mostRemarks):]
	})
}

// RemarksRead says that the person whose task it is has seen what others said about it.
func (s *Store) RemarksRead(_ context.Context, id uuid.UUID) error {
	return s.annotate(id, (*Task).readRemarks)
}

func (t *Task) readRemarks() {
	for i := range t.Remarks {
		t.Remarks[i].Unread = false
	}
}

// UnreadRemark returns the latest remark that the person has not seen, or nil.
func (t *Task) UnreadRemark() *Remark {
	for i := range slices.Backward(t.Remarks) {
		if t.Remarks[i].Unread {
			return &t.Remarks[i]
		}
	}
	return nil
}
