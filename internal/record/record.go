// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package record keeps in the commits of a repository who accepted a change, and what had
// looked at it before.
//
// A record is a group of lines in a commit message that begins with the name of a task:
//
//	Task: 5b1c9a52 Report of the month
//	Accepted-by: Anna Berg
//	Tested: `make check`
//	Reviewed: by 3 agents, 2 of 3 passed
//
// Only what follows such a line is one, so a message that a person wrote can have a line
// that begins with "Tested:" as well.
package record

import (
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Automation stands in the place of a name when no person has accepted the work.
const Automation = "automation"

// An Entry is what is kept of one landing of a task. What nobody did is empty.
//
//ts:export RecordEntry
type Entry struct {
	Task     string   `json:"task"` // the first part of its ID
	Title    string   `json:"title"`
	By       string   `json:"by"` // the name that git has for the person, or Automation; empty when it is not said
	Tested   string   `json:"tested"`
	Reviewed string   `json:"reviewed"`
	LookedAt string   `json:"looked_at"` // the files that the person has looked at, because a rule asks for it
	Except   []string `json:"except"`    // the rules that did not count for it, each with the reason
}

// For returns the entry of a task that says nothing yet but which one it is.
func For(id uuid.UUID, title string) Entry {
	short, _, _ := strings.Cut(id.String(), "-")
	return Entry{Task: short, Title: title}
}

// The words that the lines begin with.
const (
	task     = "Task"
	accepted = "Accepted-by"
	tested   = "Tested"
	reviewed = "Reviewed"
	lookedAt = "Looked-at"
	except   = "Exception"
)

// String returns the lines of a record.
func (e Entry) String() string {
	lines := []string{line(task, e.Task+" "+e.Title)}
	for _, l := range []struct{ word, says string }{{accepted, e.By}, {tested, e.Tested}, {reviewed, e.Reviewed}, {lookedAt, e.LookedAt}} {
		if l.says != "" {
			lines = append(lines, line(l.word, l.says))
		}
	}
	for _, x := range e.Except {
		lines = append(lines, line(except, x))
	}
	return strings.Join(lines, "\n")
}

// line writes one, whatever breaks what it says has.
func line(word, says string) string { return word + ": " + strings.Join(strings.Fields(says), " ") }

// OfTask returns the entry with nothing but its task, for the commits of a landing before
// the last one.
func (e Entry) OfTask() Entry { return Entry{Task: e.Task, Title: e.Title} }

var (
	begins = regexp.MustCompile(`^` + task + `: ([0-9a-f]{8})(?: (.*))?$`)
	says   = regexp.MustCompile(`^(` + strings.Join([]string{accepted, tested, reviewed, lookedAt, except}, "|") + `): (.*)$`)
	// Any other line of this form is not part of a record, such as Co-Authored-By.
	other = regexp.MustCompile(`^[A-Za-z][A-Za-z-]*: `)
)

// Without returns a message without the records in it.
func Without(message string) string {
	var kept []string
	last := 0
	lines := strings.Split(message, "\n")
	for _, g := range groups(lines) {
		kept = append(kept, lines[last:g.from]...)
		// What stood around it is one paragraph after the other again.
		for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
			kept = kept[:len(kept)-1]
		}
		last = g.to
	}
	if last == 0 {
		return message
	}
	return strings.TrimSpace(strings.Join(append(kept, lines[last:]...), "\n"))
}

// In returns the records in a message, in their order. A host that joins several commits
// into one leaves one for each of them.
func In(message string) []Entry {
	var found []Entry
	for _, g := range groups(strings.Split(message, "\n")) {
		found = append(found, g.entry)
	}
	return found
}

// A group is the record in the lines from one up to another.
type group struct {
	from, to int
	entry    Entry
}

func groups(lines []string) (found []group) {
	for at := 0; at < len(lines); at++ {
		first := begins.FindStringSubmatch(strings.TrimRight(lines[at], " \r"))
		if first == nil {
			continue
		}
		g := group{from: at, entry: Entry{Task: first[1], Title: first[2], Except: []string{}}}
		on := &g.entry.Title
		for at++; at < len(lines); at++ {
			text := strings.TrimSpace(lines[at])
			if text == "" {
				break
			}
			if l := says.FindStringSubmatch(text); l != nil {
				on = g.entry.place(l[1])
				*on = l[2]
			} else if other.MatchString(text) {
				break
			} else {
				*on = strings.TrimSpace(*on + " " + text) // a host has broken a long line
			}
		}
		g.to = at
		found = append(found, g)
		at-- // the line that has ended it can begin the next one
	}
	return found
}

// place returns where what a word says belongs.
func (e *Entry) place(word string) *string {
	switch word {
	case accepted:
		return &e.By
	case tested:
		return &e.Tested
	case reviewed:
		return &e.Reviewed
	case lookedAt:
		return &e.LookedAt
	default:
		e.Except = append(e.Except, "")
		return &e.Except[len(e.Except)-1]
	}
}

// together has one entry for each task, in the order in which they are first. The one that
// says who accepted the work counts, and what did not count for any of them stays.
func together(entries []Entry) []Entry {
	joined := []Entry{}
	for _, e := range entries {
		i := slices.IndexFunc(joined, func(j Entry) bool { return j.Task == e.Task })
		if i < 0 {
			joined = append(joined, e)
			continue
		}
		have := &joined[i]
		all := slices.Compact(slices.Concat(have.Except, e.Except))
		if have.By == "" {
			*have = e
		}
		have.Except = all
	}
	return joined
}
