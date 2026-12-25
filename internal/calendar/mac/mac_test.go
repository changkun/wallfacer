// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package mac_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/mac"
)

// A computer answers the commands of the script.
type computer struct {
	answers map[string]string
	asked   func(ctx context.Context) // what happens while macOS asks

	mu    sync.Mutex
	state string
	ran   []string
}

func (c *computer) become(state string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = state
}

func (c *computer) run(ctx context.Context, command string, args ...string) ([]byte, error) {
	c.mu.Lock()
	c.ran = append(c.ran, strings.Join(append([]string{command}, args...), " "))
	state := c.state
	c.mu.Unlock()
	if command == "ask" {
		c.asked(ctx)
		return nil, ctx.Err()
	}
	if answer, ok := c.answers[command]; ok && state == "full" {
		return []byte(answer), nil
	}
	return []byte(`{"state":"` + state + `"}` + "\n"), nil
}

// The answers are what the script prints.
var answers = map[string]string{
	"calendars": `{"state":"full","calendars":[
		{"id":"c1","account":"Google","name":"Work","color":"#ff2900","writable":true},
		{"id":"c2","account":"","name":"Birthdays","color":"","writable":false}]}`,
	"events": `{"state":"full","events":[
		{"calendar":"c1","uid":"u1/RID=788918400","occurrence":{"seconds":1798189200},"all_day":false,
			"start":{"seconds":1798192800.5},"end":{"seconds":1798194600},"title":"Standup","place":"Room 4",
			"text":"https://zoom.us/j/1","link":"https://example.com/e",
			"host":{"name":"Bo","address":"mailto:bo%2Bx@example.com","answer":"","me":false},
			"people":[{"name":"ana@example.com","address":"mailto:ana@example.com","answer":"declined","me":true},
				{"name":"Cleo","address":"/aMTIz/principal/","answer":"what","me":false}]},
		{"calendar":"c1","uid":"u2","alone":true,"occurrence":{"day":"2026-12-25"},"all_day":true,"start":{"day":"2026-12-25"},"end":{"day":"2026-12-26"},
			"title":"Holiday","place":"","text":"","link":"","host":{"name":"","address":"","answer":"","me":false},"people":[]},
		{"calendar":"c1","uid":"u3","all_day":true,"start":{"day":"soon"},"end":{"day":"2026-12-26"},"title":"without a time"},
		{"calendar":"c2","uid":"u4","alone":true,"occurrence":null,"all_day":true,"start":{"day":"2026-12-26"},"end":{"day":"2026-12-26"},"title":"Eli"}]}`,
}

