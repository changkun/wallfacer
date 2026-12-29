// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
	"latere.ai/x/wallfacer/internal/product"
	"latere.ai/x/wallfacer/internal/schedule"
)

// OwnCalendar is the ID of the calendar with the events that the person made here.
const OwnCalendar = "own"

// Why an entry cannot be saved.
var (
	ErrNoTitle     = errors.New("calendar: the event has no title")
	ErrEndsEarly   = errors.New("calendar: the event ends before it begins")
	ErrBadRepeat   = errors.New("calendar: the event cannot be repeated like this")
	ErrNoSuchEntry = errors.New("calendar: there is no such event")
)

// An Entry is an event as the person writes it down, once or again and again. It was
// made here, or is one of a connected calendar that can be changed.
//
//ts:export EditableEvent
type Entry struct {
	// ID is in a request only for a new event in a calendar that lets others choose it.
	ID       string `json:"id,omitzero"`
	Calendar string `json:"calendar,omitempty"` // [OwnCalendar] when it is absent
	UID      string `json:"uid,omitempty"`      // what a [Plan] calls it
	// Version is the state of an event of a connected calendar. One that is in another
	// state by now was changed elsewhere, and is not written over.
	Version string `json:"version,omitempty"`
	// Occurrence is set for one of a series alone.
	Occurrence *time.Time `json:"occurrence,omitempty"`

	Title string `json:"title"`
	Place string `json:"place,omitempty"`
	Text  string `json:"text,omitempty"`

	// Of a whole day only the date counts, as the time zone in Start and End shows
	// it. End is the midnight after the last day.
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	AllDay bool      `json:"all_day,omitzero"`

	// Repeat is when it takes place again. Start is the first time then.
	Repeat *schedule.Daily `json:"repeat,omitzero"`
	Until  *time.Time      `json:"until,omitempty"`  // it takes place no more after that
	Except []time.Time     `json:"except,omitempty"` // the occurrences that were taken out
	// OtherRepeat is set for a series that takes place in a way that Repeat cannot say. It
	// keeps that way when it is changed.
	OtherRepeat bool `json:"other_repeat,omitzero"`
}

// checked returns e as it is saved, or why it cannot be.
func (e Entry) checked() (Entry, error) {
	e.Title, e.Place, e.Text = strings.TrimSpace(e.Title), strings.TrimSpace(e.Place), strings.TrimSpace(e.Text)
	if e.Title == "" {
		return e, ErrNoTitle
	}
	if e.Start.IsZero() || e.End.Before(e.Start) || e.AllDay && !e.End.After(e.Start) {
		return e, ErrEndsEarly
	}
	if e.Repeat == nil {
		e.Until, e.Except = nil, nil
		return e, nil
	}
	if err := e.Repeat.Validate(); err != nil {
		return e, errors.Join(ErrBadRepeat, err)
	}
	length := e.End.Sub(e.Start)
	e.Start = e.Repeat.Next(e.Start.Add(-time.Nanosecond))
	e.End = e.Start.Add(length)
	return e, nil
}

// between returns the occurrences of e from one time to another.
func (e Entry) between(from, to time.Time) []Event {
	if e.Repeat == nil {
		if ev := e.at(e.Start, nil); ev.overlaps(from, to) {
			return []Event{ev}
		}
		return nil
	}
	var events []Event
	// One that began before from may still last. A day more is for those of whole
	// days, whose times are moved to the time zone of here.
	first := from.Add(e.Start.Sub(e.End)).AddDate(0, 0, -1)
	if first.Before(e.Start) {
		first = e.Start
	}
	for at := e.Repeat.Next(first.Add(-time.Nanosecond)); !at.IsZero() && at.Before(to.AddDate(0, 0, 1)); at = e.Repeat.Next(at) {
		if e.Until != nil && at.After(*e.Until) {
			break
		}
		if slices.ContainsFunc(e.Except, func(out time.Time) bool { return sameOccurrence(OwnCalendar, &out, &at) }) {
			continue
		}
		if ev := e.at(at, &at); ev.overlaps(from, to) {
			events = append(events, ev)
		}
	}
	return events
}

