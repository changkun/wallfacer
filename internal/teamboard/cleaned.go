// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package teamboard

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// What people can write at most, in letters.
const (
	LongestTitle   = 200
	LongestText    = 50_000
	LongestMessage = 2_000
	LongestTag     = 50

	mostTags  = 20
	mostNeeds = 50
	mostPulls = 20
)

// Cleaned returns a text as a server keeps it, and false for one that it does not take. The
// computers ask it, too, to find out whether theirs is another one.
func (w Text) Cleaned() (Text, bool) {
	w.Title, w.Text, w.Criteria = strings.Join(strings.Fields(w.Title), " "), strings.TrimSpace(w.Text), strings.TrimSpace(w.Criteria)
	tags := []string{}
	for _, tag := range w.Tags {
		if tag = strings.TrimSpace(tag); tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	w.Tags = tags
	needs := append([]string{}, w.Needs...)
	slices.Sort(needs)
	w.Needs = slices.Compact(needs)
	return w, w.Text != "" &&
		utf8.RuneCountInString(w.Title) <= LongestTitle &&
		utf8.RuneCountInString(w.Text) <= LongestText &&
		utf8.RuneCountInString(w.Criteria) <= LongestText &&
		len(w.Tags) <= mostTags && len(w.Needs) <= mostNeeds &&
		!slices.ContainsFunc(w.Tags, func(tag string) bool { return utf8.RuneCountInString(tag) > LongestTag })
}

// Equal reports whether two texts say the same.
func (w Text) Equal(o Text) bool {
	return w.Title == o.Title && w.Text == o.Text && w.Criteria == o.Criteria && slices.Equal(w.Tags, o.Tags) && slices.Equal(w.Needs, o.Needs)
}

var statuses = []string{Backlog, InProgress, Waiting, Committing, Done, Failed, Cancelled}

// Cleaned returns how a task stands as others can be shown it, and false for a status that
// there is not. A computer is somebody's own program, so an address could be a script.
func (s Standing) Cleaned() (Standing, bool) {
	pulls := slices.DeleteFunc(slices.Clone(s.Pulls), func(address string) bool { return !strings.HasPrefix(address, "https://") })
	s.Pulls = append([]string{}, pulls[:min(len(pulls), mostPulls)]...)
	s.Since = s.Since.UTC().Truncate(time.Microsecond) // which is what a database keeps
	return s, slices.Contains(statuses, s.Status)
}

// Equal reports whether two tasks stand the same.
func (s Standing) Equal(o Standing) bool {
	return s.Status == o.Status && s.Since.Equal(o.Since) && s.NeedsPerson == o.NeedsPerson && slices.Equal(s.Pulls, o.Pulls)
}

// IsOver reports whether nothing more is to be done.
func (s Standing) IsOver() bool { return s.Status == Done || s.Status == Cancelled }

var (
	branchForm = regexp.MustCompile(`^[\pL\pN_][\pL\pN_./+@#-]*$`)
	commitForm = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

// IsSound reports whether git can be told of this work. Whoever gives a task back writes it,
// and it is part of the commands with which the computer of the next owner asks a remote.
func (w Work) IsSound() bool {
	return w.Repository != "" && isBranch(w.Branch) && isBranch(w.Target) && commitForm.MatchString(w.Commit) &&
		(w.Pull == nil || w.Pull.ID != "" && w.Pull.Number > 0 && strings.HasPrefix(w.Pull.URL, "https://"))
}

// isBranch is stricter than git, which takes names that nobody gives a branch.
func isBranch(name string) bool {
	return len(name) <= 250 && branchForm.MatchString(name) && !strings.Contains(name, "..") && !strings.Contains(name, "@{")
}
