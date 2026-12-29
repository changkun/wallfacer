// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/schedule"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// scheduleServer is the server of a computer that shows no messages by itself.
func scheduleServer(t *testing.T) (*httptest.Server, agenda) {
	t.Helper()
	e := edgeOver(t, t.TempDir())
	e.agenda.crier = notice.NewCrier(func(context.Context, notice.Notice) error { return errors.New("no desktop") })
	srv := httptest.NewServer(routes(e))
	t.Cleanup(srv.Close)
	return srv, e.agenda
}

// ask sends a request with a JSON body and reads the answer into out, which can be
// nil. It returns the status and, for a failure, its code.
func ask(t *testing.T, method, address string, body, out any) (int, string) {
	t.Helper()
	raw, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, address, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close() //nolint:errcheck // the answer was read
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode >= 400 {
		var failed struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(answer, &failed, jsonopt.Read); err != nil {
			t.Fatalf("%s %s: %d %s", method, address, res.StatusCode, answer)
		}
		return res.StatusCode, failed.Error.Code
	}
	if out != nil {
		if err := json.Unmarshal(answer, out, jsonopt.Read); err != nil {
			t.Fatalf("%s %s: %v: %s", method, address, err, answer)
		}
	}
	return res.StatusCode, ""
}

func scheduleOf(t *testing.T, srv *httptest.Server, from, to time.Time) scheduleAnswer {
	t.Helper()
	var got scheduleAnswer
	query := url.Values{"from": {from.Format(time.RFC3339)}, "to": {to.Format(time.RFC3339)}}
	if status, code := ask(t, http.MethodGet, srv.URL+"/api/schedule?"+query.Encode(), nil, &got); status != http.StatusOK {
		t.Fatalf("the schedule answers %d %s", status, code)
	}
	return got
}

func TestSchedule(t *testing.T) {
	srv, _ := scheduleServer(t)
	events := srv.URL + "/api/schedule/events"
	monday := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	week := func() []calendar.PlannedEvent {
		t.Helper()
		return scheduleOf(t, srv, monday.Add(-time.Hour), monday.AddDate(0, 0, 7).Add(-time.Hour)).Events
	}

	var made calendar.Entry
	status, code := ask(t, http.MethodPost, events, map[string]any{
		"title": "Standup", "start": monday, "end": monday.Add(15 * time.Minute),
		"repeat": schedule.Daily{At: "09:00", Days: []time.Weekday{1, 3}, Zone: "UTC"},
	}, &made)
	if status != http.StatusCreated || made.ID == "" {
		t.Fatalf("the event is made with %d %s: %+v", status, code, made)
	}
	if got := week(); len(got) != 2 || got[0].Title != "Standup" || got[0].Occurrence == nil || got[0].Plan != nil {
		t.Fatalf("the week has %+v", got)
	}

	// What is planned for one occurrence counts there, and that of the series for the
	// others.
	plan := srv.URL + "/api/schedule/plan"
	for _, p := range []map[string]any{
		{"calendar": "own", "uid": made.ID, "workspace": "one", "remind": 10},
		{"calendar": "own", "uid": made.ID, "workspace": "one", "occurrence": monday, "remind": 30},
	} {
		if status, code := ask(t, http.MethodPut, plan, p, nil); status != http.StatusNoContent {
			t.Fatalf("%v is planned with %d %s", p, status, code)
		}
	}
	if got := week(); *got[0].Plan.Remind != 30 || *got[1].Plan.Remind != 10 {
		t.Errorf("planned are %+v and %+v", got[0].Plan, got[1].Plan)
	}

	// The address says which event is changed, whatever the body says.
	changed := made
	changed.ID, changed.Title = "another", "Weekly"
	if status, code := ask(t, http.MethodPut, events+"/"+made.ID, changed, nil); status != http.StatusOK {
		t.Errorf("a change answers %d %s", status, code)
	}
	if status, code := ask(t, http.MethodDelete, events+"/"+made.ID+"?occurrence="+url.QueryEscape(monday.Format(time.RFC3339)), nil, nil); status != http.StatusNoContent {
		t.Errorf("an occurrence is taken out with %d %s", status, code)
	}
	if got := week(); len(got) != 1 || got[0].Title != "Weekly" || got[0].Start.Weekday() != time.Wednesday {
		t.Errorf("the week has %+v", got)
	}
	var kept calendar.Entry
	if ask(t, http.MethodGet, events+"/"+made.ID, nil, &kept); len(kept.Except) != 1 || kept.Repeat == nil {
		t.Errorf("the event is %+v", kept)
	}
	if status, code := ask(t, http.MethodDelete, events+"/"+made.ID, nil, nil); status != http.StatusNoContent || len(week()) != 0 {
		t.Errorf("deleting answers %d %s and leaves %d", status, code, len(week()))
	}
}

