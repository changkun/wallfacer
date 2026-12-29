// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notes

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/prompts"
)

// ErrNoEvent is a note without an event, for which nothing can be prepared.
var ErrNoEvent = errors.New("the note is about no event")

// A Brief is a page about what matters for an event, and how far the agent is that
// writes it. It is no part of the text of the note: an agent wrote it before anybody
// had said anything.
//
//ts:export NoteBrief
type Brief struct {
	State   WriteUpState `json:"state"`
	Problem ask.Problem  `json:"problem,omitempty"` // why it failed
	Since   time.Time    `json:"since,omitzero"`    // when it began, or ended
	Text    string       `json:"text,omitempty"`    // Markdown; an older one stays until there is a new one
	From    []Reference  `json:"from,omitempty"`    // the notes that it was made from
}

// A Reference names a note as it was called then. It may have been deleted since.
//
//ts:export NoteReference
type Reference struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
}

// Work is what a workspace knows about its tasks. What it returns is for an agent to
// read.
type Work interface {
	Became(taskID string) string     // what has come of a task, or "" when it is gone
	Landed(since time.Time) []string // what has landed since, the latest first
	Open() []string                  // the tasks that are at work or wait for a person
}

const (
	// mostEarlier is how many notes of the same series count for a brief, and how many
	// others that somebody of the event took part in.
	mostEarlier = 3
	// earlierFor is how old those others are at most.
	earlierFor = 90 * 24 * time.Hour
	// longestEarlier is how many words of a note are read for a brief.
	longestEarlier = 1500
	// landedBefore is from when on it counts what has landed, for an event of which
	// there is no earlier note.
	landedBefore = 7 * 24 * time.Hour
	// longestBrief is where a brief is cut. The agent is asked for a page.
	longestBrief = 6000
)

// BeginBrief says in a note that its brief is being written from now on.
// [Folder.WriteBrief] has to follow. A brief that is there already is written again,
// because more has happened since.
func (f Folder) BeginBrief(id string) (Note, error) {
	return f.change(id, func(n *Note) error {
		switch {
		case n.Event == nil:
			return ErrNoEvent
		case n.Brief.State == Writing:
			return ErrWriting
		}
		n.Brief.State, n.Brief.Problem, n.Brief.Since = Writing, "", time.Now()
		return nil
	})
}

// WriteBrief has an agent write the brief of a note after [Folder.BeginBrief], from the
// notes that came before and from what became of them.
//
// When it fails, the note says why, and the error is for the log.
func (f Folder) WriteBrief(ctx context.Context, id string, agent ask.Agent, work Work) (Note, error) {
	n, err := f.Read(id)
	if err != nil {
		return n, err
	}
	brief := n.Brief // It stays when no new one can be written.
	text, from, err := f.brief(ctx, n, agent, work)
	if err != nil {
		brief.State, brief.Problem = Failed, ask.ProblemOf(err)
	} else {
		brief = Brief{State: Written, Text: text, From: from}
	}
	brief.Since = time.Now()
	after, saveErr := f.change(id, func(n *Note) error { n.Brief = brief; return nil })
	return after, errors.Join(err, saveErr)
}

func (f Folder) brief(ctx context.Context, n Note, agent ask.Agent, work Work) (text string, from []Reference, err error) {
	changing.Lock()
	all, err := f.all()
	changing.Unlock()
	if err != nil {
		return "", nil, err
	}
	_, typed := n.parts()
	d := prompts.BriefData{Mark: ask.Mark(), Event: eventText(n.Event), Typed: typed, Open: work.Open()}
	since := n.Event.Start.Add(-landedBefore)
	for i, e := range earlier(n, all) {
		if i == 0 {
			since = e.At
		}
		d.Notes = append(d.Notes, earlierText(e, work))
		from = append(from, Reference{ID: e.ID, Title: e.Name, At: e.At})
	}
	d.Landed = work.Landed(since)
	answer, err := agent(ctx, prompts.Default.Brief(d))
	if err != nil {
		return "", nil, err
	}
	if text = unfenced(answer); text == "" {
		return "", nil, ask.ErrForm
	}
	return sanitize.Truncate(text, longestBrief), from, nil
}

// earlier returns the notes that can matter for the event of n: those of its series, and
// then others that somebody of the event took part in, the latest first.
func earlier(n Note, all []Note) []Note {
	var series, met []Note
	for _, e := range all {
		if e.ID == n.ID || !e.At.Before(n.At) || e.Text == "" {
			continue
		}
		switch {
		case sameSeries(n, e):
			series = append(series, e)
		case n.At.Sub(e.At) < earlierFor && haveMet(*n.Event, e):
			met = append(met, e)
		}
	}
	return slices.Concat(series[:min(len(series), mostEarlier)], met[:min(len(met), mostEarlier)])
}

// sameSeries reports whether two notes are of one series. Whoever puts each meeting into
// the calendar by itself gives them the same title.
func sameSeries(a, b Note) bool {
	if b.Event != nil && a.Event.Calendar == b.Event.Calendar && a.Event.UID == b.Event.UID {
		return true
	}
	title := letters(a.Event.Title)
	return title != "" && (title == letters(b.Title) || b.Event != nil && title == letters(b.Event.Title))
}

// haveMet reports whether somebody of an event took part in a note. The person whose
// calendar it is took part in all of them and does not count. When the calendar does not
// say who that is, it takes two.
func haveMet(e calendar.Event, n Note) bool {
	enough := 2
	if slices.ContainsFunc(e.People, func(p calendar.Person) bool { return p.Me }) {
		enough = 1
	}
	for _, p := range e.People {
		if !p.Me && p.Answer != calendar.Declined && slices.ContainsFunc(n.People, func(name string) bool {
			return strings.EqualFold(name, cmp.Or(p.Name, p.Email))
		}) {
			enough--
		}
	}
	return enough <= 0
}

// earlierText is a note as an agent reads it for a brief, with what became of the things
// that were to be done.
func earlierText(n Note, work Work) string {
	var b strings.Builder
	b.WriteString("“" + oneLine(n.Name) + "”, " + n.At.Format("Monday, 2 January 2006") + "\n\n")
	b.WriteString(partsOf(n.Text, longestEarlier)[0])
	for i, p := range n.Proposals {
		if i == 0 {
			b.WriteString("\n\nWhat was to be done, and what became of it:\n")
		}
		b.WriteString("\n- " + oneLine(p.Title))
		if p.For != "" {
			b.WriteString(" (for " + oneLine(p.For) + ")")
		}
		b.WriteString(": " + becameOf(p, work))
	}
	return b.String()
}

func becameOf(p Proposal, work Work) string {
	switch {
	case p.Task != "":
		return cmp.Or(work.Became(p.Task), "it was a task, which was deleted")
	case p.Spec != nil:
		return "the spec “" + oneLine(p.Spec.Title) + "” was written for it"
	case p.Dismissed:
		return "it was decided not to do it"
	case p.Same != nil && p.Same.Kind == KindTask:
		return cmp.Or(work.Became(p.Same.ID), "nobody has decided about it")
	}
	return "nobody has decided about it"
}

// unfenced takes the code fence off an answer that was put into one.
func unfenced(answer string) string {
	answer = strings.TrimSpace(answer)
	inner, ok := strings.CutPrefix(answer, "```")
	if !ok {
		return answer
	}
	_, inner, _ = strings.Cut(inner, "\n")
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(inner), "```"))
}