func TestCalendars(t *testing.T) {
	t.Parallel()
	here := time.FixedZone("", 3600)
	c := &computer{state: "full", answers: answers}
	m := mac.New(c.run)
	calendars, err := m.Calendars(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []calendar.Calendar{
		{ID: "c1", Account: "Google", Name: "Work", Color: "#ff2900", Writable: true},
		{ID: "c2", Name: "Birthdays"},
	}; !slices.Equal(calendars, want) {
		t.Errorf("got %+v, want %+v", calendars, want)
	}
	from, to := time.Date(2026, 12, 25, 0, 0, 0, 0, here), time.Date(2026, 12, 28, 0, 0, 0, 0, here)
	events, err := m.Events(t.Context(), "c1", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d events, want the two with a time: %+v", len(events), events)
	}
	holiday, standup := events[0], events[1]
	if holiday.ID != `{"uid":"u2","occurrence":{"day":"2026-12-25"},"start":{"day":"2026-12-25"}}` || holiday.Fixed != "" || standup.ID != "" || standup.Fixed != calendar.WithOthers {
		t.Errorf("the IDs are %q and %q, and what cannot be changed %q and %q", holiday.ID, standup.ID, holiday.Fixed, standup.Fixed)
	}
	if !holiday.AllDay || !holiday.Start.Equal(from) || !holiday.End.Equal(from.AddDate(0, 0, 2)) || !holiday.Occurrence.Equal(from) || holiday.People != nil {
		t.Errorf("got %+v", holiday)
	}
	if standup.UID != "u1" || standup.Start.UTC() != time.Date(2026, 12, 25, 10, 0, 0, 5e8, time.UTC) || standup.End.UTC().Hour() != 10 ||
		!standup.Occurrence.Equal(time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)) ||
		standup.Title != "Standup" || standup.Place != "Room 4" || standup.Call != "https://zoom.us/j/1" || standup.Link != "https://example.com/e" {
		t.Errorf("got %+v", standup)
	}
	if want := []calendar.Person{
		{Name: "Bo", Email: "bo+x@example.com", Answer: calendar.Accepted},
		{Email: "ana@example.com", Answer: calendar.Declined, Me: true},
		{Name: "Cleo"},
	}; !slices.Equal(standup.People, want) {
		t.Errorf("people = %+v, want %+v", standup.People, want)
	}

	// The other calendars come from the same answer, until the calendars are read anew.
	if events, err := m.Events(t.Context(), "c2", from, to); err != nil || len(events) != 1 || events[0].Title != "Eli" || events[0].Occurrence != nil {
		t.Errorf("got %+v, %v", events, err)
	}
	if want := []string{"calendars", "events 1798153200 1798412400"}; !slices.Equal(c.ran, want) {
		t.Errorf("ran %q, want %q", c.ran, want)
	}
	if _, err := m.Calendars(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Events(t.Context(), "c1", from, to); err != nil {
		t.Fatal(err)
	}
	if len(c.ran) != 4 {
		t.Errorf("ran %q, want everything twice", c.ran)
	}
}

func TestCalendars_WithoutThePermission(t *testing.T) {
	t.Parallel()
	for state, code := range map[string]calendar.ProblemCode{
		"not_asked": calendar.NotAsked, "refused": calendar.NotPermitted, "write_only": calendar.WriteOnly, "new in macOS 30": calendar.Failed,
	} {
		m := mac.New((&computer{state: state, answers: answers}).run)
		if _, err := m.Calendars(t.Context()); calendar.CodeOf(err) != code {
			t.Errorf("%s: got %v, want %s", state, err, code)
		}
		if _, err := m.Events(t.Context(), "c1", time.Now(), time.Now()); calendar.CodeOf(err) != code {
			t.Errorf("%s: got %v, want %s", state, err, code)
		}
	}
	broken := mac.New(func(context.Context, string, ...string) ([]byte, error) { return []byte("execution error"), nil })
	if _, err := broken.Calendars(t.Context()); calendar.CodeOf(err) != calendar.Failed {
		t.Errorf("got %v", err)
	}
	broken = mac.New(func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("no osascript") })
	if _, err := broken.Calendars(t.Context()); calendar.CodeOf(err) != calendar.Failed {
		t.Errorf("got %v", err)
	}
}

func TestCalendars_ThatTakeTooLong(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		m := mac.New(func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
			<-ctx.Done()
			return nil, errors.New("signal: killed")
		})
		if _, err := m.Calendars(t.Context()); calendar.CodeOf(err) != calendar.NoAnswer {
			t.Errorf("got %v", err)
		}
	})
}

func TestAllow(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		before, after string // the state, and what the person makes of it
		want          calendar.ProblemCode
		asks          bool
	}{
		"allowed":          {before: "not_asked", after: "full", asks: true},
		"refused":          {before: "not_asked", after: "refused", want: calendar.NotPermitted, asks: true},
		"only to write":    {before: "not_asked", after: "write_only", want: calendar.WriteOnly, asks: true},
		"no answer":        {before: "not_asked", after: "not_asked", want: calendar.NoAnswer, asks: true},
		"allowed before":   {before: "full"},
		"refused before":   {before: "refused", want: calendar.NotPermitted},
		"to write, before": {before: "write_only", want: calendar.WriteOnly},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				mine := &computer{state: c.before}
				ended := false
				mine.asked = func(ctx context.Context) {
					select {
					case <-time.After(30 * time.Second):
						mine.become(c.after)
						<-ctx.Done()
					case <-ctx.Done():
					}
					ended = true
				}
				began := time.Now()
				err := mac.New(mine.run).Allow(t.Context())
				if took := time.Since(began); c.after != "not_asked" && took > 40*time.Second {
					t.Errorf("it took %s to learn of an answer after 30 seconds", took)
				}
				if (c.want == "") != (err == nil) || err != nil && calendar.CodeOf(err) != c.want {
					t.Errorf("got %v, want %q", err, c.want)
				}
				if slices.Contains(mine.ran, "ask") != c.asks || ended != c.asks {
					t.Errorf("ran %q, and what asks has ended: %t", mine.ran, ended)
				}
			})
		})
	}
}

// The question goes away with the person who gives up.
func TestAllow_GivenUp(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		mine := &computer{state: "not_asked", asked: func(ctx context.Context) { <-ctx.Done() }}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := mac.New(mine.run).Allow(ctx); calendar.CodeOf(err) != calendar.NoAnswer {
			t.Errorf("got %v", err)
		}
	})
}
