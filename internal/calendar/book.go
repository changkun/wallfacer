// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonfile"
	"latere.ai/x/wallfacer/internal/schedule"
)

// A Book has everything that is coming for the person whose computer this is, and
// what they planned for it.
type Book struct {
	own      *Own
	accounts *Accounts
	plans    *plans

	viewers atomic.Int32 // who waits for changes to show them
}

// NewBook returns the book that is kept in a folder, with the events of accounts. It
// decides how often those are read.
func NewBook(dir string, accounts *Accounts) *Book {
	b := &Book{
		own:      &Own{file: jsonfile.Kept[[]Entry]{Path: filepath.Join(dir, "own.json")}},
		accounts: accounts,
		plans:    &plans{file: jsonfile.Kept[planFile]{Path: filepath.Join(dir, "plans.json")}},
	}
	accounts.Watch(b.looked)
	return b
}

// Changes returns a channel that says when Read would answer something else, until
// stop is called. Meanwhile the calendars are read more often, because somebody looks
// at them.
func (b *Book) Changes() (_ <-chan struct{}, stop func()) {
	b.viewers.Add(1)
	b.accounts.lookNow()
	changes, end := b.accounts.Changes()
	return changes, sync.OnceFunc(func() {
		end()
		b.viewers.Add(-1)
	})
}

// tell says that Read would answer something else. Whoever waits for that hears of the
// accounts in the same way.
func (b *Book) tell() { b.accounts.tell() }

// looked reports whether the calendars are to be read often: somebody looks at them, or
// something will be done at an event that is moved perhaps.
func (b *Book) looked(ctx context.Context) bool {
	if b.viewers.Load() > 0 {
		return true
	}
	now := schedule.Clock{}.Now()
	_, events, _, err := b.Read(ctx, now, now.AddDate(0, 0, 1))
	return err == nil && slices.ContainsFunc(events, func(e PlannedEvent) bool {
		return e.Calendar != OwnCalendar && e.Plan != nil && !e.Plan.empty()
	})
}

// A PlannedEvent is an event with what is planned for it.
//
//ts:export
type PlannedEvent struct {
	Event
	Plan *Plan `json:"plan,omitzero"`
}

