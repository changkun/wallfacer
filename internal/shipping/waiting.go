// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"fmt"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/production"
)

// Waiting is what of one repository goes no further without the person. Each part is as the
// [Page] has it.
type Waiting struct {
	Failure     *FailureNote
	Release     *FailedRelease
	Deployments []Deployed
	Changes     []WaitingChange
}

// A WaitingChange is a change that waits, with why, and when something happened to it last.
type WaitingChange struct {
	Coming
	Why string
	At  time.Time
}

// WaitingIn returns what waits for the person in one repository.
func WaitingIn(s Source, work []Work) Waiting {
	mine := inFolder(work, s.Folder)
	w := Waiting{Release: s.failedRelease()}
	if f := failureNote(s, mine); f != nil && f.Waits {
		w.Failure = f
	}
	for _, d := range deployed(s.Known.State.Deployments) {
		if d.Waits {
			w.Deployments = append(w.Deployments, d)
		}
	}
	page := Page{}
	page.coming(s, mine)
	for _, c := range slices.Concat(page.Coming, page.Others) {
		if !c.Waits {
			continue
		}
		at := slices.IndexFunc(s.Known.State.Pulls, func(p github.Pull) bool { return p.Number == c.Pull.Number })
		w.Changes = append(w.Changes, WaitingChange{Coming: c, Why: c.Pull.why(s.Branch), At: s.Known.State.Pulls[at].UpdatedAt})
	}
	return w
}

// why says in a few words what a pull request waits for that waits for the person.
func (p *Pull) why(branch string) string {
	switch {
	case p.WaitsForMe:
		return "Waiting for your review"
	case p.Conflict:
		return "Conflicts with " + branch
	case p.Checks.Failed > 0:
		return "Its checks failed"
	case p.Review == github.ReviewChanges:
		return "Changes requested"
	case p.Tell:
		return "It has a new review"
	case p.Merge == github.MergeNow:
		return "Ready to merge"
	}
	return "Behind " + branch
}

// WaitingErrors returns the errors in production that wait for the person, without what can be
// the reason of them, which is looked up in the code.
func WaitingErrors(states []production.State, sources []Source, work []Work, now time.Time) []ErrorNote {
	if !slices.ContainsFunc(states, func(s production.State) bool { return len(s.Faults) > 0 }) {
		return nil
	}
	repositories := repositoriesNow(sources, work)
	repairs := repairsIn(repositories, work)
	var waiting []ErrorNote
	for _, state := range states {
		for _, f := range state.Faults {
			if note := noteOf(state.Source, f, repositories, repairs, now); note.Waits {
				waiting = append(waiting, note)
			}
		}
	}
	return waiting
}

// WaitsSince returns since when an error waits: since it began, or since the repair that did not
// help was released.
func (n ErrorNote) WaitsSince() time.Time {
	if n.Repair != nil && n.Repair.At != nil {
		return *n.Repair.At
	}
	return n.Fault.First
}

// Why says why an error waits.
func (n ErrorNote) Why() string {
	switch {
	case n.Repair == nil:
		return "New error in production"
	case n.Repair.Tag == "":
		return "Back after the fix"
	}
	return fmt.Sprintf("Back after the fix in %s", n.Repair.Tag)
}
