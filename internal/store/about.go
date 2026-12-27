// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"cmp"
	"context"
	"time"

	"github.com/google/uuid"
)

// AboutKind is what sort of thing a task is for.
//
//ts:export TaskAboutKind
type AboutKind string

const (
	// AboutError is something that is wrong in production, see internal/production.
	AboutError AboutKind = "error"
	// AboutIssue is an issue of a tracker, see internal/issues.
	AboutIssue AboutKind = "issue"
)

// Tracker is a place where people keep what there is to do.
//
//ts:export IssueTracker
type Tracker string

const (
	// TrackerGitHub has issues in repositories.
	TrackerGitHub Tracker = "github"
	// TrackerLinear has issues in teams.
	TrackerLinear Tracker = "linear"
)

// ReadsCommits reports whether the tracker closes an issue by itself once a commit that says
// so is on the default branch.
func (t Tracker) ReadsCommits() bool { return t == TrackerGitHub }

// About names something outside of this computer that a task is for, so that what becomes
// of the task can be shown where the thing is.
//
//ts:export TaskAbout
type About struct {
	Kind AboutKind `json:"kind"`
	// Tracker is the one that has the issue. An issue without one is on GitHub, because
	// there was no other. See KeptIn.
	Tracker Tracker `json:"tracker,omitzero"`
	// Source and ID name it: the source in production and the error there, or where the
	// issue is listed and what people call it there. That is the repository, as
	// "owner/name", and the number on GitHub, and the key of the team and a name such as
	// ENG-123 in Linear.
	Source string `json:"source"`
	ID     string `json:"id"`
	// Title and URL are how it was called when the task was made, and its page, which can be
	// empty.
	Title string `json:"title"`
	URL   string `json:"url"`
	// Closes reports that the issue is resolved when the work gets onto the default branch.
	Closes bool `json:"closes,omitzero"`
}

// KeptIn returns the tracker that has the issue, and "" for what is none.
func (a *About) KeptIn() Tracker {
	if a == nil || a.Kind != AboutIssue {
		return ""
	}
	return cmp.Or(a.Tracker, TrackerGitHub)
}

// IssueOutcome is what became of an issue that Wallfacer had to close itself. One whose
// tracker reads the commits has none.
//
//ts:export
type IssueOutcome struct {
	At time.Time `json:"at"`
	// Problem is why the issue stays open, as a sentence for the person, and empty when it is
	// closed.
	Problem string `json:"problem,omitzero"`
}

// LeavesIssueOpen reports whether the work of a task has landed and Wallfacer has still to
// close its issue.
func (t *Task) LeavesIssueOpen() bool {
	kept := t.About.KeptIn()
	return kept != "" && !kept.ReadsCommits() && t.About.Closes && t.Status == TaskStatusDone && len(t.Merges) > 0 && t.IssueOutcome == nil
}

// SetIssueOutcome stores what became of the issue of a task after so many landings. A task
// that goes on since then gets none, because its next landing has one of its own.
func (s *Store) SetIssueOutcome(_ context.Context, id uuid.UUID, landings int, o IssueOutcome) error {
	return s.mutateTask(id, func(t *Task) error {
		if t.LeavesIssueOpen() && len(t.Merges) == landings {
			t.IssueOutcome = &o
		}
		return nil
	})
}
