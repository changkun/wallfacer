// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/schedule"
)

func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// bookIn returns the book in a folder of a person who has connected no calendar.
func bookIn(dir string) *calendar.Book {
	return calendar.NewBook(dir, calendar.NewAccounts(dir, nil, nil))
}

// starts are the events between two times, as the person reads them.
func starts(t *testing.T, b *calendar.Book, from, to string) []string {
	t.Helper()
	_, events, _, err := b.Read(t.Context(), at(t, from), at(t, to))
	if err != nil {
		t.Fatal(err)
	}
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		if e.AllDay {
			got = append(got, e.Start.Format("Mon 2 Jan")+" to "+e.End.Format("Mon 2 Jan")+" "+e.Title)
		} else {
			got = append(got, e.Start.In(berlin).Format("Mon 2 Jan 15:04")+" "+e.Title)
		}
	}
	return got
}

func save(t *testing.T, b *calendar.Book, e calendar.Entry) calendar.Entry {
	t.Helper()
	how := b.Add
	if e.ID != "" {
		how = b.Change
	}
	e, err := how(t.Context(), e)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func want(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestEventsOfOnesOwn(t *testing.T) {
	dir := t.TempDir()
	b := bookIn(dir)
	hour := func(s string) (time.Time, time.Time) { return at(t, s), at(t, s).Add(time.Hour) }

	dentist := calendar.Entry{Title: " Dentist "}
	dentist.Start, dentist.End = hour("2026-12-28T10:00:00+01:00")
	dentist = save(t, b, dentist)
	if dentist.ID == "" || dentist.Title != "Dentist" {
		t.Errorf("saved as %+v", dentist)
	}
	// It is asked for on a Thursday and takes place on Mondays, also after the clock
	// went forward on 28 March 2027.
	planning := calendar.Entry{Title: "Planning", Repeat: &schedule.Daily{At: "09:30", Days: []time.Weekday{1}, Zone: "Europe/Berlin"}}
	planning.Start, planning.End = hour("2026-12-24T09:30:00+01:00")
	planning = save(t, b, planning)
	fair := calendar.Entry{Title: "Fair", AllDay: true, Start: at(t, "2026-12-29T00:00:00+01:00"), End: at(t, "2026-12-31T00:00:00+01:00")}
	save(t, b, fair)
	call := calendar.Entry{Title: "Call back", Start: at(t, "2026-12-30T08:00:00+01:00"), End: at(t, "2026-12-30T08:00:00+01:00")}
	save(t, b, call)

	want(t, starts(t, b, "2026-12-24T00:00:00+01:00", "2027-01-05T00:00:00+01:00"),
		"Mon 28 Dec 09:30 Planning", "Mon 28 Dec 10:00 Dentist", "Tue 29 Dec to Thu 31 Dec Fair", "Wed 30 Dec 08:00 Call back", "Mon 4 Jan 09:30 Planning")
	want(t, starts(t, b, "2026-12-20T00:00:00+01:00", "2026-12-28T09:30:00+01:00"))
	want(t, starts(t, b, "2027-03-22T00:00:00+01:00", "2027-03-30T00:00:00+02:00"), "Mon 22 Mar 09:30 Planning", "Mon 29 Mar 09:30 Planning")
	want(t, starts(t, b, "2026-12-28T10:15:00+01:00", "2026-12-28T10:16:00+01:00"), "Mon 28 Dec 09:30 Planning", "Mon 28 Dec 10:00 Dentist")
	want(t, starts(t, b, "2026-12-30T08:00:00+01:00", "2026-12-30T08:01:00+01:00"), "Tue 29 Dec to Thu 31 Dec Fair", "Wed 30 Dec 08:00 Call back")

	// One occurrence is taken out, and stays out when the title changes.
	if err := b.Remove(planning.ID, new(at(t, "2027-01-04T08:30:00Z"))); err != nil {
		t.Fatal(err)
	}
	planning.Title, planning.Until = "Weekly planning", new(at(t, "2027-01-11T23:59:00+01:00"))
	save(t, b, planning)
	b = bookIn(dir) // the server starts again
	want(t, starts(t, b, "2026-12-31T12:00:00+01:00", "2027-02-01T00:00:00+01:00"), "Mon 11 Jan 09:30 Weekly planning")

	if err := b.Remove(planning.ID, nil); err != nil {
		t.Fatal(err)
	}
	want(t, starts(t, b, "2026-12-31T12:00:00+01:00", "2027-02-01T00:00:00+01:00"))
	if err := b.Remove(planning.ID, nil); !errors.Is(err, calendar.ErrNoSuchEntry) {
		t.Errorf("an event that is gone is removed again: %v", err)
	}
}

func TestEntryIsRefused(t *testing.T) {
	b := bookIn(t.TempDir())
	now := time.Now()
	for name, c := range map[string]struct {
		entry calendar.Entry
		err   error
	}{
		"no title":           {calendar.Entry{ID: "x", Title: " ", Start: now, End: now}, calendar.ErrNoTitle},
		"no time":            {calendar.Entry{ID: "x", Title: "a"}, calendar.ErrEndsEarly},
		"ends early":         {calendar.Entry{ID: "x", Title: "a", Start: now, End: now.Add(-1)}, calendar.ErrEndsEarly},
		"a day of no length": {calendar.Entry{ID: "x", Title: "a", Start: now, End: now, AllDay: true}, calendar.ErrEndsEarly},
		"no such time":       {calendar.Entry{ID: "x", Title: "a", Start: now, End: now, Repeat: &schedule.Daily{At: "9", Zone: "UTC"}}, calendar.ErrBadRepeat},
		"new":                {calendar.Entry{Title: "a", Start: now, End: now}, calendar.ErrNoSuchEntry},
		"unknown":            {calendar.Entry{ID: "x", Title: "a", Start: now, End: now}, calendar.ErrNoSuchEntry},
	} {
		if _, err := b.Change(t.Context(), c.entry); !errors.Is(err, c.err) {
			t.Errorf("%s: %v, want %v", name, err, c.err)
		}
	}
	if _, err := b.Add(t.Context(), calendar.Entry{Title: " ", Start: now, End: now}); !errors.Is(err, calendar.ErrNoTitle) {
		t.Errorf("a new one without a title: %v", err)
	}
	// The console names a new event for calendars that take a name.
	if e, err := b.Add(t.Context(), calendar.Entry{ID: "x", Title: "a", Start: now, End: now}); err != nil || e.ID == "x" {
		t.Errorf("a new one with an ID is %+v, %v", e, err)
	}
}

// A file that cannot be read is not taken for an empty one and written over.
func TestDamagedFileIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "own.json")
	if err := os.WriteFile(path, []byte(`[{"id":`), 0o600); err != nil {
		t.Fatal(err)
	}
	b := bookIn(dir)
	if _, err := b.Add(t.Context(), calendar.Entry{Title: "a", Start: time.Now(), End: time.Now()}); err == nil {
		t.Error("an event is saved over a file that cannot be read")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != `[{"id":` {
		t.Errorf("the file has %q, %v", raw, err)
	}
}

// follow runs fn beside what follows the plans of b, and returns what was done, and
// when, by the clock of the bubble in UTC.
func follow(t *testing.T, b *calendar.Book, fn func()) []string {
	t.Helper()
	var done []string
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		b.Follow(ctx, func(_ context.Context, s calendar.Step) {
			done = append(done, time.Now().UTC().Format("Mon 15:04")+" "+string(s.Action)+" "+s.Event.Title)
		})
	}()
	synctest.Wait()
	fn()
	synctest.Wait()
	stop()
	<-ended
	return done
}

