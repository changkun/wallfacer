// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"time"

	"latere.ai/x/wallfacer/internal/github"
)

// A pull request can merge itself: its host does it when the rules of the
// repository are met. Where a repository has no such rules, the host would do it at
// once, also when a check has failed, so what a person would look at is looked at
// here.

// noChecks is after which time a commit has no checks when the host knows of none.
// Right after a push they are not there yet.
const noChecks = 5 * time.Minute

// MergeItself returns the way in which a pull request gets into its branch without
// a person, or "" while something is missing.
func (s Source) MergeItself(p github.Pull) github.MergeWay {
	way := s.Known.State.Rules.WayToMerge(p)
	if way == github.MergeWhenReady && !isRefused(p) {
		return way // the host waits for the rest
	}
	if way == "" || !p.Ready || isRefused(p) || p.Checks.Running > 0 {
		return ""
	}
	if p.Checks.State == "" && time.Since(p.UpdatedAt) < noChecks {
		return ""
	}
	return way
}

// isRefused reports whether a check or a person says no.
func isRefused(p github.Pull) bool {
	return p.Checks.Failed > 0 || p.Review == github.ReviewChanges
}

// ToUpdate returns the first of the pull requests that need the newest commit of
// their branch before they merge themselves. It returns none while another one is
// about to be merged: that would put them behind again, and the checks of all would
// have run for nothing. A merge queue does this itself.
func (s Source) ToUpdate(pulls []github.Pull) (github.Pull, bool) {
	if s.Known.State.Rules.Queue {
		return github.Pull{}, false
	}
	var next *github.Pull
	for _, p := range pulls {
		switch {
		case p.State != github.PullOpen, p.Draft, p.Conflict, isRefused(p):
		case !p.Behind && (p.Ready || p.Checks.Running > 0):
			return github.Pull{}, false
		case p.Behind && next == nil:
			next = &p
		}
	}
	if next == nil {
		return github.Pull{}, false
	}
	return *next, true
}
