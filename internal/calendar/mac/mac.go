// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package mac reads the calendars of a Mac, which are those of all accounts that the
// person has there, and changes their events. Apple's interface to them, EventKit, is reached with a script that
// osascript runs, since wallfacer is built without cgo.
//
// macOS asks for the permission once, for the program that is responsible for the
// process, such as the Terminal in which wallfacer was started. There is no permission
// that is only for reading, so that for changes is there with it.
package mac

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

const (
	// patience is for reading. A process that waits for something that nobody sees
	// would never end.
	patience = time.Minute
	// questionTakes is how long a person has to answer the question of macOS.
	questionTakes = 2 * time.Minute
	lookAgain     = time.Second
)

// A Runner runs a command of the script and returns what it prints. See [Here].
type Runner func(ctx context.Context, command string, args ...string) ([]byte, error)

// Calendars are the calendars of a Mac. The method Calendars reads their list anew, and
// Events reads all of them at once and answers for each from that.
type Calendars struct {
	run Runner

	mu       sync.Mutex
	from, to time.Time
	events   []event // nil when they have to be read
}

var _ calendar.Writer = (*Calendars)(nil)

// New returns the calendars that run reads.
func New(run Runner) *Calendars { return &Calendars{run: run} }

// answer is what the script prints.
type answer struct {
	State     string           `json:"state"`
	Calendars []calendarOfAMac `json:"calendars"`
	Events    []event          `json:"events"`
	Event     *written         `json:"event"` // of a command for one
	Error     string           `json:"error"` // of EventKit
}