func TestScheduleRefuses(t *testing.T) {
	srv, _ := scheduleServer(t)
	now := time.Now()
	for name, c := range map[string]struct {
		method, path string
		body         any
		status       int
		code         string
	}{
		"no days":        {http.MethodGet, "/api/schedule", nil, 400, "schedule_range"},
		"too many days":  {http.MethodGet, "/api/schedule?from=2026-01-01T00:00:00Z&to=2027-01-01T00:00:00Z", nil, 400, "schedule_range"},
		"no time":        {http.MethodGet, "/api/schedule?from=today", nil, 400, "schedule_time"},
		"no title":       {http.MethodPost, "/api/schedule/events", map[string]any{"start": now, "end": now}, 422, "event_title_missing"},
		"ends early":     {http.MethodPost, "/api/schedule/events", map[string]any{"title": "a", "start": now, "end": now.Add(-time.Hour)}, 422, "event_ends_early"},
		"bad repetition": {http.MethodPost, "/api/schedule/events", map[string]any{"title": "a", "start": now, "end": now, "repeat": map[string]any{"at": "9"}}, 422, "event_repeat"},
		"unknown":        {http.MethodGet, "/api/schedule/events/x", nil, 404, "event_not_found"},
		"delete unknown": {http.MethodDelete, "/api/schedule/events/x", nil, 404, "event_not_found"},
		"plan for none":  {http.MethodPut, "/api/schedule/plan", map[string]any{"remind": 5}, 400, "event_not_named"},
		"reminds late":   {http.MethodPut, "/api/schedule/plan", map[string]any{"calendar": "own", "uid": "x", "remind": -5}, 422, "event_reminder"},
	} {
		if status, code := ask(t, c.method, srv.URL+c.path, c.body, nil); status != c.status || code != c.code {
			t.Errorf("%s: %d %s, want %d %s", name, status, code, c.status, c.code)
		}
	}
}

// listenTo opens a stream and returns the data of its next event with a name each
// time.
func listenTo(t *testing.T, address, name string) (next func() []byte) {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), testwait.Limit)
	t.Cleanup(stop)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() }) // The test is over.
	lines := bufio.NewScanner(res.Body)
	return func() []byte {
		t.Helper()
		var event string
		for lines.Scan() {
			if s, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				event = s
			}
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok && event == name {
				return []byte(data)
			}
		}
		t.Fatalf("%s ended without %q: %v", address, name, lines.Err())
		return nil
	}
}

func TestReminderReachesAnOpenPage(t *testing.T) {
	srv, a := scheduleServer(t)
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() { defer close(ended); a.follow(ctx) }()
	t.Cleanup(func() { stop(); <-ended })

	changed := listenTo(t, srv.URL+"/api/schedule/stream", "changed")
	said := listenTo(t, srv.URL+"/api/notices/stream?shows=true", "notice")
	start := time.Now().Add(10 * time.Minute)
	var made calendar.Entry
	ask(t, http.MethodPost, srv.URL+"/api/schedule/events", map[string]any{"title": "Review", "place": "Room 4", "start": start, "end": start.Add(time.Hour)}, &made)
	changed()
	ask(t, http.MethodPut, srv.URL+"/api/schedule/plan", map[string]any{"calendar": "own", "uid": made.ID, "workspace": "one", "remind": 10}, nil)

	var n notice.Notice
	if err := json.Unmarshal(said(), &n, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if want := "In 10 minutes · Room 4"; n.Title != "Review" || n.Text != want {
		t.Errorf("the reminder says %q, %q, want %q", n.Title, n.Text, want)
	}
	if !strings.HasPrefix(n.Path, "/schedule?") || !strings.Contains(n.Path, "event="+made.ID) {
		t.Errorf("the reminder leads to %q", n.Path)
	}
}

// TestSettings_SayWhetherTheComputerShowsNotices holds that the settings promise it only
// where it is so.
func TestSettings_SayWhetherTheComputerShowsNotices(t *testing.T) {
	shows := func(context.Context, notice.Notice) error { return nil }
	for want, system := range map[bool]func(context.Context, notice.Notice) error{true: shows, false: nil} {
		e := edgeOver(t, t.TempDir())
		e.agenda.crier = notice.NewCrier(system)
		srv := httptest.NewServer(routes(e))
		defer srv.Close()
		var settings struct {
			ShowsNotices bool `json:"shows_notices"`
		}
		ask(t, http.MethodGet, srv.URL+"/api/env", nil, &settings)
		if settings.ShowsNotices != want {
			t.Errorf("the settings say %v, want %v", settings.ShowsNotices, want)
		}
	}
}

func TestReminderSaysHowSoon(t *testing.T) {
	now := time.Date(2026, 12, 25, 22, 0, 0, 0, time.Local)
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.Local) }
	for want, e := range map[string]calendar.Event{
		"Now":                              {Start: now},
		"In 1 minute":                      {Start: now.Add(time.Minute)},
		"In 60 minutes":                    {Start: now.Add(time.Hour)},
		"Began 1 minute ago":               {Start: now.Add(-time.Minute)},
		"Began 90 minutes ago":             {Start: now.Add(-90 * time.Minute)},
		"Began at 20:00":                   {Start: now.Add(-2 * time.Hour)},
		"Today, 23:45":                     {Start: now.Add(105 * time.Minute)},
		"Tomorrow, 09:00":                  {Start: now.Add(11 * time.Hour)},
		"Tuesday, 29 December, 22:00":      {Start: now.AddDate(0, 0, 4)},
		"Today":                            {Start: day(25), AllDay: true},
		"Tomorrow":                         {Start: day(26), AllDay: true},
		"Monday, 28 December · Exhibition": {Start: day(28), AllDay: true, Place: "Exhibition"},
	} {
		if got := reminder(e, now).Text; got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
