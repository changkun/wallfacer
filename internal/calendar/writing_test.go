// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"

	"latere.ai/x/wallfacer/internal/calendar"
)

// writer is a source that can be written to.
type writer struct{ source }

// change calls do with the events of a calendar.
func (s writer) change(ctx context.Context, id string, do func(v *service, events []calendar.Event) ([]calendar.Event, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v, err := s.service()
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.refuse != nil {
		return v.refuse
	}
	events, err := do(v, slices.Clone(v.events[id]))
	if err == nil {
		v.version++
		v.events[id] = events
	}
	return err
}

func indexOf(events []calendar.Event, id string) int {
	return slices.IndexFunc(events, func(e calendar.Event) bool { return e.ID == id })
}

func (s writer) Load(_ context.Context, id, of string, _ bool) (e calendar.Entry, err error) {
	v, err := s.service()
	if err != nil {
		return e, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	i := indexOf(v.events[id], of)
	if i < 0 {
		return e, calendar.ErrNoSuchEntry
	}
	e = calendar.EntryOf(v.events[id][i])
	e.Version = strconv.Itoa(v.version)
	return e, nil
}

func (s writer) Add(ctx context.Context, id string, e calendar.Entry) (calendar.Entry, error) {
	err := s.change(ctx, id, func(v *service, events []calendar.Event) ([]calendar.Event, error) {
		v.saved = append(v.saved, e)
		return append(events, calendar.Event{ID: e.ID, UID: e.ID + "@service", Title: e.Title, Start: e.Start, End: e.End}), nil
	})
	if err != nil {
		return calendar.Entry{}, err
	}
	return s.Load(ctx, id, e.ID, false)
}

func (s writer) Change(ctx context.Context, id string, e calendar.Entry) (calendar.Entry, error) {
	err := s.change(ctx, id, func(v *service, events []calendar.Event) ([]calendar.Event, error) {
		i := indexOf(events, e.ID)
		if i < 0 {
			return nil, calendar.ErrNoSuchEntry
		}
		if e.Version != strconv.Itoa(v.version) {
			return nil, calendar.ErrChanged
		}
		events[i].Title, events[i].Start, events[i].End = e.Title, e.Start, e.End
		return events, nil
	})
	if err != nil {
		return calendar.Entry{}, err
	}
	return s.Load(ctx, id, e.ID, false)
}

func (s writer) Remove(ctx context.Context, id, of, version string) error {
	return s.change(ctx, id, func(v *service, events []calendar.Event) ([]calendar.Event, error) {
		if version != strconv.Itoa(v.version) {
			return nil, calendar.ErrChanged
		}
		return slices.DeleteFunc(events, func(e calendar.Event) bool { return e.ID == of }), nil
	})
}

// writes connects a Google account of a person who allowed changes, which has one event,
// and returns its calendar.
func (w *world) writes(t *testing.T, a *calendar.Accounts) (*service, string) {
	t.Helper()
	e := eventAt("Standup", 9)
	e.ID = "standup"
	w.google("grant", "ana@example.com", e)
	s := w.services["grant"]
	s.calendars[0].Writable = true
	return s, connect(t, w, a, "grant").Calendars[0].ID
}

// connect has the person allow Google, and returns the account that is there last.
func connect(t *testing.T, w *world, a *calendar.Accounts, secret string) calendar.Account {
	t.Helper()
	answer := make(chan struct{})
	close(answer)
	w.ask = allows(secret, answer)
	if err := a.Connect(t.Context(), calendar.KindGoogle); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
	if c := a.Connecting(); c != nil {
		t.Fatalf("it is not connected: %+v", c)
	}
	all := accounts(t, a)
	return all[len(all)-1]
}

func wantError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}

func TestBook_ChangesAConnectedCalendar(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		a := w.open()
		s, main := w.writes(t, a)
		b := calendar.NewBook(w.dir, a)
		reads := s.read()
		changes, stop := a.Changes()
		defer stop()

		// Each is there at once, without another look at the account.
		made := save(t, b, calendar.Entry{Calendar: main, Title: " Dentist ", Start: today(14), End: today(15)})
		if made.Calendar != main || made.Title != "Dentist" || made.UID == "" || made.Version == "" {
			t.Errorf("got %+v", made)
		}
		wantTitles(t, a, "Standup", "Dentist")
		select {
		case <-changes:
		default:
			t.Error("other windows are not told")
		}

		e, err := b.Load(t.Context(), main, "standup", false)
		if err != nil || e.Calendar != main {
			t.Fatalf("got %+v, %v", e, err)
		}
		// Whoever asked for it is gone, which can be after the half of it.
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		e.Title = "Daily"
		if _, err := b.Change(gone, e); err != nil {
			t.Fatal(err)
		}
		wantTitles(t, a, "Daily", "Dentist")

		if e, err = b.Load(t.Context(), main, "standup", false); err != nil {
			t.Fatal(err)
		}
		if err := b.RemoveFrom(t.Context(), main, e.ID, e.Version); err != nil {
			t.Fatal(err)
		}
		wantTitles(t, a, "Dentist")
		if s.read() != reads {
			t.Errorf("the account was read %d times for it", s.read()-reads)
		}
		if a = w.open(); len(titles(a)) != 1 {
			t.Errorf("got %q after a restart", titles(a))
		}
	})
}

