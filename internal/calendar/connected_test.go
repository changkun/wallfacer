// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
)

// planFor plans a reminder for an event of an account, at its start.
func planFor(t *testing.T, b *calendar.Book, of calendar.Account, uid string, occurrence *time.Time) {
	t.Helper()
	p := calendar.Plan{Calendar: of.Calendars[0].ID, UID: uid, Occurrence: occurrence, Workspace: "one", Remind: new(0)}
	if err := b.Plan(p, false); err != nil {
		t.Fatal(err)
	}
}

func TestBook_HasWhatIsConnected(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	s := w.serve("secret-1", eventAt("Standup", 9), eventAt("Retro", 15))
	a := w.open()
	of := add(t, a, "secret-1")
	b := calendar.NewBook(w.dir, a)
	save(t, b, calendar.Entry{Title: "Lunch", Start: today(12), End: today(13)})
	planFor(t, b, of, "Retro", nil)
	s.set(func(s *service) { s.err = problem(calendar.Refused) })
	reload(t, a)

	calendars, events, problems, err := b.Read(t.Context(), today(0), today(24))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		got = append(got, e.Title)
	}
	want(t, got, "Standup", "Lunch", "Retro")
	if events[0].Plan != nil || events[2].Plan == nil || *events[2].Plan.Remind != 0 {
		t.Errorf("planned are %+v and %+v", events[0].Plan, events[2].Plan)
	}
	if len(calendars) != 2 || calendars[0].ID != calendar.OwnCalendar || calendars[1].ID != of.Calendars[0].ID {
		t.Errorf("the calendars are %+v", calendars)
	}
	if len(problems) != 1 || problems[0].Account != of.ID || problems[0].Code != calendar.Refused {
		t.Errorf("the problems are %+v", problems)
	}
}

func TestBook_SearchLeavesOutThePersonThemselves(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	review := eventAt("Review", 72)
	review.People = []calendar.Person{{Name: "Mara Lind", Email: "mara@example.com", Me: true}, {Name: "Chen Wu"}}
	w.serve("secret-1", review)
	a := w.open()
	add(t, a, "secret-1")
	b := calendar.NewBook(w.dir, a)
	for query, found := range map[string]int{"chen": 1, "mara": 0, "example.com": 0, "wu": 1, "en": 0} {
		if got, err := b.Search(t.Context(), query); err != nil || len(got) != found {
			t.Errorf("%q finds %+v, %v, want %d", query, got, err, found)
		}
	}
}

func TestBook_SearchBeginsWithWhatIsComing(t *testing.T) {
	t.Parallel()
	b := bookIn(t.TempDir())
	for title, hour := range map[string]int{"lunch last week": -7 * 24, "lunch next week": 7 * 24, "lunch two days ago": -2 * 24, "lunch in two days": 2 * 24, "a walk": 3 * 24} {
		save(t, b, calendar.Entry{Title: title, Start: today(hour), End: today(hour + 1)})
	}
	found, err := b.Search(t.Context(), "LUNCH")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range found {
		got = append(got, e.Title)
	}
	want(t, got, "lunch in two days", "lunch next week", "lunch two days ago", "lunch last week")
}

func TestBook_SearchSaysWhenItCannotRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	save(t, bookIn(dir), calendar.Entry{Title: "Lunch", Start: today(24), End: today(25)})
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no file of the events in %s: %v", dir, err)
	}
	for _, file := range files {
		if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := bookIn(dir).Search(t.Context(), "lunch"); err == nil {
		t.Errorf("it finds %+v in a file that cannot be read", got)
	}
}

func TestBook_SearchHasAnEnd(t *testing.T) {
	t.Parallel()
	b := bookIn(t.TempDir())
	for hour := range 60 {
		save(t, b, calendar.Entry{Title: "Lunch", Start: today(24 + hour), End: today(25 + hour)})
	}
	if got, err := b.Search(t.Context(), "lunch"); err != nil || len(got) != 50 || !got[49].Start.Equal(today(24+49)) {
		t.Errorf("got %d events, %v", len(got), err)
	}
}

