// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"errors"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/release"
)

// A ReleaseDraft is what a release of a commit begins with. A person can change it, and a
// release without one is made with it.
//
//ts:export
type ReleaseDraft struct {
	// Version is empty before the first release, because nothing says yet how one looks here.
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

// ErrNotWaiting is returned for a commit that does not wait for a release of its branch.
var ErrNotWaiting = errors.New("the commit does not wait for a release")

// Draft returns what a release of a commit begins with. The commit is one of [Change.CameWith].
func (s Source) Draft(commit string, work []Work) (ReleaseDraft, error) {
	waiting, _ := s.changes(work)
	came := releasedWith(waiting, commit)
	if len(came) == 0 {
		return ReleaseDraft{}, ErrNotWaiting
	}
	return s.draft(came), nil
}

func (s Source) draft(came []Change) ReleaseDraft {
	return ReleaseDraft{Version: s.versionAfter(came), Notes: notesOf(came)}
}

// releasedWith returns what of the changes, of all with the newest first, a release of a commit has:
// what came with it, and all before that.
func releasedWith(waiting []Change, commit string) []Change {
	at := slices.IndexFunc(waiting, func(c Change) bool { return c.CameWith == commit })
	if at < 0 {
		return nil
	}
	return waiting[at:]
}

// versionAfter returns the version that follows the newest one by what came since.
func (s Source) versionAfter(came []Change) string {
	newest, known := release.ParseVersion(s.newestTag())
	if !known {
		return ""
	}
	breaks := slices.ContainsFunc(came, func(c Change) bool { return c.Breaking })
	isNew := slices.ContainsFunc(came, func(c Change) bool { return release.IsFeature(c.Kind) })
	return newest.After(breaks, isNew).String()
}

// notesOf returns a line for each piece of work, the newest first. What no task has made and is
// of no matter for the users by its kind stays out, unless there is nothing else.
func notesOf(came []Change) string {
	told := slices.DeleteFunc(slices.Clone(came), func(c Change) bool {
		return c.Task == nil && len(c.Entries) == 0 && !c.Breaking && release.IsHousekeeping(c.Kind)
	})
	if len(told) == 0 {
		told = came
	}
	var lines []string
	for _, c := range told {
		if line := "- " + c.Title; !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
