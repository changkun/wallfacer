// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
)

var day = time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)

// clean returns e as a source hands it on.
func clean(t *testing.T, e calendar.Event) calendar.Event {
	t.Helper()
	e.Start, e.End = day.Add(9*time.Hour), day.Add(10*time.Hour)
	events := calendar.Clean([]calendar.Event{e}, day, day.AddDate(0, 0, 1))
	if len(events) != 1 {
		t.Fatalf("got %d events, want the one of the day", len(events))
	}
	return events[0]
}

func TestClean(t *testing.T) {
	t.Parallel()
	got := clean(t, calendar.Event{
		Title: " Review\n of the  quarter ", Place: "Room 4\n1st floor", Link: "https://example.com/e?id=1",
		Text: "<p>See <b>you</b> at https://meet.google.com/abc-defg-hij</p>",
		People: []calendar.Person{
			{Name: "Ana", Email: "ana@example.com"},
			{Email: "c_1@resource.calendar.google.com"},
			{Email: "team@group.calendar.google.com"},
		},
	})
	if got.Title != "Review of the quarter" || got.Place != "Room 4 1st floor" || got.Link != "https://example.com/e?id=1" ||
		got.Text != "See you at https://meet.google.com/abc-defg-hij" || got.Call != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("got %+v", got)
	}
	if len(got.People) != 1 || got.People[0].Name != "Ana" {
		t.Errorf("people = %+v, want only Ana", got.People)
	}
	if got := clean(t, calendar.Event{Call: "https://call.example.com/1", Text: "https://zoom.us/j/1"}); got.Call != "https://call.example.com/1" {
		t.Errorf("call = %q, want the one of the service", got.Call)
	}
	if got := clean(t, calendar.Event{Title: strings.Repeat("é", 2000)}); len([]rune(got.Title)) > 501 {
		t.Errorf("the title has %d characters", len([]rune(got.Title)))
	}
}

// They become links in the console.
func TestClean_AddressesOfStrangers(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "//example.com", "%zz", "/x"} {
		if got := clean(t, calendar.Event{Link: address, Call: address}); got.Link != "" || got.Call != "" {
			t.Errorf("%s: link %q, call %q", address, got.Link, got.Call)
		}
	}
}

func TestClean_TheOwnerStaysAmongManyPeople(t *testing.T) {
	t.Parallel()
	var people []calendar.Person
	for i := range 1000 {
		people = append(people, calendar.Person{Email: fmt.Sprintf("%d@example.com", i), Me: i == 900})
	}
	got := clean(t, calendar.Event{People: people}).People
	if len(got) > 200 || !slices.ContainsFunc(got, func(p calendar.Person) bool { return p.Me }) {
		t.Errorf("%d people, with me: %t", len(got), slices.ContainsFunc(got, func(p calendar.Person) bool { return p.Me }))
	}
	if people[199].Email != "199@example.com" {
		t.Error("the list of the caller was changed")
	}
}

func TestClean_OnlyWhatTakesPlace(t *testing.T) {
	t.Parallel()
	at := func(title string, from, to time.Duration) calendar.Event {
		return calendar.Event{Title: title, Start: day.Add(from), End: day.Add(to)}
	}
	got := calendar.Clean([]calendar.Event{
		at("tomorrow", 24*time.Hour, 25*time.Hour), at("noon", 12*time.Hour, 13*time.Hour), at("yesterday", -2*time.Hour, 0),
		at("over midnight", -time.Hour, time.Hour), at("at midnight", 0, 0),
	}, day, day.AddDate(0, 0, 1))
	var titles []string
	for _, e := range got {
		titles = append(titles, e.Title)
	}
	if want := []string{"over midnight", "at midnight", "noon"}; !slices.Equal(titles, want) {
		t.Errorf("got %v, want %v", titles, want)
	}
}
