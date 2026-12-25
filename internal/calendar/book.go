// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar

import (
	"context"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/schedule"
)

// A Book has everything that is coming for the person whose computer this is, and
// what they planned for it.
type Book struct {
	own   *Own
	plans *plans

	// changed is told of every change of what Read returns.
	changed *pubsub.Hub[struct{}]
}

// NewBook returns the book that is kept in a folder.
func NewBook(dir string) *Book {
	return &Book{
		own:     &Own{file: kept[[]Entry]{path: filepath.Join(dir, "own.json")}},
		plans:   &plans{file: kept[planFile]{path: filepath.Join(dir, "plans.json")}},
		changed: pubsub.NewHub(pubsub.WithReplayCapacity[struct{}](0)),
	}
}

// Changes returns a channel that says when Read would answer something else, until
// stop is called.
func (b *Book) Changes() (_ <-chan struct{}, stop func()) {
	id, wake := b.changed.SubscribeWake()
	return wake, func() { b.changed.UnsubscribeWake(id) }
}

func (b *Book) tell() { b.changed.Publish(struct{}{}) }

// A PlannedEvent is an event with what is planned for it.
//
//ts:export
type PlannedEvent struct {
	Event
	Plan *Plan `json:"plan,omitempty"`
}

// Read returns the calendars of the person, and the events between two times.
func (b *Book) Read(ctx context.Context, from, to time.Time) ([]Calendar, []PlannedEvent, error) {
	calendars, err := b.own.Calendars(ctx)
	if err != nil {
		return nil, nil, err
	}
	events, err := b.own.Events(ctx, OwnCalendar, from, to)
	if err != nil {
		return nil, nil, err
	}
	planned, err := b.plans.file.view()
	if err != nil {
		return nil, nil, err
	}
	all := make([]PlannedEvent, 0, len(events))
	for _, e := range events {
		all = append(all, PlannedEvent{Event: e, Plan: planned.forEvent(e)})
	}
	return calendars, all, nil
}

// Entry returns an event that the person made here.
func (b *Book) Entry(id string) (Entry, error) { return b.own.find(id) }

// Save adds an event of the person's own, or changes the one with its ID.
func (b *Book) Save(e Entry) (Entry, error) {
	e, err := b.own.save(e)
	if err != nil {
		return Entry{}, err
	}
	b.tell()
	return e, nil
}

// Remove deletes an event of the person's own with what was planned for it, or
// takes one occurrence out of a series.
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

// ForgetWorkspace takes away what was planned for a workspace.
func (b *Book) ForgetWorkspace(id string) error {
	defer b.tell()
	return b.plans.forget(func(p Plan) bool { return p.Workspace == id })
}

const (
	// lookAhead is how far ahead Follow looks for events. A reminder can come a week
	// before its event.
	lookAhead = earliestReminder*time.Minute + time.Hour
	// lookAgain is after how long Follow looks again when nothing changes.
	lookAgain = time.Hour
)

// Follow calls do for everything that was planned, at its time and once, until ctx
// ends. What was due while the server was off is done when it is still of use.
// do must not wait for anything long: what comes next waits for it.
func (b *Book) Follow(ctx context.Context, do func(context.Context, Step)) {
	changes, stop := b.Changes()
	defer stop()
	clock := schedule.Clock{}
	var notKept []did
	for {
		again := clock.Now().Add(lookAgain)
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
			b.tidy(ctx, clock.Now())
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
	_, events, err := b.Read(ctx, now.AddDate(0, 0, -1), now.Add(lookAhead))
	if err != nil {
		logger.Main.Error("calendar: what is planned cannot be read", "error", err)
		return nil
	}
	f, err := b.plans.file.view()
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
	_, events, err := b.Read(ctx, now.AddDate(0, 0, -1), now.AddDate(0, 0, 60))
	if err == nil {
		err = b.plans.tidy(now, func(p Plan) bool {
			if _, err := b.own.find(p.UID); err == nil && p.Occurrence == nil {
				return true // Its next occurrence can be further ahead.
			}
			return slices.ContainsFunc(events, func(e PlannedEvent) bool {
				return e.Calendar == p.Calendar && e.UID == p.UID && (p.Occurrence == nil || p.isFor(e.Calendar, e.UID, e.Occurrence))
			})
		})
	}
	if err != nil {
		logger.Main.Warn("calendar: old plans were not tidied up", "error", err)
	}
}
