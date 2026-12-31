// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package google_test

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/google"
	"latere.ai/x/wallfacer/internal/calendar/google/googletest"
	"latere.ai/x/wallfacer/internal/schedule"
)

const ana = "ana@example.com"

// writing returns the calendars of a person who has allowed changes.
func writing(t *testing.T) (*googletest.Server, *google.Calendars) {
	t.Helper()
	g := googletest.New(t)
	c, _ := connectedFor(t, g, calendar.Want{Changes: true})
	return g, c
}

func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// starts returns when the events with a title begin in the week after 28 December 2026,
// which is a Monday.
func starts(t *testing.T, c *google.Calendars, title string) []string {
	t.Helper()
	from := at(t, "2026-12-28T00:00:00Z")
	events, err := c.Events(t.Context(), ana, from, from.AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, e := range events {
		if e.Title == title {
			all = append(all, e.Start.Format("Mon 15:04"))
		}
	}
	return all
}

func wantIs(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func wantError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}

func TestSignIn_ForChanges(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	var asked url.Values
	grant, err := google.SignIn(t.Context(), g.Service, g.App, calendar.Want{Changes: true, Of: ana}, func(address string) {
		if u, err := url.Parse(address); err == nil {
			asked = u.Query()
		}
		g.Browse(t, address)
	})
	if err != nil {
		t.Fatal(err)
	}
	// The right to read stays, or the calendars of others would be gone.
	wantIs(t, "scopes", strings.Fields(asked.Get("scope")), []string{
		"https://www.googleapis.com/auth/calendar.calendarlist.readonly", "https://www.googleapis.com/auth/calendar.events.readonly",
		"https://www.googleapis.com/auth/calendar.events.owned",
	})
	wantIs(t, "account", asked.Get("login_hint"), ana)
	k := kept(grant)
	calendars, err := google.New(g.Service, &k).Calendars(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !calendars[0].Writable || calendars[0].OnlyRead {
		t.Errorf("got %+v, want one that can be written to", calendars[0])
	}
}

// Google has a check mark for each right.
func TestSignIn_ForChangesThatAreNotAllowed(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	g.Leaves = "events.owned"
	c, _ := connectedFor(t, g, calendar.Want{Changes: true})
	calendars, err := c.Calendars(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if calendars[0].Writable || !calendars[0].OnlyRead {
		t.Errorf("got %+v, want one that is only read", calendars[0])
	}
}

func TestAdd(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	made, err := c.Add(t.Context(), ana, calendar.Entry{
		ID: "0123456789abcdef", Title: "Dentist", Place: "Main Street 1", Text: "Bring the card.",
		Start: at(t, "2026-12-29T14:00:00+01:00"), End: at(t, "2026-12-29T14:45:00+01:00"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if made.ID != "0123456789abcdef" || made.UID != "0123456789abcdef@google.com" || made.Version == "" || made.Title != "Dentist" ||
		made.Place != "Main Street 1" || made.Text != "Bring the card." || !made.Start.Equal(at(t, "2026-12-29T13:00:00Z")) || made.Repeat != nil {
		t.Errorf("got %+v", made)
	}
	wantIs(t, "times", starts(t, c, "Dentist"), []string{"Tue 13:00"})
	wantIs(t, "mails", g.Mails(), 0)

	// Without an ID that Google takes, it gets one.
	if made, err = c.Add(t.Context(), ana, calendar.Entry{ID: "NOT ONE", Title: "Lunch", Start: at(t, "2026-12-29T12:00:00Z"), End: at(t, "2026-12-29T13:00:00Z")}); err != nil || made.ID == "" {
		t.Errorf("got %+v, %v", made, err)
	}
}

func TestAdd_TwiceMakesOneEvent(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	e := calendar.Entry{ID: "0123456789abcdef", Title: "Dentist", Start: at(t, "2026-12-29T14:00:00Z"), End: at(t, "2026-12-29T15:00:00Z")}
	g.LoseAnswers(true)
	_, err := c.Add(t.Context(), ana, e)
	wantError(t, err, calendar.ErrUnknown)
	wantIs(t, "requests to add it", count(g, "POST /calendars/ana@example.com/events?sendUpdates=none"), 1)

	g.LoseAnswers(false)
	e.Title, e.Start = "Dentist, at last", at(t, "2026-12-29T14:30:00Z")
	made, err := c.Add(t.Context(), ana, e)
	if err != nil || made.UID != "0123456789abcdef@google.com" {
		t.Fatalf("got %+v, %v", made, err)
	}
	wantIs(t, "the first", starts(t, c, "Dentist"), []string(nil))
	wantIs(t, "the second", starts(t, c, "Dentist, at last"), []string{"Tue 14:30"})

	// It was deleted in the meantime, and does not come back.
	if err := c.Remove(t.Context(), ana, made.ID, made.Version); err != nil {
		t.Fatal(err)
	}
	_, err = c.Add(t.Context(), ana, e)
	wantError(t, err, calendar.ErrNoSuchEntry)
}

func TestSeries(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	const berlin = "Europe/Berlin"
	workdays := []time.Weekday{time.Friday, time.Monday, time.Wednesday}
	made, err := c.Add(t.Context(), ana, calendar.Entry{
		ID: "series0", Title: "Standup", Start: at(t, "2026-12-28T09:00:00+01:00"), End: at(t, "2026-12-28T09:15:00+01:00"),
		Repeat: &schedule.Daily{At: "09:00", Days: workdays, Zone: berlin}, Until: new(at(t, "2027-03-31T23:59:00+02:00")),
	})
	if err != nil {
		t.Fatal(err)
	}
	wantIs(t, "rule", g.Event(t, ana, "series0")["recurrence"], []any{"RRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;UNTIL=20270331T215900Z"})
	wantIs(t, "repeat", *made.Repeat, schedule.Daily{At: "09:00", Days: []time.Weekday{time.Monday, time.Wednesday, time.Friday}, Zone: berlin})
	if !made.Until.Equal(at(t, "2027-03-31T23:59:00+02:00")) {
		t.Errorf("until = %v", made.Until)
	}
	wantIs(t, "times", starts(t, c, "Standup"), []string{"Mon 08:00", "Wed 08:00", "Fri 08:00"})

	// One of them alone, which knows no series.
	from := at(t, "2026-12-28T00:00:00Z")
	events, err := c.Events(t.Context(), ana, from, from.AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	one, err := c.Load(t.Context(), ana, events[1].ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if one.Repeat != nil || one.Occurrence == nil || !one.Occurrence.Equal(at(t, "2026-12-30T08:00:00Z")) || one.UID != made.UID {
		t.Errorf("got %+v", one)
	}
	one.Start, one.End = at(t, "2026-12-30T10:00:00Z"), at(t, "2026-12-30T10:30:00Z")
	one.Repeat = &schedule.Daily{At: "10:00", Zone: "UTC"} // which one alone cannot have
	if _, one, err = c.Change(t.Context(), ana, one); err != nil {
		t.Fatal(err)
	}
	if !one.Occurrence.Equal(at(t, "2026-12-30T08:00:00Z")) || one.Repeat != nil {
		t.Errorf("got %+v after it was moved", one)
	}
	wantIs(t, "times", starts(t, c, "Standup"), []string{"Mon 08:00", "Wed 10:00", "Fri 08:00"})

	// And one that takes place no more.
	friday, err := c.Load(t.Context(), ana, events[2].ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Remove(t.Context(), ana, friday.ID, friday.Version); err != nil {
		t.Fatal(err)
	}
	wantIs(t, "times", starts(t, c, "Standup"), []string{"Mon 08:00", "Wed 10:00"})
	_, err = c.Load(t.Context(), ana, friday.ID, false)
	wantError(t, err, calendar.ErrNoSuchEntry)

	// All of it.
	all, err := c.Load(t.Context(), ana, events[0].ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if all.ID != "series0" || all.Occurrence != nil || all.Repeat == nil {
		t.Errorf("got %+v, want the series", all)
	}
	if err := c.Remove(t.Context(), ana, all.ID, all.Version); err != nil {
		t.Fatal(err)
	}
	wantIs(t, "times", starts(t, c, "Standup"), []string{"Wed 10:00"}) // The stand-in keeps the one that was moved.
	wantIs(t, "mails", g.Mails(), 0)
}

// series has an event that was made in Google.
func series(recurrence string) string {
	return `{"id":"theirs","iCalUID":"theirs@google.com","status":"confirmed","summary":"Yoga","description":"<b>Mat</b> &amp; towel",
		"start":{"dateTime":"2026-12-29T18:00:00+01:00","timeZone":"Europe/Berlin"},"end":{"dateTime":"2026-12-29T19:00:00+01:00","timeZone":"Europe/Berlin"},
		"organizer":{"email":"ana@example.com","self":true},"recurrence":[` + recurrence + `]}`
}

func TestLoad_HowASeriesRepeats(t *testing.T) {
	t.Parallel()
	for rule, want := range map[string][]time.Weekday{
		`"RRULE:FREQ=DAILY"`:  nil,
		`"RRULE:FREQ=WEEKLY"`: {time.Tuesday},
		`"RRULE:FREQ=WEEKLY;WKST=MO;INTERVAL=1;BYDAY=TH,TU"`:                       {time.Thursday, time.Tuesday},
		`"EXDATE;TZID=Europe/Berlin:20270105T180000","RRULE:FREQ=WEEKLY;BYDAY=TU"`: {time.Tuesday},
	} {
		g, c := writing(t)
		g.SetEvents(ana, series(rule))
		e, err := c.Load(t.Context(), ana, "theirs", true)
		if err != nil {
			t.Fatal(err)
		}
		if e.OtherRepeat || e.Repeat == nil || !slices.Equal(e.Repeat.Days, want) || e.Repeat.At != "18:00" || e.Repeat.Zone != "Europe/Berlin" {
			t.Errorf("%s: got %+v", rule, e)
		}
	}
	for _, rule := range []string{
		`"RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU"`, `"RRULE:FREQ=MONTHLY;BYDAY=5TU"`, `"RRULE:FREQ=WEEKLY;COUNT=9"`, `"RRULE:FREQ=DAILY;BYDAY=2TU"`,
		`"RRULE:FREQ=WEEKLY;BYDAY=TU","RDATE;TZID=Europe/Berlin:20270102T180000"`, `"RRULE:FREQ=WEEKLY;BYDAY=TU","RRULE:FREQ=DAILY"`,
		`"RRULE:FREQ=WEEKLY;UNTIL=soon"`, `"RRULE:FREQ=WEEKLY;BYDAY=FR"`, // which it does not begin on
	} {
		g, c := writing(t)
		g.SetEvents(ana, series(`"RRULE:FREQ=DAILY"`))
		g.Edit(t, ana, "theirs", map[string]any{"recurrence": lines(rule)})
		e, err := c.Load(t.Context(), ana, "theirs", true)
		if err != nil {
			t.Fatal(err)
		}
		if !e.OtherRepeat || e.Repeat != nil {
			t.Errorf("%s: got %+v, want a series of another kind", rule, e)
		}

		// Its rule stays when something else is changed, and the text with its markup.
		e.Title, e.Start, e.End = "Pilates", e.Start.Add(time.Hour), e.End.Add(time.Hour)
		if _, _, err := c.Change(t.Context(), ana, e); err != nil {
			t.Fatal(err)
		}
		now := g.Event(t, ana, "theirs")
		wantIs(t, "rule", now["recurrence"], lines(rule))
		wantIs(t, "title", now["summary"], "Pilates")
		wantIs(t, "text", now["description"], "<b>Mat</b> &amp; towel")
		wantIs(t, "start", now["start"], map[string]any{"dateTime": "2026-12-29T18:00:00Z", "timeZone": "Europe/Berlin"})
	}
}

// lines returns the values of a list in JSON.
func lines(list string) any {
	var all []any
	for line := range strings.SplitSeq(list, `","`) {
		all = append(all, strings.Trim(line, `"`))
	}
	return all
}

func TestChange_OnlyWhatIsDifferent(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	const taken = `"RRULE:FREQ=WEEKLY;BYDAY=TU;UNTIL=20270629T215959Z","EXDATE;TZID=Europe/Berlin:20270105T180000"`
	g.SetEvents(ana, series(taken))
	load := func() calendar.Entry {
		e, err := c.Load(t.Context(), ana, "theirs", true)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := load()
	wantIs(t, "text", e.Text, "Mat & towel")
	before := len(g.Requests())
	// The form has only the day of the end, in the zone of the browser.
	e.Until = new(at(t, "2027-06-29T23:59:00+02:00"))
	if _, _, err := c.Change(t.Context(), ana, e); err != nil {
		t.Fatal(err)
	}
	wantIs(t, "requests without a change", g.Requests()[before:], []string{"/calendars/ana@example.com/events/theirs?"})

	e.Repeat.Days, e.Text = []time.Weekday{time.Tuesday, time.Friday}, "Towel"
	if _, _, err := c.Change(t.Context(), ana, e); err != nil {
		t.Fatal(err)
	}
	now := g.Event(t, ana, "theirs")
	wantIs(t, "rule", now["recurrence"], []any{"RRULE:FREQ=WEEKLY;BYDAY=TU,FR;UNTIL=20270629T215900Z", "EXDATE;TZID=Europe/Berlin:20270105T180000"})
	wantIs(t, "text", now["description"], "Towel")

	// The dates that were taken out are times, which a series of whole days cannot have.
	e = load()
	e.AllDay, e.Start, e.End = true, at(t, "2026-12-29T00:00:00+01:00"), at(t, "2026-12-30T00:00:00+01:00")
	e.Repeat.At = "00:00"
	if _, _, err := c.Change(t.Context(), ana, e); err != nil {
		t.Fatal(err)
	}
	wantIs(t, "rule", g.Event(t, ana, "theirs")["recurrence"], []any{"RRULE:FREQ=WEEKLY;BYDAY=TU,FR;UNTIL=20270629"})
	e = load()
	wantIs(t, "days", e.Repeat.Days, []time.Weekday{time.Tuesday, time.Friday})
	wantIs(t, "until", e.Until.In(time.Local).Format(time.DateOnly), "2027-06-29")

	// A series can end, and an event become one of whole days and back.
	g.SetEvents(ana, series(taken))
	e = load()
	e.Repeat, e.Until = nil, nil
	if _, e, err := c.Change(t.Context(), ana, e); err != nil || e.Repeat != nil || g.Event(t, ana, "theirs")["recurrence"] != nil {
		t.Errorf("got %+v, %v, want an event that takes place once", e, err)
	}
	e = load()
	e.AllDay, e.Start, e.End = true, at(t, "2026-12-29T00:00:00+01:00"), at(t, "2026-12-31T00:00:00+01:00")
	if _, e, err := c.Change(t.Context(), ana, e); err != nil || !e.AllDay || !e.Start.Equal(at(t, "2026-12-29T00:00:00Z")) || !e.End.Equal(at(t, "2026-12-31T00:00:00Z")) {
		t.Errorf("got %+v, %v, want two whole days", e, err)
	}
	wantIs(t, "start", g.Event(t, ana, "theirs")["start"], map[string]any{"date": "2026-12-29"})
	e = load()
	e.Repeat, e.Until = &schedule.Daily{At: "00:00", Zone: "Europe/Berlin"}, new(at(t, "2027-01-31T23:59:00+01:00"))
	if _, e, err := c.Change(t.Context(), ana, e); err != nil || e.Repeat == nil || len(e.Repeat.Days) != 0 || e.Until.In(time.Local).Format(time.DateOnly) != "2027-01-31" {
		t.Errorf("got %+v, %v, want one on every day", e, err)
	}
	wantIs(t, "rule", g.Event(t, ana, "theirs")["recurrence"], []any{"RRULE:FREQ=DAILY;UNTIL=20270131"})
	e = load()
	e.AllDay, e.Repeat, e.Until, e.Start, e.End = false, nil, nil, at(t, "2026-12-29T18:00:00Z"), at(t, "2026-12-29T19:00:00Z")
	if _, e, err := c.Change(t.Context(), ana, e); err != nil || e.AllDay || e.Repeat != nil {
		t.Errorf("got %+v, %v, want an event with a time", e, err)
	}
	wantIs(t, "start", g.Event(t, ana, "theirs")["start"], map[string]any{"dateTime": "2026-12-29T18:00:00Z"})
}

// Google does not ask for the zone of an event that takes place once, and has it only
// sometimes.
func TestChange_AnEventBecomesASeries(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	e, err := c.Add(t.Context(), ana, calendar.Entry{ID: "once0", Title: "Yoga", Start: at(t, "2026-12-29T18:00:00Z"), End: at(t, "2026-12-29T19:00:00Z")})
	if err != nil {
		t.Fatal(err)
	}
	e.Repeat = &schedule.Daily{At: "19:00", Days: []time.Weekday{time.Tuesday}, Zone: "Europe/Berlin"}
	if _, e, err = c.Change(t.Context(), ana, e); err != nil {
		t.Fatal(err)
	}
	if e.Repeat == nil || e.Repeat.At != "19:00" || e.Repeat.Zone != "Europe/Berlin" {
		t.Errorf("got %+v", e)
	}
	wantIs(t, "id", g.Event(t, ana, "once0")["id"], "once0")
}

func TestChange_WhatWasChangedElsewhere(t *testing.T) {
	t.Parallel()
	for name, meanwhile := range map[string]func(g *googletest.Server){
		// Before it is looked at again, and just after.
		"before": func(g *googletest.Server) { g.Edit(t, ana, "theirs", map[string]any{"summary": "Theirs"}) },
		"while it is written": func(g *googletest.Server) {
			g.Refuse(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("If-Match") != "" {
					r.Header.Set("If-Match", `"the one of a moment ago"`)
				}
				g.Pass(w, r)
			})
		},
	} {
		g, c := writing(t)
		g.SetEvents(ana, series(`"RRULE:FREQ=DAILY"`))
		e, err := c.Load(t.Context(), ana, "theirs", true)
		if err != nil {
			t.Fatal(err)
		}
		meanwhile(g)
		e.Title = "Mine"
		if _, _, err := c.Change(t.Context(), ana, e); !errors.Is(err, calendar.ErrChanged) {
			t.Errorf("%s: got %v, want a conflict", name, err)
		}
		if err := c.Remove(t.Context(), ana, e.ID, e.Version); !errors.Is(err, calendar.ErrChanged) {
			t.Errorf("%s: got %v, want a conflict", name, err)
		}
		if title := g.Event(t, ana, "theirs")["summary"]; title == "Mine" {
			t.Errorf("%s: it was written over", name)
		}
	}
}

func TestChange_NotWhatHasOthersInIt(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	event := func(id, more string) string {
		return `{"id":"` + id + `","iCalUID":"` + id + `","summary":"` + id + `","start":{"dateTime":"2026-12-29T18:00:00Z"},"end":{"dateTime":"2026-12-29T19:00:00Z"}` + more + `}`
	}
	const own = `,"organizer":{"email":"ana@example.com","self":true}`
	g.SetEvents(ana,
		event("free", own+`,"attendees":[{"email":"ana@example.com","self":true}]`),
		event("guests", own+`,"attendees":[{"email":"ana@example.com","self":true},{"email":"bo@example.com"}]`),
		event("room", own+`,"attendees":[{"email":"r4@example.com","resource":true}]`),
		event("many", own+`,"attendeesOmitted":true`),
		event("invited", `,"organizer":{"email":"bo@example.com"}`),
		event("birthday", own+`,"eventType":"birthday"`),
		event("locked", own+`,"locked":true`))
	from := at(t, "2026-12-28T00:00:00Z")
	events, err := c.Events(t.Context(), ana, from, from.AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]calendar.Fixed{}
	for _, e := range events {
		got[e.Title] = e.Fixed
		if (e.ID != "") != (e.Fixed == "") {
			t.Errorf("%s has the ID %q", e.Title, e.ID)
		}
		loaded, err := c.Load(t.Context(), ana, e.Title, true)
		if e.Fixed == "" {
			if err != nil || loaded.Title != "free" {
				t.Errorf("got %+v, %v", loaded, err)
			}
			continue
		}
		wantError(t, err, calendar.ErrFixed)
		wantError(t, c.Remove(t.Context(), ana, e.Title, ""), calendar.ErrFixed)
	}
	wantIs(t, "events", got, map[string]calendar.Fixed{
		"free": "", "guests": calendar.WithOthers, "room": calendar.WithOthers, "many": calendar.WithOthers, "invited": calendar.WithOthers,
		"birthday": calendar.SpecialKind, "locked": calendar.SpecialKind,
	})
}

func TestChange_Refused(t *testing.T) {
	t.Parallel()
	for reason, c := range map[string]struct {
		status int
		err    error
		code   calendar.ProblemCode
	}{
		"requiredAccessLevel": {status: http.StatusForbidden, err: calendar.ErrOnlyRead},
		"rateLimitExceeded":   {status: http.StatusForbidden, code: calendar.Limited},
		"accessNotConfigured": {status: http.StatusForbidden, code: calendar.APIOff},
		"backendError":        {status: http.StatusServiceUnavailable, err: calendar.ErrUnknown},
		"deleted":             {status: http.StatusGone, err: calendar.ErrNoSuchEntry},
		"invalid":             {status: http.StatusBadRequest, code: calendar.Failed},
	} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()
			g, cal := writing(t)
			g.SetEvents(ana, series(`"RRULE:FREQ=DAILY"`))
			e, err := cal.Load(t.Context(), ana, "theirs", true)
			if err != nil {
				t.Fatal(err)
			}
			g.Refuse(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					g.Pass(w, r)
					return
				}
				googletest.Fail(w, c.status, reason)
			})
			e.Title = "Pilates"
			before := len(g.Requests())
			_, _, err = cal.Change(t.Context(), ana, e)
			if c.err != nil {
				wantError(t, err, c.err)
			} else {
				wantProblem(t, err, c.code)
				if errors.Is(err, calendar.ErrUnknown) || errors.Is(err, calendar.ErrOnlyRead) {
					t.Errorf("got %v, which says something else", err)
				}
			}
			wantIs(t, "requests", len(g.Requests())-before, 2) // It is not tried again.
		})
	}
}

func TestChange_WithoutTheRight(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	c, _ := connected(t, g)
	_, err := c.Add(t.Context(), ana, calendar.Entry{Title: "Dentist", Start: at(t, "2026-12-29T14:00:00Z"), End: at(t, "2026-12-29T15:00:00Z")})
	wantError(t, err, calendar.ErrOnlyRead)

	g.SetEvents(ana, series(`"RRULE:FREQ=DAILY"`))
	e, err := c.Load(t.Context(), ana, "theirs", true)
	if err != nil {
		t.Fatal(err)
	}
	wantError(t, c.Remove(t.Context(), ana, e.ID, e.Version), calendar.ErrOnlyRead)
	e.Title = "Pilates"
	_, _, err = c.Change(t.Context(), ana, e)
	wantError(t, err, calendar.ErrOnlyRead)
	wantIs(t, "title", g.Event(t, ana, "theirs")["summary"], "Yoga")
}

func TestLoad_WhatIsNotThere(t *testing.T) {
	t.Parallel()
	_, c := writing(t)
	_, err := c.Load(t.Context(), ana, "nothing", false)
	wantError(t, err, calendar.ErrNoSuchEntry)
	wantError(t, c.Remove(t.Context(), ana, "nothing", ""), calendar.ErrNoSuchEntry)
}

// One of a series of whole days is known by the day on which it was to be.
func TestSeries_OfWholeDays(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	made, err := c.Add(t.Context(), ana, calendar.Entry{
		Title: "Fast", AllDay: true, Start: at(t, "2026-12-28T00:00:00+01:00"), End: at(t, "2026-12-29T00:00:00+01:00"),
		Repeat: &schedule.Daily{At: "00:00", Days: []time.Weekday{time.Monday, time.Thursday}, Zone: "Europe/Berlin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantIs(t, "days", starts(t, c, "Fast"), []string{"Mon 00:00", "Thu 00:00"})
	from := at(t, "2026-12-31T00:00:00Z")
	events, err := c.Events(t.Context(), ana, from, from.AddDate(0, 0, 1))
	if err != nil || len(events) != 1 {
		t.Fatalf("got %+v, %v", events, err)
	}
	one, err := c.Load(t.Context(), ana, events[0].ID, false)
	if err != nil || !one.AllDay || one.UID != made.UID || one.Occurrence == nil || !one.Occurrence.Equal(from) {
		t.Fatalf("got %+v, %v", one, err)
	}
	one.Start, one.End = one.Start.AddDate(0, 0, 1), one.End.AddDate(0, 0, 1)
	if _, _, err := c.Change(t.Context(), ana, one); err != nil {
		t.Fatal(err)
	}
	wantIs(t, "days", starts(t, c, "Fast"), []string{"Mon 00:00", "Fri 00:00"})
	wantIs(t, "mails", g.Mails(), 0)
}

func TestChange_WithATokenThatHasEnded(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	e := calendar.Entry{ID: "0123456789", Title: "Dentist", Start: at(t, "2026-12-29T14:00:00Z"), End: at(t, "2026-12-29T15:00:00Z")}
	if _, err := c.Calendars(t.Context()); err != nil {
		t.Fatal(err)
	}
	g.Expire()
	if _, err := c.Add(t.Context(), ana, e); err != nil {
		t.Fatal(err)
	}
	g.End()
	_, err := c.Load(t.Context(), ana, e.ID, false)
	wantProblem(t, err, calendar.Ended)
}

// Without a connection to Google nothing can have been changed, so it is not said that
// this is not known.
func TestAdd_WithoutAConnection(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	if _, err := c.Calendars(t.Context()); err != nil { // It has a token now.
		t.Fatal(err)
	}
	g.GoAway(t)
	_, err := c.Add(t.Context(), ana, calendar.Entry{Title: "Dentist", Start: at(t, "2026-12-29T14:00:00Z"), End: at(t, "2026-12-29T15:00:00Z")})
	wantProblem(t, err, calendar.Unreachable)
	if errors.Is(err, calendar.ErrUnknown) {
		t.Errorf("got %v", err)
	}
}

func TestAdd_WithAnAnswerThatCannotBeRead(t *testing.T) {
	t.Parallel()
	g, c := writing(t)
	g.Refuse(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) })
	_, err := c.Add(t.Context(), ana, calendar.Entry{Title: "Dentist", Start: at(t, "2026-12-29T14:00:00Z"), End: at(t, "2026-12-29T15:00:00Z")})
	wantError(t, err, calendar.ErrUnknown)
}
