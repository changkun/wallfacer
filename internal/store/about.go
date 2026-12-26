// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

// AboutKind is what sort of thing a task is for.
//
//ts:export TaskAboutKind
type AboutKind string

// AboutError is something that is wrong in production, see internal/production.
const AboutError AboutKind = "error"

// About names something outside of this computer that a task is for, so that what becomes
// of the task can be shown where the thing is.
//
//ts:export TaskAbout
type About struct {
	Kind AboutKind `json:"kind"`
	// Source and ID name it: the source in production and the error there.
	Source string `json:"source"`
	ID     string `json:"id"`
	// Title and URL are how it was called when the task was made, and its page, which can be
	// empty.
	Title string `json:"title"`
	URL   string `json:"url"`
}