// Read returns the calendars of the person, the events between two times, and the
// accounts that could not be read. Of those it has what was read last.
func (b *Book) Read(ctx context.Context, from, to time.Time) ([]Calendar, []PlannedEvent, []Problem, error) {
	calendars, err := b.own.Calendars(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	events, err := b.own.Events(ctx, OwnCalendar, from, to)
	if err != nil {
		return nil, nil, nil, err
	}
	planned, err := b.plans.file.View()
	if err != nil {
		return nil, nil, nil, err
	}
	// The whole days are those of this computer, whoever asks: a step that was done is
	// known by the start of its event.
	others, theirs, problems := b.accounts.Read(from.In(time.Local), to)
	events = append(events, theirs...)
	sortEvents(events)
	all := make([]PlannedEvent, 0, len(events))
	for _, e := range events {
		all = append(all, PlannedEvent{Event: e, Plan: planned.forEvent(e)})
	}
	return append(calendars, others...), all, problems, nil
}

// Event returns the event of a calendar that begins at a time.
func (b *Book) Event(ctx context.Context, calendar, uid string, start time.Time) (Event, error) {
	_, events, _, err := b.Read(ctx, start, start.Add(time.Second))
	if err != nil {
		return Event{}, err
	}
	for _, e := range events {
		if e.Calendar == calendar && e.UID == uid && e.Start.Equal(start) {
			return e.Event, nil
		}
	}
	return Event{}, ErrNoSuchEntry
}

// IsOwn reports whether a calendar is the one with the events that were made here.
func IsOwn(calendar string) bool { return calendar == "" || calendar == OwnCalendar }

// Load returns an event as it can be changed. With series it is the whole series to which
// the event belongs, as it always is for one that was made here.
func (b *Book) Load(ctx context.Context, calendar, id string, series bool) (Entry, error) {
	if IsOwn(calendar) {
		return b.own.find(id)
	}
	return b.accounts.LoadEvent(ctx, calendar, id, series)
}

// Add puts a new event into the calendar that it names.
func (b *Book) Add(ctx context.Context, e Entry) (Entry, error) {
	if !IsOwn(e.Calendar) {
		return b.accounts.AddEvent(ctx, e)
	}
	e.ID = ""
	return b.saveOwn(e)
}

// Change makes the event with the ID of e what e says.
func (b *Book) Change(ctx context.Context, e Entry) (Entry, error) {
	if !IsOwn(e.Calendar) {
		return b.changeConnected(ctx, e)
	}
	if e.ID == "" {
		return Entry{}, ErrNoSuchEntry
	}
	return b.saveOwn(e)
}

func (b *Book) changeConnected(ctx context.Context, e Entry) (Entry, error) {
	before, after, err := b.accounts.ChangeEvent(ctx, e)
	if err != nil || before.isNamedLike(after) {
		return after, err
	}
	defer b.tell()
	if err := b.plans.follow(before, after, schedule.Clock{}.Now()); err != nil {
		return after, fmt.Errorf("the event was changed, but what was planned for it is lost: %w", err)
	}
	return after, nil
}

func (b *Book) saveOwn(e Entry) (Entry, error) {
	e, err := b.own.save(e)
	if err != nil {
		return Entry{}, err
	}
	b.tell()
	return e, nil
}

// RemoveFrom deletes an event of a connected calendar that is in the state version. What
// was planned for it stays for as long as for any event that is gone, because it can come
// back: Google, for example, has a bin.
func (b *Book) RemoveFrom(ctx context.Context, calendar, id, version string) error {
	return b.accounts.RemoveEvent(ctx, calendar, id, version)
}

// Remove deletes an event that was made here with what was planned for it, or takes one
// occurrence out of a series.
func (b *Book) Remove(id string, occurrence *time.Time) error {
	if err := b.own.remove(id, occurrence); err != nil {
		return err
	}
	defer b.tell()
	return b.plans.forget(func(p Plan) bool {
		return p.Calendar == OwnCalendar && p.UID == id && (occurrence == nil || p.Occurrence != nil && p.Occurrence.Equal(*occurrence))
	})
}

// Plan sets what should happen at an event, in place of what was planned for it.
func (b *Book) Plan(p Plan, allDay bool) error {
	if err := p.check(allDay); err != nil {
		return err
	}
	defer b.tell()
	return b.plans.set(p, schedule.Clock{}.Now())
}

// TellDay notes that the person is told of their day at a time that they chose, before
// they are. It reports false when they were told already.
func (b *Book) TellDay(at time.Time) (first bool, err error) {
	err = b.plans.file.Change(func(f planFile) (planFile, error) {
		first, f.Day = at.After(f.Day), at
		return f, nil
	})
	return first, err
}

// ForgetWorkspace takes away what was planned for a workspace.
func (b *Book) ForgetWorkspace(id string) error {
	defer b.tell()
	return b.plans.forget(func(p Plan) bool { return p.Workspace == id })
}

const (
	// lookAhead is how far ahead Follow looks for events. A reminder can come a week
	// before its event.
	lookAhead = earliestReminder*time.Minute + time.Hour
	// lookAgain is after how long Follow looks again when nothing changes, and tidies up.
	lookAgain = time.Hour
)

// Follow calls do for everything that was planned, at its time and once, until ctx
// ends. What was due while the server was off is done when it is still of use.
// do must not wait for anything long: what comes next waits for it.
func (b *Book) Follow(ctx context.Context, do func(context.Context, Step)) {
	changes, stop := b.accounts.Changes()
	defer stop()
	clock := schedule.Clock{}
	var notKept []did
	tidy := clock.Now().Add(lookAgain)
	for {
		// Not only when nothing changes: calendars are read all the time.
		if now := clock.Now(); !now.Before(tidy) {
			b.tidy(ctx, now)
			tidy = now.Add(lookAgain)
		}
		again := tidy
		for _, s := range b.wanted(ctx, clock.Now()) {
			if slices.ContainsFunc(notKept, s.did().equal) {
				continue
			}
			if s.At.After(clock.Now()) {
				again = earlier(again, s.At)
				break
			}
			// First, so that nothing is done twice when the server ends in between.
			if err := b.plans.note(s.did()); err != nil {
				logger.Main.Warn("calendar: what is done is not known after a restart", "action", s.Action, "error", err)
				notKept = append(notKept, s.did())
			}
			do(ctx, s)
		}
		due := make(chan struct{})
		timer := clock.At(again, func() { close(due) })
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-changes:
			timer.Stop()
		case <-due:
		}
	}
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// wanted returns the steps that are not taken and still of use, in the order of
// their time.
func (b *Book) wanted(ctx context.Context, now time.Time) []Step {
	_, events, _, err := b.Read(ctx, now.AddDate(0, 0, -1), now.Add(lookAhead))
	if err != nil {
		logger.Main.Error("calendar: what is planned cannot be read", "error", err)
		return nil
	}
	f, err := b.plans.file.View()
	if err != nil {
		return nil // Read has read the same file and was answered above.
	}
	var steps []Step
	for _, e := range events {
		if e.Plan == nil {
			continue
		}
		for _, s := range e.Plan.steps(e.Event) {
			if s.Until.After(now) && !slices.ContainsFunc(f.Did, s.did().equal) {
				steps = append(steps, s)
			}
		}
	}
	sortSteps(steps)
	return steps
}

// tidy drops the plans whose event is gone.
func (b *Book) tidy(ctx context.Context, now time.Time) {
	calendars, events, problems, err := b.Read(ctx, now.AddDate(0, 0, -daysBack), now.AddDate(0, 0, daysAhead))
	if err == nil {
		err = b.plans.tidy(now, func(p Plan) bool {
			if _, err := b.own.find(p.UID); err == nil && p.Occurrence == nil {
				return true // Its next occurrence can be further ahead.
			}
			return unknown(p.Calendar, calendars, problems) || slices.ContainsFunc(events, func(e PlannedEvent) bool {
				return e.Calendar == p.Calendar && e.UID == p.UID && (p.Occurrence == nil || p.isFor(e.Calendar, e.UID, e.Occurrence))
			})
		})
	}
	if err != nil {
		logger.Main.Warn("calendar: old plans were not tidied up", "error", err)
	}
}

// unknown reports whether an event of a calendar can be there although it was not read:
// the calendar is hidden, or its account or all of them cannot be read.
func unknown(calendar string, calendars []Calendar, problems []Problem) bool {
	return slices.ContainsFunc(calendars, func(c Calendar) bool { return c.ID == calendar && c.Hidden }) ||
		calendar != OwnCalendar && slices.ContainsFunc(problems, func(p Problem) bool {
			return p.Account == "" || strings.HasPrefix(calendar, p.Account+"/")
		})
}
