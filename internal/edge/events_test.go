// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/google/googletest"
)

// allowed connects the Google account of a person, who then allows changes in it, and
// returns its calendar.
func (c *calendarConsole) allowed(t *testing.T) calendar.Calendar {
	t.Helper()
	c.settings(t, http.MethodPut, "/google/app", c.google.App)
	var s calendarSettings
	answered := func() {
		t.Helper()
		c.google.Browse(t, s.Connecting.Page)
		waittest.For(t, 10*time.Second, func() bool {
			s = c.settings(t, http.MethodGet, "", nil)
			return s.Connecting == nil
		})
	}
	s = c.settings(t, http.MethodPost, "/google", nil)
	answered()
	if first := s.Accounts[0].Calendars[0]; first.Writable || !first.OnlyRead {
		t.Errorf("got %+v before the person has allowed changes", first)
	}
	s = c.settings(t, http.MethodPost, "/accounts/"+s.Accounts[0].ID+"/changes", nil)
	if s.Connecting == nil || s.Connecting.Account != s.Accounts[0].ID {
		t.Fatalf("got %+v", s.Connecting)
	}
	answered()
	if len(s.Accounts) != 1 {
		t.Fatalf("got %+v", s.Accounts)
	}
	return s.Accounts[0].Calendars[0]
}

func TestEvents_OfAConnectedCalendar(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	c.wantRefusal(t, http.MethodPost, "/accounts/x/changes", nil, http.StatusConflict, "calendar_no_app")
	of := c.allowed(t)
	c.wantRefusal(t, http.MethodPost, "/accounts/x/changes", nil, http.StatusNotFound, "calendar_account_not_found")
	if !of.Writable || of.OnlyRead {
		t.Fatalf("got %+v", of)
	}
	events := c.URL + "/api/schedule/events"
	start := time.Now().UTC().Truncate(time.Hour).Add(26 * time.Hour)
	week := func() []calendar.PlannedEvent {
		t.Helper()
		return scheduleOf(t, c.Server, start.AddDate(0, 0, -1), start.AddDate(0, 0, 8)).Events
	}

	dentist := map[string]any{"id": "0123456789abcdef", "calendar": of.ID, "title": "Dentist", "start": start, "end": start.Add(time.Hour)}
	var made calendar.Entry
	for range 2 { // The page asks again when it got no answer.
		if status, code := ask(t, http.MethodPost, events, dentist, &made); status != http.StatusCreated || made.UID == "" || made.Calendar != of.ID {
			t.Fatalf("it is made with %d %s: %+v", status, code, made)
		}
	}
	plan := map[string]any{"calendar": made.Calendar, "uid": made.UID, "workspace": "one", "remind": 10}
	if status, code := ask(t, http.MethodPut, c.URL+"/api/schedule/plan", plan, nil); status != http.StatusNoContent {
		t.Fatalf("it is planned with %d %s", status, code)
	}
	got := week()
	if len(got) != 1 || got[0].Title != "Dentist" || got[0].ID != made.ID || got[0].Plan == nil || *got[0].Plan.Remind != 10 {
		t.Fatalf("the schedule has %+v", got)
	}

	one := events + "/" + url.PathEscape(made.ID)
	in := url.Values{"calendar": {of.ID}}
	var loaded calendar.Entry
	if status, code := ask(t, http.MethodGet, one+"?"+in.Encode(), nil, &loaded); status != http.StatusOK || loaded.Version != made.Version {
		t.Fatalf("it is read with %d %s: %+v", status, code, loaded)
	}
	loaded.Title = "Dentist, again"
	if status, code := ask(t, http.MethodPut, one, loaded, &made); status != http.StatusOK || made.Title != "Dentist, again" {
		t.Errorf("it is changed with %d %s: %+v", status, code, made)
	}
	// Another window still has what it was before.
	if status, code := ask(t, http.MethodPut, one, loaded, nil); status != http.StatusConflict || code != "event_changed" {
		t.Errorf("an event that was changed since is changed with %d %s", status, code)
	}
	in.Set("version", loaded.Version)
	if status, code := ask(t, http.MethodDelete, one+"?"+in.Encode(), nil, nil); status != http.StatusConflict || code != "event_changed" {
		t.Errorf("an event that was changed since is deleted with %d %s", status, code)
	}
	in.Set("version", made.Version)
	if status, code := ask(t, http.MethodDelete, one+"?"+in.Encode(), nil, nil); status != http.StatusNoContent || len(week()) != 0 {
		t.Errorf("it is deleted with %d %s, and %+v is left", status, code, week())
	}
	if c.google.Mails() != 0 {
		t.Error("Google has sent mails for it")
	}
}

