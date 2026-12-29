// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// DueRelease returns the commit and the version of the release that is to be made now without a
// person, or empty strings when none is. The time of the last one is that of the newest tag. So
// a computer that slept for a week makes one release, and one that a person has made counts.
//
// How the first version looks is for a person to choose. A branch that fails has nothing for
// its users, also when an older commit has passed, and neither has one of which the host does
// not say whether it does.
func (s Source) DueRelease(by shipchoice.Alone, work []Work, now time.Time) (commit, version string) {
	if !s.Tags || s.Unread || s.ByOwners != "" || s.Known.Err != nil || len(s.History.Releases) == 0 || len(s.History.Next) == 0 {
		return "", ""
	}
	if _, fails := Failing(s.Known.State.Commits); fails || !by.IsDue(s.History.Releases[0].At, now) {
		return "", ""
	}
	commit = releasable(s, s.changes(work))
	isNew := func(c release.Commit) bool { return c.At.After(by.Since) }
	if commit == "" || by.Rhythm == shipchoice.RhythmMerge && !slices.ContainsFunc(s.waitingUpTo(commit), isNew) {
		return "", ""
	}
	return commit, s.History.Next[0]
}

// changes returns what waits for a release, the newest first.
func (s Source) changes(work []Work) []Change {
	mine := inFolder(work, s.Folder)
	came, _ := record.Changes(s.History.Waiting, s.History.WaitingTotal <= len(s.History.Waiting), landings(mine))
	return named(came, mine, s.Known.State.Commits)
}

// waitingUpTo returns what a release of a commit has: it, and all below it that waits.
func (s Source) waitingUpTo(commit string) []release.Commit {
	at := slices.IndexFunc(s.History.Waiting, func(c release.Commit) bool { return c.Hash == commit })
	return s.History.Waiting[max(at, 0):]
}

// IsNewest reports whether nothing came onto the branch after a commit.
func (s Source) IsNewest(commit string) bool {
	return len(s.History.Waiting) > 0 && s.History.Waiting[0].Hash == commit
}

// HasReleased reports whether a version is among the newest releases.
func (s Source) HasReleased(version string) bool {
	return slices.ContainsFunc(s.History.Releases, func(r release.Release) bool { return r.Tag == version })
}

// failedRelease is Failed until a person has made up for it. A version that is here and was not
// pushed is no release for anybody.
func (s Source) failedRelease() *FailedRelease {
	f := s.Failed
	if f == nil || !slices.ContainsFunc(s.History.Waiting, func(c release.Commit) bool { return c.Hash == f.Commit }) && s.newestTag() != f.Version {
		return nil
	}
	return f
}

// Notes returns the text of a release of a commit that nobody has written one for: a line for
// each piece of work, the newest first. The dialog of the console begins with the same
// (frontend/src/shipping/release.ts).
func (s Source) Notes(commit string, work []Work) string {
	in := s.changes(work)
	in = in[max(slices.IndexFunc(in, func(c Change) bool { return c.CameWith == commit }), 0):]
	var lines []string
	for _, c := range in {
		if line := "- " + c.Title; !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