type calendarOfAMac struct {
	ID       string `json:"id"`
	Account  string `json:"account"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Writable bool   `json:"writable"`
}

type event struct {
	Calendar   string   `json:"calendar"`
	UID        string   `json:"uid"`
	Alone      bool     `json:"alone"` // nobody else has a part in it
	Occurrence *when    `json:"occurrence"`
	AllDay     bool     `json:"all_day"`
	Start      when     `json:"start"`
	End        when     `json:"end"` // of a whole day the last one that belongs to it
	Title      string   `json:"title"`
	Place      string   `json:"place"`
	Text       string   `json:"text"`
	Link       string   `json:"link"`
	Host       person   `json:"host"`
	People     []person `json:"people"`
}

// when is a day or a time.
type when struct {
	Day     string  `json:"day,omitzero"`
	Seconds float64 `json:"seconds,omitzero"`
}

type person struct {
	Name    string          `json:"name"`
	Address string          `json:"address"` // most often mailto:ana@example.com
	Answer  calendar.Answer `json:"answer"`
	Me      bool            `json:"me"`
}

// problems has an error for each state in which nothing can be read, and for each in which
// an event cannot be changed.
var problems = map[string]error{
	"gone":       calendar.ErrNoSuchEntry,
	"fixed":      calendar.ErrFixed,
	"changed":    calendar.ErrChanged,
	"not_asked":  &calendar.Error{Code: calendar.NotAsked, Err: errors.New("mac: macOS was not asked for the calendars")},
	"refused":    &calendar.Error{Code: calendar.NotPermitted, Err: errors.New("mac: macOS does not allow to read the calendars")},
	"write_only": &calendar.Error{Code: calendar.WriteOnly, Err: errors.New("mac: macOS allows only to add events")},
}

// ask runs a command of the script. The error says when macOS does not allow it.
func (c *Calendars) ask(ctx context.Context, command string, args ...string) (answer, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	out, err := c.run(ctx, command, args...)
	if err != nil {
		if ctx.Err() != nil {
			return answer{}, &calendar.Error{Code: calendar.NoAnswer, Err: fmt.Errorf("mac: %s takes too long: %w", command, ctx.Err())}
		}
		return answer{}, fmt.Errorf("mac: %s: %w", command, err)
	}
	var a answer
	if err := json.Unmarshal(out, &a, jsonopt.Read); err != nil {
		return answer{}, fmt.Errorf("mac: read the answer to %s: %w", command, err)
	}
	if err, ok := problems[a.State]; ok {
		return a, err
	}
	if a.State == "failed" {
		return a, fmt.Errorf("mac: %s: %.200q", command, a.Error)
	}
	if a.State != "full" {
		return a, fmt.Errorf("mac: %s: the state %q is not known", command, a.State)
	}
	return a, nil
}

// Allow has macOS ask the person for the permission, unless it was asked before, and
// waits for the answer. It returns nil when the calendars can be read.
func (c *Calendars) Allow(ctx context.Context) error {
	_, err := c.ask(ctx, "state")
	if calendar.CodeOf(err) != calendar.NotAsked {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, questionTakes)
	defer cancel()
	asked := make(chan struct{})
	go func() {
		defer close(asked)
		if _, err := c.run(ctx, "ask"); err != nil && ctx.Err() == nil {
			logger.Main.Warn("calendar: macOS could not be asked for the calendars", "error", err)
		}
	}()
	defer func() {
		cancel()
		<-asked
	}()
	// A process can go on seeing the state that it saw first, so the one that asks is not
	// relied on.
	again := time.NewTicker(lookAgain)
	defer again.Stop()
	for {
		select {
		case <-ctx.Done():
			return &calendar.Error{Code: calendar.NoAnswer, Err: fmt.Errorf("mac: nobody answers the question of macOS: %w", ctx.Err())}
		case <-again.C:
			if _, err := c.ask(ctx, "state"); calendar.CodeOf(err) != calendar.NotAsked && ctx.Err() == nil {
				return err
			}
		}
	}
}

// Calendars implements [calendar.Source].
func (c *Calendars) Calendars(ctx context.Context) ([]calendar.Calendar, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = nil
	a, err := c.ask(ctx, "calendars")
	if err != nil {
		return nil, err
	}
	all := make([]calendar.Calendar, 0, len(a.Calendars))
	for _, m := range a.Calendars {
		all = append(all, calendar.Calendar{ID: m.ID, Account: m.Account, Name: m.Name, Color: m.Color, Writable: m.Writable})
	}
	return all, nil
}

// Events implements [calendar.Source].
func (c *Calendars) Events(ctx context.Context, id string, from, to time.Time) ([]calendar.Event, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.events == nil || !c.from.Equal(from) || !c.to.Equal(to) {
		a, err := c.ask(ctx, "events", strconv.FormatInt(from.Unix(), 10), strconv.FormatInt(to.Unix(), 10))
		if err != nil {
			return nil, err
		}
		c.from, c.to, c.events = from, to, append([]event{}, a.Events...)
	}
	var all []calendar.Event
	for _, m := range c.events {
		if m.Calendar != id {
			continue
		}
		e, err := m.read(from.Location())
		if err != nil {
			logger.Main.Debug("calendar: an event of the Mac has no time that can be read", "error", err)
			continue
		}
		all = append(all, e)
	}
	return calendar.Clean(all, from, to), nil
}

func (m event) read(here *time.Location) (calendar.Event, error) {
	start, err := m.Start.in(here)
	if err != nil {
		return calendar.Event{}, err
	}
	end, err := m.End.in(here)
	if err != nil {
		return calendar.Event{}, err
	}
	if m.AllDay {
		end = end.AddDate(0, 0, 1)
	}
	e := calendar.Event{
		UID: uid(m.UID), Start: start, End: end, AllDay: m.AllDay,
		Title: m.Title, Place: m.Place, Text: m.Text, Link: m.Link,
	}
	if m.Alone {
		e.ID = m.name().String()
	} else {
		e.Fixed = calendar.WithOthers
	}
	if m.Occurrence != nil {
		at, err := m.Occurrence.in(here)
		if err != nil {
			return calendar.Event{}, err
		}
		e.Occurrence = &at
	}
	var people []calendar.Person
	for _, p := range m.People {
		people = append(people, p.read())
	}
	e.People = calendar.WithHost(m.Host.read(), people)
	return e, nil
}

func (w when) in(here *time.Location) (time.Time, error) {
	if w.Day != "" {
		return time.ParseInLocation(time.DateOnly, w.Day, here)
	}
	return time.UnixMilli(int64(w.Seconds * 1000)).In(here), nil
}

// uid returns the UID that the event has in every calendar program. EventKit adds the
// occurrence to those that are different from the others of their series.
func uid(s string) string {
	s, _, _ = strings.Cut(s, "/RID=")
	return s
}

func (p person) read() calendar.Person {
	email, isEmail := strings.CutPrefix(p.Address, "mailto:")
	if !isEmail {
		email = ""
	} else if plain, err := url.PathUnescape(email); err == nil {
		email = plain
	}
	name := p.Name
	if name == email {
		name = ""
	}
	if !slices.Contains([]calendar.Answer{calendar.Accepted, calendar.Declined, calendar.Tentative}, p.Answer) {
		p.Answer = ""
	}
	return calendar.Person{Name: name, Email: email, Answer: p.Answer, Me: p.Me}
}
