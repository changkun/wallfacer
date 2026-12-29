// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import "time"

// EventOrigin names the event of the schedule at which a task was started, as the event was
// then. One that is moved starts a task again, so the start is a part of the name.
//
//ts:export EventOrigin
type EventOrigin struct {
	Calendar string    `json:"calendar"`
	UID      string    `json:"uid"`
	Start    time.Time `json:"start"`
	AllDay   bool      `json:"all_day,omitzero"`
	Title    string    `json:"title"` // empty when it has none, or when it is private
}
