// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mac_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/mac"
	"latere.ai/x/wallfacer/internal/schedule"
)

const (
	yoga = `{"calendar":"c1","uid":"u5","alone":true,"occurrence":{"seconds":1798563600},"start":{"seconds":1798563600},"end":{"seconds":1798567200},
		"title":"Yoga","place":"Studio\n2","text":"Mat &amp; towel","version":"1798000000000","zone":"Europe/Berlin",`
	weekly = `"rule":{"other":false,"weekly":true,"days":[2],"until":1801436340}}`
	// theFirst is the first of the series alone.
	theFirst = `{"uid":"u5","occurrence":{"seconds":1798563600},"start":{"seconds":1798563600}}`
)

func one(event string) string { return `{"state":"full","event":` + event + `}` }

func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func wantRan(t *testing.T, c *computer, want ...string) {
	t.Helper()
	if !slices.Equal(c.ran, want) {
		t.Errorf("ran %q, want %q", c.ran, want)
	}
	c.ran = nil
}

func TestLoad(t *testing.T) {
	t.Parallel()
	c := &computer{state: "full", answers: map[string]string{"load": one(yoga + weekly)}}
	m := mac.New(c.run)
	start := at(t, "2026-12-29T17:00:00Z")

	alone, err := m.Load(t.Context(), "c1", theFirst, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := (calendar.Entry{
		ID: theFirst, UID: "u5", Version: "1798000000000", Occurrence: &start, Title: "Yoga", Place: "Studio 2", Text: "Mat & towel", Start: start, End: start.Add(time.Hour),
	}); !reflect.DeepEqual(alone, want) {
		t.Errorf("got  %+v\nwant %+v", alone, want)
	}
	series, err := m.Load(t.Context(), "c1", theFirst, true)
	if err != nil {
		t.Fatal(err)
	}
	if series.ID != `{"uid":"u5"}` || series.Occurrence != nil || !reflect.DeepEqual(series.Repeat, &schedule.Daily{At: "18:00", Days: []time.Weekday{time.Tuesday}, Zone: "Europe/Berlin"}) ||
		!series.Until.Equal(at(t, "2027-01-31T23:59:00+01:00")) {
		t.Errorf("got %+v", series)
	}
	wantRan(t, c, "load c1 "+theFirst, `load c1 {"uid":"u5"}`)

	c.answers["load"] = one(yoga + `"rule":{"other":true,"weekly":true,"days":[2]}}`)
	if e, err := m.Load(t.Context(), "c1", theFirst, true); err != nil || !e.OtherRepeat || e.Repeat != nil {
		t.Errorf("got %+v, %v, want a series of another kind", e, err)
	}
	if _, err := m.Load(t.Context(), "c1", "something else", true); !errors.Is(err, calendar.ErrNoSuchEntry) {
		t.Errorf("got %v for an ID that is none", err)
	}
}

func TestAdd(t *testing.T) {
	t.Parallel()
	c := &computer{state: "full", answers: map[string]string{"add": one(yoga + weekly)}}
	m := mac.New(c.run)
	e := calendar.Entry{ID: "0123", Title: "Yoga", Start: at(t, "2026-12-29T18:00:00+01:00"), End: at(t, "2026-12-29T19:00:00+01:00")}
	made, err := m.Add(t.Context(), "c1", e)
	if err != nil {
		t.Fatal(err)
	}
	if made.ID != `{"uid":"u5"}` || made.UID != "u5" || made.Version == "" {
		t.Errorf("got %+v", made)
	}
	wantRan(t, c, `add c1 {"title":"Yoga","start":{"seconds":1798563600},"end":{"seconds":1798567200}}`)

	e.Place, e.Text, e.AllDay = "Studio", "Mat", true
	e.Start, e.End = at(t, "2026-12-29T00:00:00+01:00"), at(t, "2026-12-31T00:00:00+01:00")
	e.Repeat, e.Until = &schedule.Daily{At: "00:00", Zone: "Europe/Berlin"}, new(at(t, "2027-01-31T23:59:00+01:00"))
	if _, err := m.Add(t.Context(), "c1", e); err != nil {
		t.Fatal(err)
	}
	wantRan(t, c, `add c1 {"title":"Yoga","place":"Studio","text":"Mat","start":{"day":"2026-12-29"},"end":{"day":"2026-12-30"},"all_day":true,"zone":"Europe/Berlin",`+
		`"rule":{"weekly":false,"until":1801436340}}`)
}

func TestChange(t *testing.T) {
	t.Parallel()
	c := &computer{state: "full", answers: map[string]string{"load": one(yoga + weekly), "change": one(yoga + weekly)}}
	m := mac.New(c.run)
	series, err := m.Load(t.Context(), "c1", theFirst, true)
	if err != nil {
		t.Fatal(err)
	}
	c.ran = nil
	const load, change = `load c1 {"uid":"u5"}`, `change c1 {"uid":"u5"} 1798000000000 `
	if _, _, err := m.Change(t.Context(), "c1", series); err != nil {
		t.Fatal(err)
	}
	wantRan(t, c, load) // Nothing is different.

	e := series
	e.Place = ""
	if _, _, err := m.Change(t.Context(), "c1", e); err != nil {
		t.Fatal(err)
	}
	wantRan(t, c, load, change+`{"place":""}`)

	e = series
	e.Repeat = &schedule.Daily{At: "18:00", Days: []time.Weekday{time.Tuesday, time.Friday}, Zone: "Europe/Berlin"}
	if _, _, err := m.Change(t.Context(), "c1", e); err != nil {
		t.Fatal(err)
	}
	wantRan(t, c, load, change+`{"start":{"seconds":1798563600},"end":{"seconds":1798567200},"zone":"Europe/Berlin","rule":{"weekly":true,"days":[2,5],"until":1801436340}}`)

	e = series
	e.Repeat, e.Until = nil, nil
	if _, _, err := m.Change(t.Context(), "c1", e); err != nil {
		t.Fatal(err)
	}
	wantRan(t, c, load, change+`{"once":true}`)

	// The service of the calendar has given it another name with the change.
	c.answers["change"] = strings.ReplaceAll(one(yoga+weekly), "u5", "u6")
	before, after, err := m.Change(t.Context(), "c1", e)
	if err != nil || before.UID != "u5" || after.UID != "u6" || after.ID != `{"uid":"u6"}` {
		t.Errorf("got %+v, then %+v, %v", before, after, err)
	}
	c.answers["change"] = one(yoga + weekly)

	alone, err := m.Load(t.Context(), "c1", theFirst, false)
	if err != nil {
		t.Fatal(err)
	}
	c.ran = nil
	alone.Start, alone.End = alone.Start.Add(time.Hour), alone.End.Add(time.Hour)
	if _, after, err := m.Change(t.Context(), "c1", alone); err != nil || after.Occurrence == nil {
		t.Errorf("got %+v, %v", after, err)
	}
	wantRan(t, c, "load c1 "+theFirst, "change c1 "+theFirst+` 1798000000000 {"start":{"seconds":1798567200},"end":{"seconds":1798570800}}`)

	series.Version, series.Title = "1797000000000", "Pilates"
	if _, _, err := m.Change(t.Context(), "c1", series); !errors.Is(err, calendar.ErrChanged) {
		t.Errorf("got %v for an event that was changed since", err)
	}
	wantRan(t, c, load)
}

func TestRemove(t *testing.T) {
	t.Parallel()
	c := &computer{state: "full", answers: map[string]string{"remove": `{"state":"full"}`, "calendars": answers["calendars"], "events": answers["events"]}}
	m := mac.New(c.run)
	from := at(t, "2026-12-25T00:00:00+01:00")
	read := func() {
		if _, err := m.Events(t.Context(), "c1", from, from.AddDate(0, 0, 3)); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if err := m.Remove(t.Context(), "c1", theFirst, "1798000000000"); err != nil {
		t.Fatal(err)
	}
	read()
	// What was read before has the event that is gone.
	wantRan(t, c, "events 1798153200 1798412400", "remove c1 "+theFirst+" 1798000000000", "events 1798153200 1798412400")
}

func TestWrite_ThatDoesNotWork(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]error{
		`{"state":"gone"}`: calendar.ErrNoSuchEntry, `{"state":"fixed"}`: calendar.ErrFixed, `{"state":"changed"}`: calendar.ErrChanged,
	} {
		c := &computer{state: "full", answers: map[string]string{"remove": answer, "load": answer}}
		if err := mac.New(c.run).Remove(t.Context(), "c1", theFirst, "1"); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", answer, err, want)
		}
		if _, _, err := mac.New(c.run).Change(t.Context(), "c1", calendar.Entry{ID: theFirst}); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", answer, err, want)
		}
	}
	start := at(t, "2026-12-29T17:00:00Z")
	e := calendar.Entry{Title: "Yoga", Start: start, End: start}
	for _, answer := range []string{`{"state":"failed","error":"No calendar has been set."}`, `{"state":"full"}`, one(`{"uid":"u5","start":{"day":"soon"}}`)} {
		c := &computer{state: "full", answers: map[string]string{"add": answer}}
		if _, err := mac.New(c.run).Add(t.Context(), "c1", e); calendar.CodeOf(err) != calendar.Failed || errors.Is(err, calendar.ErrUnknown) {
			t.Errorf("%s: got %v", answer, err)
		}
	}
	c := &computer{state: "refused"}
	if _, err := mac.New(c.run).Add(t.Context(), "c1", e); calendar.CodeOf(err) != calendar.NotPermitted {
		t.Errorf("got %v without the permission", err)
	}
}

// The script is ended after a minute, and can have saved the event by then.
func TestAdd_ThatTakesTooLong(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		hangs := func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		m := mac.New(hangs)
		if _, err := m.Add(t.Context(), "c1", calendar.Entry{Title: "Yoga"}); !errors.Is(err, calendar.ErrUnknown) {
			t.Errorf("got %v, want that it is not known", err)
		}
		// Nothing was asked to change here.
		if _, err := m.Load(t.Context(), "c1", theFirst, false); errors.Is(err, calendar.ErrUnknown) || calendar.CodeOf(err) != calendar.NoAnswer {
			t.Errorf("got %v", err)
		}
	})
}
