// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mac

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// name is what the script finds an event by. EventKit has a name only for a whole series,
// so one alone has its occurrence too, and the start at which it is looked for.
type name struct {
	UID        string `json:"uid"`
	Occurrence *when  `json:"occurrence,omitzero"`
	Start      *when  `json:"start,omitzero"`
}

func (m event) name() name {
	if m.Occurrence == nil {
		return name{UID: uid(m.UID)}
	}
	return name{UID: uid(m.UID), Occurrence: m.Occurrence, Start: &m.Start}
}

// nameOf reads what String has written.
func nameOf(id string) (name, error) {
	var n name
	if err := json.Unmarshal([]byte(id), &n, jsonopt.Read); err != nil {
		return n, fmt.Errorf("%w: read its ID: %w", calendar.ErrNoSuchEntry, err)
	}
	return n, nil
}

// String returns the name as the ID of an event. It is empty for one without a UID, which
// cannot be found again.
func (n name) String() string {
	if n.UID == "" {
		return ""
	}
	raw, err := json.Marshal(n, jsonopt.Write)
	if err != nil { // A number that is none cannot come out of JSON.
		return ""
	}
	return string(raw)
}

// written is an event with what is needed to change it.
type written struct {
	event
	Version string `json:"version"`
	Zone    string `json:"zone"`
	Rule    *rule  `json:"rule"` // nil when it takes place once
}

// rule is how a series repeats.
type rule struct {
	Other  bool           `json:"other,omitzero"` // in a way that the rest does not say
	Weekly bool           `json:"weekly"`
	Days   []time.Weekday `json:"days,omitzero"`
	Until  float64        `json:"until,omitzero"` // seconds, 0 for ever
}

// fields are what is changed of an event. What is absent stays as it is.
type fields struct {
	Title  *string `json:"title,omitzero"`
	Place  *string `json:"place,omitzero"`
	Text   *string `json:"text,omitzero"`
	Start  *when   `json:"start,omitzero"` // with End, AllDay and Zone
	End    *when   `json:"end,omitzero"`
	AllDay bool    `json:"all_day,omitzero"`
	Zone   string  `json:"zone,omitzero"` // the one of the event when it is absent
	Rule   *rule   `json:"rule,omitzero"`
	Once   bool    `json:"once,omitzero"` // It is no series any more.
}

// Load implements [calendar.Writer].
func (c *Calendars) Load(ctx context.Context, id, of string, series bool) (calendar.Entry, error) {
	n, err := nameOf(of)
	if err != nil {
		return calendar.Entry{}, err
	}
	if series {
		n = name{UID: n.UID}
	}
	return c.load(ctx, id, n)
}

func (c *Calendars) load(ctx context.Context, id string, n name) (calendar.Entry, error) {
	a, err := c.ask(ctx, "load", id, n.String())
	if err != nil {
		return calendar.Entry{}, err
	}
	return a.entry(n)
}

// Add implements [calendar.Writer]. EventKit chooses the ID.
func (c *Calendars) Add(ctx context.Context, id string, e calendar.Entry) (calendar.Entry, error) {
	f, err := fieldsOf(e, calendar.Difference{Title: true, Place: e.Place != "", Text: e.Text != "", Time: true, Repeat: e.Repeat != nil})
	if err != nil {
		return calendar.Entry{}, err
	}
	a, err := c.write(ctx, "add", id, f)
	if err != nil {
		return calendar.Entry{}, err
	}
	return a.entry(name{})
}

// Change implements [calendar.Writer].
func (c *Calendars) Change(ctx context.Context, id string, e calendar.Entry) (before, after calendar.Entry, err error) {
	n, err := nameOf(e.ID)
	if err != nil {
		return before, after, err
	}
	before, err = c.load(ctx, id, n)
	if err != nil {
		return before, after, err
	}
	if before.Version != e.Version {
		return before, after, calendar.ErrChanged
	}
	d := e.Since(before)
	if d == (calendar.Difference{}) {
		return before, before, nil
	}
	f, err := fieldsOf(e, d)
	if err != nil {
		return before, after, err
	}
	a, err := c.write(ctx, "change", id, e.ID, e.Version, f)
	if err != nil {
		return before, after, err
	}
	after, err = a.entry(n)
	return before, after, err
}

// Remove implements [calendar.Writer].
func (c *Calendars) Remove(ctx context.Context, id, of, version string) error {
	_, err := c.write(ctx, "remove", id, of, version)
	return err
}

// write runs a command that changes something. What was read before is not true any more.
func (c *Calendars) write(ctx context.Context, command string, args ...string) (answer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = nil
	a, err := c.ask(ctx, command, args...)
	if calendar.CodeOf(err) == calendar.NoAnswer {
		err = fmt.Errorf("%w: %w", calendar.ErrUnknown, err)
	}
	return a, err
}

// fieldsOf returns the fields of an event that are different, for the script.
func fieldsOf(e calendar.Entry, d calendar.Difference) (string, error) {
	var f fields
	if d.Title {
		f.Title = &e.Title
	}
	if d.Place {
		f.Place = &e.Place
	}
	if d.Text {
		f.Text = &e.Text
	}
	// A series needs the zone in which it repeats.
	if d.Time || d.Repeat && e.Repeat != nil {
		f.Start, f.End, f.AllDay = whenOf(e.Start, e.AllDay), whenOf(e.End, e.AllDay), e.AllDay
		if e.AllDay {
			f.End = whenOf(e.End.AddDate(0, 0, -1), true) // the last day that belongs to it
		}
		if e.Repeat != nil {
			f.Zone = e.Repeat.Zone
		}
	}
	if d.Repeat {
		f.Once = e.Repeat == nil
		if e.Repeat != nil {
			f.Rule = &rule{Weekly: len(e.Repeat.Days) > 0, Days: e.Repeat.Days}
			if e.Until != nil {
				f.Rule.Until = float64(e.Until.Unix())
			}
		}
	}
	raw, err := json.Marshal(f, jsonopt.Write)
	if err != nil {
		return "", fmt.Errorf("mac: encode the event: %w", err)
	}
	return string(raw), nil
}

func whenOf(t time.Time, allDay bool) *when {
	if allDay {
		return &when{Day: t.Format(time.DateOnly)}
	}
	return &when{Seconds: float64(t.UnixMilli()) / 1000}
}

// entry returns the event of an answer for the person to change, which was asked for by a
// name. Its times are in UTC, see [calendar.EntryOf].
func (a answer) entry(asked name) (calendar.Entry, error) {
	if a.Event == nil {
		return calendar.Entry{}, errors.New("mac: the answer has no event")
	}
	m := *a.Event
	if asked.Occurrence == nil {
		m.Occurrence = nil // The first of a series stands for all of it.
	} else {
		m.Rule = nil
	}
	read, err := m.read(time.UTC)
	if err != nil {
		return calendar.Entry{}, fmt.Errorf("mac: the time of an event: %w", err)
	}
	e := calendar.EntryOf(read)
	e.Version = m.Version
	switch r := m.Rule; {
	case r == nil:
	case r.Other:
		e.OtherRepeat = true
	default:
		var until *time.Time
		if r.Until > 0 {
			until = new(time.Unix(int64(r.Until), 0).In(time.Local))
		}
		e = e.Repeats(r.Weekly, r.Days, until, m.Zone)
	}
	return e, nil
}
