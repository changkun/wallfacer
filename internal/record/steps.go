// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package record

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/release"
)

// A Landing is the commits of one piece of work: those after Base, up to Tip.
type Landing struct{ Base, Tip string }

// Changes returns what commits have brought onto a branch, the newest first. The list is one of
// [release.Log] that begins with a commit of the branch, and whole when that is all there is.
// If it is not, next is the commit of the branch that the rest begins with.
func Changes(list []release.Commit, whole bool, landings []Landing) (changes []Change, next string) {
	steps := stepsOf(list, landings)
	switch n := len(steps); {
	case whole || n == 0:
	case n == 1: // more commits than were read
		next = steps[0].before()
	default: // the last one can have commits that were not read
		next = steps[n-1].commits[0].Hash
		steps = steps[:n-1]
	}
	changes = []Change{}
	for _, s := range steps {
		for _, c := range s.changes() {
			c.CameWith = s.commits[0].Hash
			changes = append(changes, c)
		}
	}
	return changes, next
}

// A step is what came onto a line of commits at once.
type step struct {
	commits []release.Commit // on the line itself, the last one first
	entries []Entry          // of these
	brought []step           // from another line, by a merge
	landing *Landing         // the one that it is, when that is known here
}

// before is the commit of the line that the step follows on, or "" for the first one.
func (s step) before() string {
	if first := s.commits[len(s.commits)-1]; len(first.Parents) > 0 {
		return first.Parents[0]
	}
	return ""
}

// goesWith reports whether a step is an earlier part of the landing that ended with last: it
// is in that landing, or it names the same task and leaves the rest to that.
func (s step) goesWith(last step) bool {
	if last.landing != nil && last.landing.Base != "" {
		return s.commits[0].Hash != last.landing.Base
	}
	return len(s.commits[0].Parents) < 2 && len(s.entries) == 1 && s.entries[0].By == "" &&
		len(last.commits[0].Parents) < 2 && len(last.entries) == len(last.commits) && last.entries[0].Task == s.entries[0].Task
}

// stepsOf divides commits into the steps of the line that the first one ends, the newest
// first.
func stepsOf(list []release.Commit, landings []Landing) []step {
	if len(list) == 0 {
		return nil
	}
	h := history{at: map[string]release.Commit{}, landings: landings}
	for _, c := range list {
		h.at[c.Hash] = c
	}
	return h.line(list[0].Hash)
}

// history has the commits that belong to no step yet.
type history struct {
	at       map[string]release.Commit
	landings []Landing
}

// line takes the commits out that go back from tip by first parents, with what merges have
// brought onto them. It begins with the oldest one: what a merge has brought is what the line
// did not have before.
func (h history) line(tip string) []step {
	var line []step
	for c, found := h.at[tip]; found; c, found = h.at[firstOf(c.Parents)] {
		delete(h.at, c.Hash)
		line = append(line, step{commits: []release.Commit{c}, entries: In(messageOf(c))})
	}
	for i := len(line) - 1; i >= 0; i-- {
		if parents := line[i].commits[0].Parents; len(parents) > 1 {
			for _, other := range parents[1:] {
				line[i].brought = append(line[i].brought, h.line(other)...)
			}
		}
	}
	return h.together(line)
}

func firstOf(parents []string) string {
	if len(parents) == 0 {
		return ""
	}
	return parents[0]
}

// together makes one step of those that are one landing.
func (h history) together(line []step) (steps []step) {
	for _, s := range line {
		if n := len(steps); n > 0 && s.goesWith(steps[n-1]) {
			last := &steps[n-1]
			last.commits = append(last.commits, s.commits...)
			last.entries = append(last.entries, s.entries...)
			last.brought = append(last.brought, s.brought...)
			continue
		}
		if i := slices.IndexFunc(h.landings, func(l Landing) bool { return l.Tip == s.commits[0].Hash }); i >= 0 {
			s.landing = &h.landings[i]
		}
		steps = append(steps, s)
	}
	return steps
}

// all returns the commits of the step, with those that merges have brought.
func (s step) all() []release.Commit {
	list := slices.Clone(s.commits)
	for _, b := range s.brought {
		list = append(list, b.all()...)
	}
	return list
}

var (
	// onlyMerged is what git writes when nobody says what a merge is about.
	onlyMerged   = regexp.MustCompile(`^Merge (branch|branches|remote-tracking branch|remote-tracking branches|tag|commit|commits) '`)
	pullMerged   = regexp.MustCompile(`^Merge pull request #(\d+) from `)
	pullSquashed = regexp.MustCompile(` \(#(\d+)\)$`)
)

// changes returns the step as one change, or what it has brought when it is a merge that says
// nothing of its own.
func (s step) changes() []Change {
	if s.landing != nil || len(s.commits) > 1 || len(s.entries) > 0 || len(s.brought) == 0 || !onlyMerged.MatchString(s.commits[0].Subject) {
		return []Change{s.describe()}
	}
	var list []Change
	for _, b := range s.brought {
		list = append(list, b.changes()...)
	}
	return list
}

// describe returns what a step has brought as one change.
func (s step) describe() Change {
	last, all := s.commits[0], s.all()
	change := Change{Commit: last.Hash, CameWith: last.Hash, Title: last.Subject, Author: last.Author, At: last.At, Commits: len(all), Kind: kindOf(all)}
	for _, c := range all {
		change.Hashes = append(change.Hashes, c.Hash)
	}
	if len(s.commits) == 1 && len(s.brought) > 0 {
		change.Commits-- // a merge is not one of those that it has brought
	}
	if m := pullMerged.FindStringSubmatch(last.Subject); m != nil {
		change.Pull, _ = strconv.Atoi(m[1]) // the expression lets nothing else through
		if named, _, _ := strings.Cut(last.Body, "\n"); named != "" {
			change.Title = named // the first line only says that it was merged
		}
	} else if m := pullSquashed.FindStringSubmatch(last.Subject); m != nil {
		change.Pull, _ = strconv.Atoi(m[1])
		change.Title = strings.TrimSuffix(last.Subject, m[0])
	}
	entries := s.entries
	for _, b := range s.brought {
		for _, c := range b.all() {
			entries = append(entries, In(messageOf(c))...)
		}
	}
	change.Entries = together(entries)
	change.Breaking = slices.ContainsFunc(all, release.Commit.Breaks)
	return change
}

func kindOf(commits []release.Commit) string {
	kind := ""
	for _, c := range commits {
		switch k := release.KindOf(c.Subject); {
		case k == "feat" || k == "feature":
			return k
		case kind == "":
			kind = k
		}
	}
	return kind
}

func messageOf(c release.Commit) string { return c.Subject + "\n\n" + c.Body }