func TestEvents_OfASeriesInAConnectedCalendar(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	of := c.allowed(t)
	start := time.Now().UTC().Truncate(time.Hour).Add(26 * time.Hour)
	events := c.URL + "/api/schedule/events"
	if status, code := ask(t, http.MethodPost, events, map[string]any{
		"calendar": of.ID, "title": "Standup", "start": start, "end": start.Add(time.Hour), "repeat": map[string]any{"at": start.Format("15:04"), "zone": "UTC"},
	}, nil); status != http.StatusCreated {
		t.Fatalf("got %d %s", status, code)
	}
	first := scheduleOf(t, c.Server, start, start.AddDate(0, 0, 3)).Events[0]
	for series, want := range map[string]bool{"": false, "true": true} {
		var e calendar.Entry
		query := url.Values{"calendar": {of.ID}, "series": {series}}
		if status, code := ask(t, http.MethodGet, events+"/"+url.PathEscape(first.ID)+"?"+query.Encode(), nil, &e); status != http.StatusOK || (e.Repeat != nil) != want || (e.Occurrence == nil) != want {
			t.Errorf("series=%s: got %d %s, %+v", series, status, code, e)
		}
	}
}

func TestEvents_ThatAConnectedCalendarRefuses(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	of := c.allowed(t)
	start := time.Now().UTC().Truncate(time.Hour).Add(26 * time.Hour)
	entry := map[string]any{"calendar": of.ID, "title": "Dentist", "start": start, "end": start}
	wants := func(status int, code string) {
		t.Helper()
		if got, is := ask(t, http.MethodPost, c.URL+"/api/schedule/events", entry, nil); got != status || is != code {
			t.Errorf("got %d %s, want %d %s", got, is, status, code)
		}
	}
	answers := map[string]int{
		"rateLimitExceeded": http.StatusForbidden, "accessNotConfigured": http.StatusForbidden, "requiredAccessLevel": http.StatusForbidden,
		"notFound": http.StatusNotFound, "backendError": http.StatusInternalServerError, "invalid": http.StatusBadRequest,
	}
	for reason, want := range map[string]struct {
		status int
		code   string
	}{
		"rateLimitExceeded":   {http.StatusTooManyRequests, "calendar_limited"},
		"accessNotConfigured": {http.StatusConflict, "event_calendar_not_allowed"},
		"requiredAccessLevel": {http.StatusConflict, "event_only_read"},
		"notFound":            {http.StatusNotFound, "event_not_found"},
		"backendError":        {http.StatusBadGateway, "event_unknown"},
		"invalid":             {http.StatusBadGateway, "event_calendar_failed"},
	} {
		c.google.Refuse(func(w http.ResponseWriter, _ *http.Request) {
			// A request on a connection that ends meanwhile may have arrived, so nobody knows. With
			// none kept, the one after the server has closed cannot connect.
			w.Header().Set("Connection", "close")
			googletest.Fail(w, answers[reason], reason)
		})
		wants(want.status, want.code)
	}
	c.google.Close()
	wants(http.StatusBadGateway, "event_calendar_unreachable")
	entry["calendar"] = "x/y"
	wants(http.StatusNotFound, "calendar_account_not_found")
	entry["calendar"], entry["title"] = of.ID, ""
	wants(http.StatusUnprocessableEntity, "event_title_missing")
}

func TestEvents_WithOthersInThem(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	c.google.SetEvents("ana@example.com", `{"id":"review","iCalUID":"review","summary":"Review","start":{"dateTime":"2026-12-29T18:00:00Z"},"end":{"dateTime":"2026-12-29T19:00:00Z"},
		"organizer":{"email":"bo@example.com"}}`)
	of := c.allowed(t)
	address := c.URL + "/api/schedule/events/review?calendar=" + url.QueryEscape(of.ID)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		if status, code := ask(t, method, address, nil, nil); status != http.StatusConflict || code != "event_fixed" {
			t.Errorf("%s: got %d %s", method, status, code)
		}
	}
}

// A Mac finds an event by more than a word, which has to come through an address.
func TestEvents_OfAMac(t *testing.T) {
	t.Parallel()
	const id = `{"uid":"a/b c?.ics","occurrence":{"day":"2026-12-25"},"start":{"day":"2026-12-25"}}`
	var deleted []string
	c := newCalendarConsole(t, func(_ context.Context, command string, args ...string) ([]byte, error) {
		switch command {
		case "calendars":
			return []byte(`{"state":"full","calendars":[{"id":"1","account":"iCloud","name":"Family","writable":true}]}`), nil
		case "remove":
			deleted = args
		}
		return []byte(`{"state":"full"}`), nil
	})
	s := c.settings(t, http.MethodPost, "/mac", nil)
	waittest.For(t, 10*time.Second, func() bool {
		s = c.settings(t, http.MethodGet, "", nil)
		return s.Connecting == nil
	})
	query := url.Values{"calendar": {s.Accounts[0].Calendars[0].ID}, "version": {"7"}}
	if status, code := ask(t, http.MethodDelete, c.URL+"/api/schedule/events/"+url.PathEscape(id)+"?"+query.Encode(), nil, nil); status != http.StatusNoContent {
		t.Fatalf("got %d %s", status, code)
	}
	if want := []string{"1", id, "7"}; !slices.Equal(deleted, want) {
		t.Errorf("the Mac was asked to delete %q, want %q", deleted, want)
	}
}
