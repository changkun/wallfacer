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
}

// An Event is something that takes place at a time. One of a series is one
// occurrence of it.
//
//ts:export CalendarEvent
type Event struct {
	Calendar string `json:"calendar"` // the ID of its calendar
	UID      string `json:"uid"`      // the same for each occurrence of a series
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