// In a bubble it is midnight in UTC, on Saturday 1 January 2000.
func TestRemindersComeOnceAndInTime(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		b := bookIn(dir)
		now := time.Now().UTC()
		standup := save(t, b, calendar.Entry{
			Title: "Standup", Start: now, End: now.Add(15 * time.Minute),
			Repeat: &schedule.Daily{At: "09:00", Days: []time.Weekday{1, 2, 3, 4, 5}, Zone: "UTC"},
		})
		dentist := save(t, b, calendar.Entry{Title: "Dentist", Start: now.Add(30 * time.Hour), End: now.Add(31 * time.Hour)})
		save(t, b, calendar.Entry{Title: "Nothing planned", Start: now.Add(30 * time.Hour), End: now.Add(31 * time.Hour)})
		plan := func(p calendar.Plan) {
			t.Helper()
			if err := b.Plan(p, false); err != nil {
				t.Fatal(err)
			}
		}
		plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: standup.ID, Remind: new(10)})

		got := follow(t, b, func() {
			time.Sleep(time.Hour)
			plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: dentist.ID, Remind: new(60)})
			// Of Tuesday nothing is wanted, and on Wednesday it is earlier.
			plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: standup.ID, Occurrence: new(at(t, "2000-01-04T09:00:00Z"))})
			plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: standup.ID, Occurrence: new(at(t, "2000-01-05T09:00:00Z")), Remind: new(30)})
			time.Sleep(7 * 24 * time.Hour)
		})
		want(t, got, "Sun 05:00 remind Dentist", "Mon 08:50 remind Standup", "Wed 08:30 remind Standup", "Thu 08:50 remind Standup", "Fri 08:50 remind Standup")

		// The server starts again: nothing is repeated.
		time.Sleep(time.Until(at(t, "2000-01-10T08:55:00Z")))
		b = bookIn(dir)
		got = follow(t, b, func() { time.Sleep(time.Hour) })
		want(t, got, "Mon 08:55 remind Standup") // It was off at 8:50, and the event has not begun.
		b = bookIn(dir)
		want(t, follow(t, b, func() { time.Sleep(time.Hour) }))

		// It was off until long after the start.
		time.Sleep(time.Until(at(t, "2000-01-11T09:05:00Z")))
		b = bookIn(dir)
		want(t, follow(t, b, func() { time.Sleep(time.Hour) }))
	})
}