// at returns the event as it takes place at a time.
func (e Entry) at(start time.Time, occurrence *time.Time) Event {
	ev := Event{
		Calendar: OwnCalendar, UID: e.ID, ID: e.ID, Occurrence: occurrence,
		Start: start, End: start.Add(e.End.Sub(e.Start)), AllDay: e.AllDay,
		Title: e.Title, Place: e.Place, Text: e.Text, Call: FindCall(e.Place, e.Text),
	}
	if e.AllDay {
		days := int(e.End.Sub(e.Start).Round(24*time.Hour) / (24 * time.Hour))
		year, month, day := start.Date()
		if e.Repeat != nil {
			// The daily time is in the zone that was chosen, start may be in another.
			if zone, err := time.LoadLocation(e.Repeat.Zone); err == nil {
				year, month, day = start.In(zone).Date()
			}
		}
		ev.Start = time.Date(year, month, day, 0, 0, 0, 0, time.Local)
		ev.End = time.Date(year, month, day+days, 0, 0, 0, 0, time.Local)
	}
	return ev
}

// overlaps reports whether the event takes place between from and to. One without
// a length does at the moment when it begins.
func (e Event) overlaps(from, to time.Time) bool {
	return e.Start.Before(to) && (e.End.After(from) || e.Start.Equal(e.End) && !e.Start.Before(from))
}

// Own are the events that the person made here. It is a [Source].
type Own struct {
	file jsonfile.Kept[[]Entry]
}

var _ Source = (*Own)(nil)

// Calendars implements [Source].
func (o *Own) Calendars(context.Context) ([]Calendar, error) {
	return []Calendar{{ID: OwnCalendar, Name: product.Name, Writable: true}}, nil
}

// Events implements [Source].
func (o *Own) Events(_ context.Context, _ string, from, to time.Time) ([]Event, error) {
	entries, err := o.file.View()
	if err != nil {
		return nil, err
	}
	var events []Event
	for _, e := range entries {
		events = append(events, e.between(from, to)...)
	}
	sortEvents(events)
	return events, nil
}

// sortEvents puts the events in the order in which they begin, those of whole days
// before the others of the day.
func sortEvents(events []Event) {
	slices.SortStableFunc(events, func(a, b Event) int {
		return cmp.Or(a.Start.Compare(b.Start), b.End.Compare(a.End), cmp.Compare(a.Title, b.Title))
	})
}

// find returns the entry with an ID.
func (o *Own) find(id string) (Entry, error) {
	entries, err := o.file.View()
	if err != nil {
		return Entry{}, err
	}
	if i := indexOf(entries, id); i >= 0 {
		return entries[i].named(), nil
	}
	return Entry{}, ErrNoSuchEntry
}

func indexOf(entries []Entry, id string) int {
	return slices.IndexFunc(entries, func(e Entry) bool { return e.ID == id })
}

// named returns an entry of the file with what is the same for all of them.
func (e Entry) named() Entry {
	e.Calendar, e.UID = OwnCalendar, e.ID
	return e
}

// save adds e, or puts it in the place of the one with its ID.
func (o *Own) save(e Entry) (Entry, error) {
	e, err := e.checked()
	if err != nil {
		return Entry{}, err
	}
	e.Calendar, e.UID, e.Version, e.Occurrence, e.OtherRepeat = "", "", "", nil, false
	err = o.file.Change(func(entries []Entry) ([]Entry, error) {
		entries = slices.Clone(entries)
		if e.ID == "" {
			e.ID = uuid.NewString()
			return append(entries, e), nil
		}
		i := indexOf(entries, e.ID)
		if i < 0 {
			return nil, ErrNoSuchEntry
		}
		if e.Repeat != nil {
			e.Except = entries[i].Except
		}
		entries[i] = e
		return entries, nil
	})
	return e.named(), err
}

// remove deletes the entry with an ID, or takes one occurrence out of it.
func (o *Own) remove(id string, occurrence *time.Time) error {
	return o.file.Change(func(entries []Entry) ([]Entry, error) {
		entries = slices.Clone(entries)
		i := indexOf(entries, id)
		if i < 0 {
			return nil, ErrNoSuchEntry
		}
		if occurrence == nil {
			return slices.Delete(entries, i, i+1), nil
		}
		entries[i].Except = append(slices.Clone(entries[i].Except), *occurrence)
		return entries, nil
	})
}
