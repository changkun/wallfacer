// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package automation

import (
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

// Takes is what a workspace does with the events of a source: with the issues that have a
// label, or with the new errors in production.
//
//ts:export InboxTakes
type Takes string

// The choices. A source for which nobody has chosen is off.
const (
	Off    Takes = "off"
	Ask    Takes = "ask"    // an agent writes a task, and the person decides whether it is created
	Create Takes = "create" // the task is created without the person
)

// IsKnown reports whether this is one of the choices.
func (t Takes) IsKnown() bool { return t == Off || t.Reads() }

// Reads reports whether an agent reads the events.
func (t Takes) Reads() bool { return t == Ask || t == Create }

// SourceID names a source of events.
//
//ts:export InboxSourceID
type SourceID string

// The sources.
const (
	GitHub SourceID = "github"
	Linear SourceID = "linear"
	Errors SourceID = "errors"
)

// A Source is what was chosen for one.
type Source struct {
	Takes Takes  `json:"takes,omitzero"`
	Label string `json:"label,omitzero"` // the issues that have it are events; kept while it is off
	// Since is when the choice for errors was made. Those from before are none.
	Since time.Time `json:"since,omitzero"`
}

// Inbox has the choices of a workspace.
type Inbox struct {
	GitHub Source `json:"github,omitzero"`
	Linear Source `json:"linear,omitzero"`
	Errors Source `json:"errors,omitzero"`
}

// Of returns what was chosen for a source, to read or to change, and nil for one that there is not.
func (i *Inbox) Of(id SourceID) *Source {
	switch id {
	case GitHub:
		return &i.GitHub
	case Linear:
		return &i.Linear
	case Errors:
		return &i.Errors
	}
	return nil
}

// SourceOf returns the source of an event about something.
func SourceOf(about store.About) SourceID {
	if about.Kind == store.AboutError {
		return Errors
	}
	return SourceID(about.KeptIn())
}

const (
	// MostTries is how often an agent reads an event about which it has nothing to say that can
	// be used.
	MostTries = 3
	// Day is the time in which the events are counted that agents read.
	Day = 24 * time.Hour
)

// An Event is an issue or an error that waits until somebody has decided whether it becomes a
// task.
type Event struct {
	About  store.About `json:"about"`
	Prompt string      `json:"prompt"` // all that is known of it, as the prompt of a task
	// Changed is the version of an issue that this is.
	Changed  time.Time `json:"changed,omitzero"`
	At       time.Time `json:"at"`             // since when it waits
	Tries    int       `json:"tries,omitzero"` // of agents that came to nothing
	Proposal *Proposal `json:"proposal,omitzero"`
}

// IsRead reports whether an agent has read the event, or none will any more.
func (e Event) IsRead() bool { return e.Proposal != nil || e.Tries >= MostTries }

// A Proposal is the task that an agent has written for an event.
type Proposal struct {
	Title   string   `json:"title"`
	Text    string   `json:"text"` // Markdown
	Done    []string `json:"done,omitempty"`
	Project string   `json:"project,omitempty"` // its ID
	// Like is an open task with the same subject, and Same reports that it does all of it.
	Like *uuid.UUID `json:"like,omitzero"`
	Same bool       `json:"same,omitzero"`
}

// Events returns those that wait, by [NameOf] what they are about. The caller does not change
// them.
func (b *Book) Events() (map[string]Event, error) {
	p, err := b.kept.View()
	return p.Events, err
}

// Decided returns the names of what needs no decision here any more: a task was created for
// it, or the person has ignored it.
func (b *Book) Decided() (map[string]bool, error) {
	p, err := b.kept.View()
	names := map[string]bool{}
	for name := range p.Taken {
		names[name] = true
	}
	for name := range p.Ignored {
		names[name] = true
	}
	return names, err
}

// Put adds an event, or what has become of it, unless somebody has decided about it meanwhile.
func (b *Book) Put(e Event) error {
	return b.kept.Change(func(p pages) (pages, error) {
		name := NameOf(e.About)
		_, taken := p.Taken[name]
		if _, ignored := p.Ignored[name]; !taken && !ignored {
			p.Events = with(p.Events, name, e)
		}
		return p, nil
	})
}

// Drop takes away the events that gone names, without a decision.
func (b *Book) Drop(gone func(Event) bool) error {
	p, err := b.kept.View()
	if err != nil || !slices.ContainsFunc(slices.Collect(maps.Values(p.Events)), gone) {
		return err
	}
	return b.kept.Change(func(p pages) (pages, error) {
		p.Events = maps.Clone(p.Events)
		maps.DeleteFunc(p.Events, func(_ string, e Event) bool { return gone(e) })
		return p, nil
	})
}

// Take notes that a task was created for this. The event waits no more.
func (b *Book) Take(about store.About, now time.Time) error {
	return b.kept.Change(func(p pages) (pages, error) {
		name := NameOf(about)
		p.Taken, p.Events = with(p.Taken, name, now), without(p.Events, name)
		return p, nil
	})
}

// Ignore notes that the person wants no task for this. The event waits no more, and does not
// come back.
func (b *Book) Ignore(about store.About, now time.Time) error {
	return b.kept.Change(func(p pages) (pages, error) {
		name := NameOf(about)
		p.Ignored, p.Events = with(p.Ignored, name, now), without(p.Events, name)
		return p, nil
	})
}

// Read notes that an agent has read an event, and with what: said gets the event when it still
// waits, and changes it.
func (b *Book) Read(about store.About, now time.Time, said func(*Event)) error {
	return b.kept.Change(func(p pages) (pages, error) {
		lately := slices.DeleteFunc(slices.Clone(p.Read[about.Kind]), func(at time.Time) bool { return now.Sub(at) >= Day })
		p.Read = with(p.Read, about.Kind, append(lately, now))
		if e, waits := p.Events[NameOf(about)]; waits {
			said(&e)
			p.Events = with(p.Events, NameOf(about), e)
		}
		return p, nil
	})
}

// ReadSince returns how many events of a kind agents have read after a time, which is
// no longer ago than a [Day].
func (b *Book) ReadSince(kind store.AboutKind, since time.Time) (int, error) {
	p, err := b.kept.View()
	n := 0
	for _, at := range p.Read[kind] {
		if at.After(since) {
			n++
		}
	}
	return n, err
}
