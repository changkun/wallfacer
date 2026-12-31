// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package issues

import (
	"slices"
	"time"
)

// Asked is an issue with a label that asks for a task.
//
// Everybody can write in the issues of a public repository, so an issue alone asks for nothing.
// Whoever may decide what is done there does, by the label, and they have read what was there at
// that moment.
type Asked struct {
	Text
	// At is when the label was set last, and Decides whether whoever did may decide it.
	At      time.Time
	Decides bool
	// ChangedAt is when an outsider has changed the title or the text last. It is zero when
	// nobody has.
	ChangedAt time.Time
}

// Vouched returns what whoever set the label stands for: the issue, unless an outsider has
// changed it since, and the comments without those that outsiders have written or changed since.
// ok is false when nobody stands for it.
func (a Asked) Vouched() (text Text, ok bool) {
	if !a.Decides || a.ChangedAt.After(a.At) {
		return Text{}, false
	}
	text = a.Text
	since := func(p Post) bool { return p.Outsider && p.At.After(a.At) }
	text.Posts = slices.Concat(a.Posts[:1], slices.DeleteFunc(slices.Clone(a.Posts[1:]), since))
	return text, true
}

// MostListed is how many issues a [Tracker] names at once. When there are more, those that have
// changed last are in the list.
const MostListed = 100