func TestWhatHappensAtAnEvent(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		b := bookIn(dir)
		midnight := time.Now().UTC()
		made := func(title string, from, to time.Duration, allDay bool) calendar.Plan {
			e := save(t, b, calendar.Entry{Title: title, Start: midnight.Add(from), End: midnight.Add(to), AllDay: allDay})
			return calendar.Plan{Calendar: calendar.OwnCalendar, UID: e.ID, Prepare: true, Notes: true, WriteUp: true, Task: "Do it."}
		}
		plan := func(p calendar.Plan, allDay bool) {
			t.Helper()
			if err := b.Plan(p, allDay); err != nil {
				t.Fatal(err)
			}
		}
		planning := made("Planning", 10*time.Hour, 11*time.Hour, false)
		planning.Remind = new(0) // which the message about the note says already
		plan(planning, false)
		plan(made("Fair", 24*time.Hour, 48*time.Hour, true), true)
		plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: made("Blank", 10*time.Hour, 11*time.Hour, false).UID, Task: " \n"}, false)
		// The whole day is the one of this computer.
		fair := func(hour, minute int, what string) string {
			return time.Date(2000, 1, 2, hour, minute, 0, 0, time.Local).UTC().Format("Mon 15:04") + " " + what + " Fair"
		}
		want(t, follow(t, b, func() { time.Sleep(3 * 24 * time.Hour) }),
			"Sat 09:40 prepare Planning", "Sat 10:00 notes Planning", "Sat 10:00 task Planning", "Sat 11:05 write_up Planning",
			fair(8, 40, "prepare"), fair(9, 0, "notes"), fair(9, 0, "task"), fair(24, 0, "write_up"))

		// The computer was closed from before the event until after it. What is of use is
		// made up for.
		midnight = time.Now().UTC()
		plan(made("Slept over", 10*time.Hour, 10*time.Hour+15*time.Minute, false), false)
		time.Sleep(10*time.Hour + 40*time.Minute)
		want(t, follow(t, bookIn(dir), func() {}), "Tue 10:40 task Slept over", "Tue 10:40 write_up Slept over")

		// It is planned while the event goes on. Nobody expects a task at once.
		midnight = time.Now().UTC()
		b = bookIn(dir)
		late := made("Planned late", -30*time.Minute, 30*time.Minute, false)
		want(t, follow(t, b, func() { plan(late, false); time.Sleep(time.Hour) }), "Tue 10:40 notes Planned late", "Tue 11:15 write_up Planned late")
	})
}