func TestBook_AnEventIsCheckedBeforeItIsSent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		a := w.open()
		s, main := w.writes(t, a)
		_, err := calendar.NewBook(w.dir, a).Add(t.Context(), calendar.Entry{Calendar: main, Title: "Dentist", Start: today(15), End: today(14)})
		wantError(t, err, calendar.ErrEndsEarly)
		if len(s.saved) != 0 {
			t.Errorf("the calendar got %+v", s.saved)
		}
	})
}

// Whatever went wrong, what is on the screen can be too old.
func TestBook_AChangeThatDoesNotWorkHasTheAccountReadAgain(t *testing.T) {
	t.Parallel()
	for _, cause := range []error{calendar.ErrChanged, calendar.ErrUnknown, problem(calendar.Unreachable)} {
		synctest.Test(t, func(t *testing.T) {
			w := newWorld(t)
			a := w.open()
			s, main := w.writes(t, a)
			b := calendar.NewBook(w.dir, a)
			defer running(t, b, a, func(calendar.Step) {})()
			synctest.Wait()
			e, err := b.Load(t.Context(), main, "standup", false)
			if err != nil {
				t.Fatal(err)
			}
			s.set(func(s *service) { s.refuse, s.events["main"][0].Title = cause, "Moved elsewhere" })
			reads := s.read()
			_, err = b.Change(t.Context(), e)
			wantError(t, err, cause)
			synctest.Wait()
			wantTitles(t, a, "Moved elsewhere")
			if got := s.read() - reads; got != 1 {
				t.Errorf("%v: the account was read %d times", cause, got)
			}

			reads = s.read()
			s.set(func(s *service) { s.events["main"] = nil })
			_, err = b.Load(t.Context(), main, "standup", false)
			wantError(t, err, calendar.ErrNoSuchEntry)
			synctest.Wait()
			if wantTitles(t, a); s.read() == reads {
				t.Error("an event that is gone stays on the schedule")
			}
		})
	}
}

// The event is saved, so it is no error of the change.
func TestBook_WhenTheCalendarCannotBeReadAfterAChange(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		a := w.open()
		s, main := w.writes(t, a)
		b := calendar.NewBook(w.dir, a)
		defer running(t, b, a, func(calendar.Step) {})()
		synctest.Wait()
		s.set(func(s *service) { s.errs["main"] = problem(calendar.Unreachable) })
		reads := s.read()
		save(t, b, calendar.Entry{Calendar: main, Title: "Dentist", Start: today(14), End: today(15)})
		wantTitles(t, a, "Standup")
		if synctest.Wait(); s.read() == reads {
			t.Error("the account is not read again")
		}
	})
}

// What has begun to read the account before the change ends after it, with the old events.
func TestBook_AChangeWhileTheAccountIsRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		a := w.open()
		s, main := w.writes(t, a)
		b := calendar.NewBook(w.dir, a)
		defer running(t, b, a, func(calendar.Step) {})()
		synctest.Wait()
		wait := make(chan struct{})
		s.set(func(s *service) { s.wait = wait })
		go func() { _ = a.Reload(t.Context()) }()
		synctest.Wait()
		reads := s.read()
		save(t, b, calendar.Entry{Calendar: main, Title: "Dentist", Start: today(14), End: today(15)})
		wantTitles(t, a, "Standup", "Dentist")
		s.set(func(s *service) { s.wait = nil })
		close(wait)
		synctest.Wait()
		if s.read() == reads {
			t.Error("the account is not read again")
		}
		wantTitles(t, a, "Standup", "Dentist")
	})
}

