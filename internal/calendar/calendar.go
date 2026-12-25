// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package calendar knows what is coming: the events of the person's calendars, those
// that they made here, and what should happen at them.
//
// A calendar belongs to the person whose computer this is and not to a workspace.
// Its text was written by others, some of whom the person does not know: an
// invitation is in a calendar as soon as it was sent. So nothing of it is given to
// an agent, except for an event with a [Plan] that asks for it.
package calendar

import (
	"context"
	"time"
)

// A Source is something that events are read from.
type Source interface {
	// Calendars returns the calendars of the source.
	Calendars(ctx context.Context) ([]Calendar, error)
	// Events returns the events of one of its calendars that take place between
	// from and to, those that began earlier or end later too. Each occurrence of a
	// series is an event of its own. They are in the order in which they begin.
	Events(ctx context.Context, calendar string, from, to time.Time) ([]Event, error)
}

// A Writer is a [Source] whose events can be changed: those that the person organizes
// and that invite nobody, so that nobody gets a mail for it. It asks for the event as it
// is now before it changes it, and answers with [ErrFixed] when that is not such a one,
// and with [ErrNoSuchEntry] when there is none any more.
//
// A calendar and an event have the IDs that the source gave them. A request that can have
// been carried out although nothing says so ends with [ErrUnknown] and is not repeated.
type Writer interface {
	Source
	// Load returns an event as it can be changed. With series it is the whole series to
	// which the event belongs.
	Load(ctx context.Context, calendar, id string, series bool) (Entry, error)
	// Add puts a new event into a calendar, and returns it with the UID that it has
	// there. Where a service lets others choose the ID of an event, it is the one of e, so
	// that a second try does not make a second event.
	Add(ctx context.Context, calendar string, e Entry) (Entry, error)
	// Change makes the event with the ID of e what e says, and returns it as it was and as
	// it is then, which can be under another UID. It ends with [ErrChanged] when the event
	// is not in the state e.Version any more.
	Change(ctx context.Context, calendar string, e Entry) (before, after Entry, err error)
	// Remove deletes an event, as Change changes one.
	Remove(ctx context.Context, calendar, id, version string) error
}

// A Calendar is one list of events with a name and a color.
//
//ts:export
type Calendar struct {
	ID       string `json:"id"`      // unique among all calendars of the person
	Account  string `json:"account"` // the account it was read from, empty for that of wallfacer itself
	Name     string `json:"name"`
	Color    string `json:"color,omitempty"` // as in "#0b8043", where the source gives one
	Hidden   bool   `json:"hidden,omitzero"` // the person does not want to see it
	Writable bool   `json:"writable,omitzero"`
	OnlyRead bool   `json:"only_read,omitzero"` // it could be written to if the person allowed it
}

// An Event is something that takes place at a time. One of a series is one
// occurrence of it.
//
//ts:export CalendarEvent
type Event struct {
	Calendar string `json:"calendar"` // the ID of its calendar
	UID      string `json:"uid"`      // the same for each occurrence of a series
	// ID is what a [Writer] finds this occurrence by. It is absent when the event cannot
	// be changed here, and Fixed says why when its calendar can be written to.
	ID    string `json:"id,omitempty"`
	Fixed Fixed  `json:"fixed,omitempty"`
	// Occurrence is when a series has it, and stays the same when only this one is
	// moved. It is absent for an event that takes place once.
	Occurrence *time.Time `json:"occurrence,omitempty"`

	// An event of whole days begins at midnight here, and ends at the midnight
	// after its last day.
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	AllDay bool      `json:"all_day,omitzero"`

	Title  string   `json:"title"` // empty when it has none, or when it is private
	Place  string   `json:"place,omitempty"`
	Text   string   `json:"text,omitempty"` // plain, without markup
	Call   string   `json:"call,omitempty"` // the address at which one joins the call
	Link   string   `json:"link,omitempty"` // the page of the event in its calendar
	People []Person `json:"people,omitempty"`
}

// Is reports whether e is the event that other is, or the same one of a series. One of
// them can be how it was before it was moved.
func (e Event) Is(other Event) bool {
	return e.Calendar == other.Calendar && e.UID == other.UID && sameOccurrence(e.Calendar, e.Occurrence, other.Occurrence)
}

// sameOccurrence reports whether two times name the same one of a series. Without a time
// it is the series itself, or an event that takes place once. A series that was made here
// takes place at most once a day, so the day is name enough: what is said of one
// occurrence then holds also when the series is moved to another hour.
func sameOccurrence(calendar string, a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b) || calendar == OwnCalendar && sameDay(a.Local(), b.Local())
}

// Fixed says why an event cannot be changed here.
//
//ts:export EventFixed
type Fixed string

// The reasons.
const (
	WithOthers  Fixed = "others"  // somebody else organizes it or takes part
	SpecialKind Fixed = "special" // its service has rules of its own for it, as for a birthday
)

// A Person takes part in an event.
//
//ts:export EventPerson
type Person struct {
	Name   string `json:"name,omitempty"`
	Email  string `json:"email,omitempty"`
	Answer Answer `json:"answer,omitempty"`
	Me     bool   `json:"me,omitzero"` // the person whose calendar it is
}

// An Answer is what somebody said to an invitation.
type Answer string

// The answers. One who has not said anything has none.
const (
	Accepted  Answer = "accepted"
	Declined  Answer = "declined"
	Tentative Answer = "tentative"
)