func TestPlanForTheSeriesCountsForEachOfIt(t *testing.T) {
	b := bookIn(t.TempDir())
	monday := at(t, "2027-01-04T09:00:00Z")
	e := save(t, b, calendar.Entry{Title: "Standup", Start: monday, End: monday.Add(time.Hour), Repeat: &schedule.Daily{At: "09:00", Zone: "UTC"}})
	for _, p := range []calendar.Plan{{Occurrence: &monday, Remind: new(30)}, {Remind: new(5)}} {
		p.Calendar, p.UID = calendar.OwnCalendar, e.ID
		if err := b.Plan(p, false); err != nil {
			t.Fatal(err)
		}
	}
	_, events, _, err := b.Read(t.Context(), monday, monday.AddDate(0, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.Plan == nil || e.Plan.Remind == nil || *e.Plan.Remind != 5 {
			t.Errorf("on %s is planned %+v", e.Start, e.Plan)
		}
	}
}

// What was said of one day of a series holds also when the series moves to another time.
func TestMovedSeriesKeepsWhatWasSaidOfADay(t *testing.T) {
	b := bookIn(t.TempDir())
	day := func(d, hour, minute int) time.Time { return time.Date(2027, 1, d, hour, minute, 0, 0, time.UTC) }
	e := save(t, b, calendar.Entry{Title: "Standup", Start: day(4, 9, 0), End: day(4, 10, 0), Repeat: &schedule.Daily{At: "09:00", Zone: "UTC"}})
	for _, p := range []calendar.Plan{{Remind: new(5)}, {Occurrence: new(day(6, 9, 0)), Remind: new(30)}} {
		p.Calendar, p.UID = calendar.OwnCalendar, e.ID
		if err := b.Plan(p, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Remove(e.ID, new(day(5, 9, 0))); err != nil {
		t.Fatal(err)
	}
	e.Start, e.End, e.Repeat.At = day(4, 9, 30), day(4, 10, 30), "09:30"
	save(t, b, e)

	_, events, _, err := b.Read(t.Context(), day(4, 9, 0), day(7, 12, 0))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		got = append(got, fmt.Sprintf("%s, %d minutes before", e.Start.UTC().Format("Mon 15:04"), *e.Plan.Remind))
	}
	want(t, got, "Mon 09:30, 5 minutes before", "Wed 09:30, 30 minutes before", "Thu 09:30, 5 minutes before")
}

func TestMovedEventIsRemindedOfAgain(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		b := bookIn(dir)
		now := time.Now().UTC()
		e := save(t, b, calendar.Entry{Title: "Review", Start: now.Add(2 * time.Hour), End: now.Add(3 * time.Hour)})
		if err := b.Plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: e.ID, Remind: new(0)}, false); err != nil {
			t.Fatal(err)
		}
		got := follow(t, b, func() {
			time.Sleep(2*time.Hour + time.Minute)
			e.Start, e.End = now.Add(5*time.Hour), now.Add(6*time.Hour)
			save(t, b, e)
			time.Sleep(4 * time.Hour)
			e.Start, e.End = now.Add(9*time.Hour), now.Add(10*time.Hour)
			save(t, b, e)
			if err := b.Remove(e.ID, nil); err != nil {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Hour)
		})
		want(t, got, "Sat 02:00 remind Review", "Sat 05:00 remind Review")
	})
}

// A full disk makes no reminder come again and again.
func TestReminderComesOnceWhenItCannotBeNoted(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "calendars")
	synctest.Test(t, func(t *testing.T) {
		b := bookIn(dir)
		now := time.Now()
		for _, title := range []string{"Review", "Lunch"} {
			e := save(t, b, calendar.Entry{Title: title, Start: now.Add(time.Minute), End: now.Add(time.Hour)})
			if err := b.Plan(calendar.Plan{Calendar: calendar.OwnCalendar, UID: e.ID, Remind: new(0)}, false); err != nil {
				t.Fatal(err)
			}
		}
		got := follow(t, b, func() {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dir, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			time.Sleep(2 * time.Minute)
			// It looks again, because something was to change.
			if err := b.ForgetWorkspace("w"); err == nil {
				t.Error("the plans are saved in a folder that is none")
			}
			time.Sleep(time.Minute)
		})
		want(t, got, "Sat 00:01 remind Lunch", "Sat 00:01 remind Review")
	})
}

func TestPlans(t *testing.T) {
	b := bookIn(t.TempDir())
	now := time.Now()
	e := save(t, b, calendar.Entry{Title: "Review", Start: now, End: now.Add(time.Hour)})
	planned := func() *calendar.Plan {
		t.Helper()
		_, events, _, err := b.Read(t.Context(), now.Add(-time.Minute), now.Add(time.Minute))
		if err != nil || len(events) != 1 {
			t.Fatalf("%d events, %v", len(events), err)
		}
		return events[0].Plan
	}
	plan := calendar.Plan{Calendar: calendar.OwnCalendar, UID: e.ID, Workspace: "w1", Remind: new(10)}
	if err := b.Plan(plan, false); err != nil {
		t.Fatal(err)
	}
	if got := planned(); got == nil || *got.Remind != 10 || got.Workspace != "w1" {
		t.Errorf("planned is %+v", got)
	}
	plan.Remind = new(5)
	if err := b.Plan(plan, false); err != nil || *planned().Remind != 5 {
		t.Errorf("after a change: %+v, %v", planned(), err)
	}
	if err := b.ForgetWorkspace("w2"); err != nil || planned() == nil {
		t.Errorf("the plan went with another workspace: %v", err)
	}
	if err := b.ForgetWorkspace("w1"); err != nil || planned() != nil {
		t.Errorf("the plan of a deleted workspace is still there: %v", err)
	}
	for minutes, allDay := range map[int]bool{-1: false, 7*24*60 + 1: true, -24 * 60: true} {
		if err := b.Plan(calendar.Plan{Remind: &minutes}, allDay); !errors.Is(err, calendar.ErrBadReminder) {
			t.Errorf("a reminder of %d minutes is taken: %v", minutes, err)
		}
	}
	if err := b.Plan(calendar.Plan{Calendar: "x", UID: "y", Remind: new(-540)}, true); err != nil {
		t.Errorf("nine in the morning of a whole day is refused: %v", err)
	}
}