func TestBook_WhatCannotBeChanged(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		a := w.open()
		s, main := w.writes(t, a)
		w.serve("secret-1", eventAt("Lunch", 12)).calendars[0].Writable = true
		address := add(t, a, "secret-1").Calendars[0].ID
		b := calendar.NewBook(w.dir, a)
		s.set(func(s *service) {
			s.calendars = append(s.calendars, calendar.Calendar{ID: "team", Name: "Team"})
			invited := eventAt("Review", 10)
			invited.ID, invited.Fixed = "review", calendar.WithOthers
			s.events["team"] = []calendar.Event{invited}
		})
		reload(t, a)
		team := accounts(t, a)[0].Calendars[1].ID
		for _, id := range []string{address, team} {
			_, err := b.Add(t.Context(), calendar.Entry{Calendar: id, Title: "Dentist", Start: today(14), End: today(15)})
			wantError(t, err, calendar.ErrOnlyRead)
			_, err = b.Load(t.Context(), id, "review", false)
			wantError(t, err, calendar.ErrOnlyRead)
			wantError(t, b.RemoveFrom(t.Context(), id, "review", ""), calendar.ErrOnlyRead)
		}
		_, err := b.Change(t.Context(), calendar.Entry{ID: "x", Calendar: "nobody/main", Title: "Dentist", Start: today(14), End: today(15)})
		wantError(t, err, calendar.ErrNoSuchAccount)

		// The source says it of every event, but the calendar cannot be written to.
		_, events, _ := a.Read(today(0), today(24))
		for _, e := range events {
			if e.Calendar != main && (e.ID != "" || e.Fixed != "") {
				t.Errorf("%s says how it can be changed: %+v", e.Title, e)
			}
		}
	})
}

func TestAllow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		a := w.open()
		only := func(secret string) *service {
			w.google(secret, "ana@example.com", eventAt("Standup", 9))
			w.services[secret].calendars[0].OnlyRead = true
			return w.services[secret]
		}
		only("reads")
		before := connect(t, w, a, "reads")
		if w.wanted != (calendar.Want{}) {
			t.Errorf("the person was asked for %+v at the first time", w.wanted)
		}

		// They take away the check mark, and what there was goes on.
		only("reads-too")
		answer := make(chan struct{})
		w.ask = allows("reads-too", answer)
		if err := a.Allow(t.Context(), before.ID); err != nil {
			t.Fatal(err)
		}
		if w.wanted != (calendar.Want{Changes: true, Of: "ana@example.com"}) {
			t.Errorf("the person was asked for %+v", w.wanted)
		}
		if c := a.Connecting(); c == nil || c.Account != before.ID || c.Page == "" {
			t.Errorf("got %+v", c)
		}
		close(answer)
		synctest.Wait()
		if c := a.Connecting(); c == nil || c.Account != before.ID || c.Problem != calendar.Denied {
			t.Errorf("got %+v, want that it was not allowed", c)
		}
		if got := w.secrets["calendar-"+before.ID]; got != "reads" {
			t.Errorf("the secret is %q", got)
		}

		writes := only("writes")
		writes.calendars[0].OnlyRead, writes.calendars[0].Writable = false, true
		w.ask = allows("writes", answer)
		if err := a.Allow(t.Context(), before.ID); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		after := accounts(t, a)
		if len(after) != 1 || after[0].ID != before.ID || !after[0].Calendars[0].Writable || a.Connecting() != nil {
			t.Errorf("got %+v and %+v", after, a.Connecting())
		}

		// A new connection, as after Google has ended one, does not take it away.
		connect(t, w, a, "writes")
		if !w.wanted.Changes {
			t.Error("the person is asked only for reading again")
		}
		wantError(t, a.Allow(t.Context(), "nobody"), calendar.ErrNoSuchAccount)
	})
}