func TestBook_TellsWhatHappensToTheAccounts(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1", eventAt("Standup", 9))
	a := w.open()
	changes, stop := calendar.NewBook(w.dir, a).Changes()
	defer stop()
	add(t, a, "secret-1")
	select {
	case <-changes:
	case <-t.Context().Done():
		t.Error("nobody is told that a calendar was connected")
	}
}

// running has the accounts read, and what is planned done, until the test ends.
func running(t *testing.T, b *calendar.Book, a *calendar.Accounts, do func(calendar.Step)) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	followed, read := make(chan struct{}), make(chan struct{})
	go func() { defer close(followed); b.Follow(ctx, func(_ context.Context, s calendar.Step) { do(s) }) }()
	go func() { defer close(read); a.Run(ctx) }()
	return func() { cancel(); <-followed; <-read }
}

func TestBook_HowOftenTheCalendarsAreRead(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		toMidnight()
		w := newWorld(t)
		s := w.serve("secret-1", eventAt("Review", 72))
		a := w.open()
		of := add(t, a, "secret-1")
		b := calendar.NewBook(w.dir, a)
		defer running(t, b, a, func(calendar.Step) {})()
		// No calendar has to be read for an event of the person's own.
		own := save(t, b, calendar.Entry{Title: "Lunch", Start: today(12), End: today(13)})
		if err := b.Plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: own.ID, Remind: new(0)}, false); err != nil {
			t.Fatal(err)
		}
		during := func(d time.Duration) int {
			before := s.read()
			time.Sleep(d)
			synctest.Wait()
			return s.read() - before
		}
		time.Sleep(90 * time.Minute)
		if n := during(4 * time.Hour); n != 4 {
			t.Errorf("read %d times in 4 hours in which nobody looks", n)
		}
		time.Sleep(10 * time.Minute)
		before := s.read()
		_, stop := b.Changes()
		synctest.Wait()
		if s.read() != before+1 {
			t.Errorf("read %d times when somebody begins to look, want it once", s.read()-before)
		}
		if n := during(time.Hour); n < 10 || n > 12 {
			t.Errorf("read %d times in an hour in which somebody looks", n)
		}
		stop()
		stop() // It counts once.
		if n := during(4 * time.Hour); n < 3 || n > 5 {
			t.Errorf("read %d times in 4 hours after they looked", n)
		}
		planFor(t, b, of, "Review", nil)
		if n := during(4 * time.Hour); n < 3 || n > 5 {
			t.Errorf("read %d times in 4 hours with a plan for the day after tomorrow", n)
		}
		time.Sleep(time.Until(today(0).AddDate(0, 0, 2).Add(12 * time.Hour)))
		if n := during(time.Hour); n < 10 || n > 13 {
			t.Errorf("read %d times in an hour with a plan for the next day", n)
		}
	})
}

// The calendar moves one event and cancels another after they were planned.
func TestBook_RemindsOfWhatTheCalendarSaysNow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		toMidnight()
		w := newWorld(t)
		s := w.serve("secret-1", eventAt("Review", 9), eventAt("Retro", 10))
		a := w.open()
		of := add(t, a, "secret-1")
		b := calendar.NewBook(w.dir, a)
		planFor(t, b, of, "Review", nil)
		planFor(t, b, of, "Retro", nil)
		var got []string
		stop := running(t, b, a, func(s calendar.Step) { got = append(got, time.Now().Format("15:04")+" "+s.Event.Title) })
		time.Sleep(time.Hour)
		moved := eventAt("Review", 9)
		moved.Start, moved.End = today(14), today(15)
		s.set(func(s *service) { s.events["main"] = []calendar.Event{moved} })
		time.Sleep(23 * time.Hour)
		stop()
		want(t, got, "14:00 Review")
	})
}

func TestBook_WhichPlansStay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		read := w.serve("secret-1", eventAt("Yearly", 9), eventAt("Weekly", 10))
		weekly := today(10)
		read.events["main"][1].Occurrence = &weekly
		w.serve("secret-2", eventAt("Hidden", 9))
		lost := w.serve("secret-3", eventAt("Lost", 9))
		a := w.open()
		first, second, third := add(t, a, "secret-1"), add(t, a, "secret-2"), add(t, a, "secret-3")
		b := calendar.NewBook(w.dir, a)
		planFor(t, b, first, "Yearly", nil)
		planFor(t, b, first, "Weekly", &weekly)
		planFor(t, b, second, "Hidden", &weekly)
		planFor(t, b, third, "Lost", &weekly)
		if err := a.Change(second.ID, "", map[string]bool{second.Calendars[0].ID: true}); err != nil {
			t.Fatal(err)
		}
		lost.set(func(s *service) { s.err = problem(calendar.Ended) })
		stop := running(t, b, a, func(calendar.Step) {})

		// All of it comes back at a later time, as one after the other is planned again.
		planned := func() []string {
			t.Helper()
			back := func(uid string) calendar.Event {
				e := eventAt(uid, 48)
				if uid != "Yearly" {
					e.Occurrence = &weekly
				}
				return e
			}
			read.set(func(s *service) { s.events["main"] = []calendar.Event{back("Yearly"), back("Weekly")} })
			lost.set(func(s *service) { s.err, s.events["main"] = nil, []calendar.Event{back("Lost")} })
			w.serve("secret-2", back("Hidden"))
			if err := a.Change(second.ID, "", map[string]bool{second.Calendars[0].ID: false}); err != nil {
				t.Fatal(err)
			}
			reload(t, a)
			_, events, _, err := b.Read(t.Context(), today(0), today(72))
			if err != nil {
				t.Fatal(err)
			}
			var with []string
			for _, e := range events {
				if e.Plan != nil {
					with = append(with, e.Title)
				}
			}
			slices.Sort(with)
			return with
		}
		time.Sleep(32 * 24 * time.Hour)
		synctest.Wait() // for what is read at this moment, which still has what was there before
		want(t, planned(), "Hidden", "Lost", "Yearly")
		stop()
	})
}

// While the list of the accounts cannot be read, nobody knows which events there are.
func TestBook_PlansStayWithoutTheListOfTheAccounts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		first := today(9)
		one := eventAt("Review", 9)
		one.Occurrence = &first
		w.serve("secret-1", one)
		a := w.open()
		planFor(t, calendar.NewBook(w.dir, a), add(t, a, "secret-1"), "Review", &first)
		path := filepath.Join(w.dir, "accounts.json")
		list, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("[{"), 0o600); err != nil {
			t.Fatal(err)
		}
		follow(t, calendar.NewBook(w.dir, w.open()), func() { time.Sleep(32 * 24 * time.Hour) })
		if err := os.WriteFile(path, list, 0o600); err != nil {
			t.Fatal(err)
		}
		_, events, _, err := calendar.NewBook(w.dir, w.open()).Read(t.Context(), first, first.Add(time.Hour))
		if err != nil || len(events) != 1 || events[0].Plan == nil {
			t.Errorf("got %+v, %v", events, err)
		}
	})
}

// What was done is known by the start of the event, whoever asks for the events.
func TestBook_WholeDaysAreThoseOfThisComputer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.serve("secret-1", calendar.Event{UID: "1", Title: "Holiday", AllDay: true, Start: today(0), End: today(24)})
	a := w.open()
	add(t, a, "secret-1")
	_, events, _, err := calendar.NewBook(w.dir, a).Read(t.Context(), today(1).In(time.FixedZone("", 5*3600)), today(2))
	if err != nil || len(events) != 1 || !events[0].Start.Equal(today(0)) {
		t.Errorf("got %+v, %v, want it to begin at %s", events, err, today(0))
	}
}

func TestOwnEvent_HasTheCallThatIsInIt(t *testing.T) {
	t.Parallel()
	b := bookIn(t.TempDir())
	save(t, b, calendar.Entry{Title: "Review", Place: "Room 4", Text: "Or https://meet.example.org/tally.", Start: today(9), End: today(10)})
	_, events, _, err := b.Read(t.Context(), today(0), today(24))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Call != "https://meet.example.org/tally" {
		t.Errorf("got %+v", events)
	}
}
