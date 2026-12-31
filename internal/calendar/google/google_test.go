// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package google_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/trace"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/google"
	"latere.ai/x/wallfacer/internal/calendar/google/googletest"
	"latere.ai/x/wallfacer/internal/oteltest"
)

// kept is a connection in memory.
type kept string

func (k *kept) Load() (string, error) { return string(*k), nil }
func (k *kept) Save(v string) error   { *k = kept(v); return nil }
func (k *kept) Delete() error         { *k = ""; return nil }

// signIn has the person sign in to g, whose page is opened as a browser does.
func signIn(t *testing.T, g *googletest.Server, app google.App) (string, error) {
	t.Helper()
	return google.SignIn(t.Context(), g.Service, app, calendar.Want{}, func(address string) { g.Browse(t, address) })
}

// connected returns the calendars of a person who has signed in.
func connected(t *testing.T, g *googletest.Server) (*google.Calendars, *kept) {
	t.Helper()
	return connectedFor(t, g, calendar.Want{})
}

func connectedFor(t *testing.T, g *googletest.Server, want calendar.Want) (*google.Calendars, *kept) {
	t.Helper()
	grant, err := google.SignIn(t.Context(), g.Service, g.App, want, func(address string) { g.Browse(t, address) })
	if err != nil {
		t.Fatal(err)
	}
	k := new(kept(grant))
	return google.New(g.Service, k), k
}

func wantProblem(t *testing.T, err error, code calendar.ProblemCode) {
	t.Helper()
	if err == nil || calendar.CodeOf(err) != code {
		t.Errorf("got %v, want %s", err, code)
	}
}

func TestSignIn_AsksForNoMoreThanToRead(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	var asked url.Values
	_, err := google.SignIn(t.Context(), g.Service, g.App, calendar.Want{}, func(address string) {
		u, err := url.Parse(address)
		if err != nil {
			t.Error(err)
			return
		}
		asked = u.Query()
		g.Browse(t, address)
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://www.googleapis.com/auth/calendar.calendarlist.readonly https://www.googleapis.com/auth/calendar.events.readonly"; asked.Get("scope") != want {
		t.Errorf("asked for %q", asked.Get("scope"))
	}
	if asked.Has("client_secret") {
		t.Error("the secret of the app is in the address")
	}
}

func TestSignIn_ThatFails(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(g *googletest.Server)
		app    func(app google.App) google.App
		want   calendar.ProblemCode
	}{
		"refused":              {change: func(g *googletest.Server) { g.Denies = true }, want: calendar.Denied},
		"without the events":   {change: func(g *googletest.Server) { g.Leaves = "events.readonly" }, want: calendar.Denied},
		"without the calendar": {change: func(g *googletest.Server) { g.Leaves = "calendarlist.readonly" }, want: calendar.Denied},
		"another secret":       {app: func(a google.App) google.App { a.ClientSecret = "x"; return a }, want: calendar.BadApp},
		"no app":               {app: func(google.App) google.App { return google.App{} }, want: calendar.BadApp},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := googletest.New(t)
			app := g.App
			if c.change != nil {
				c.change(g)
			}
			if c.app != nil {
				app = c.app(app)
			}
			_, err := signIn(t, g, app)
			wantProblem(t, err, c.want)
			if err != nil && strings.Contains(err.Error(), "code-") {
				t.Errorf("the error has a code of the sign-in: %v", err)
			}
		})
	}
}

// Another page in the browser leads it to the port of the sign-in.
func TestSignIn_WithTheAnswerOfAnother(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	_, err := google.SignIn(t.Context(), g.Service, g.App, calendar.Want{}, func(address string) {
		u, err := url.Parse(address)
		if err != nil {
			t.Error(err)
			return
		}
		g.Browse(t, u.Query().Get("redirect_uri")+"?code=theirs&state=theirs")
	})
	wantProblem(t, err, calendar.Denied)
	if slices.Contains(g.Requests(), "/token") {
		t.Error("the code of another was used")
	}
}

func TestSignIn_GivenUp(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	ctx, cancel := context.WithCancel(t.Context())
	_, err := google.SignIn(ctx, g.Service, g.App, calendar.Want{}, func(string) { cancel() })
	wantProblem(t, err, calendar.NoAnswer)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want one that says that it was given up", err)
	}
}

func TestCalendars(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	g.Page = 2
	g.Calendars = append(g.Calendars,
		`{"id":"team@group.calendar.google.com","summary":"Team","summaryOverride":"My team","backgroundColor":"#d50000","accessRole":"writer","selected":true}`,
		`{"id":"de.holidays#x","summary":"Holidays","backgroundColor":"#33b679","accessRole":"reader"}`)
	c, _ := connected(t, g)
	got, err := c.Calendars(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := []calendar.Calendar{
		{ID: "ana@example.com", Account: "ana@example.com", Name: "ana@example.com", Color: "#0b8043", OnlyRead: true},
		{ID: "team@group.calendar.google.com", Account: "ana@example.com", Name: "My team", Color: "#d50000"},
		{ID: "de.holidays#x", Account: "ana@example.com", Name: "Holidays", Color: "#33b679", Hidden: true},
	}; !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	g.Page = 3
	g.SetEvents("de.holidays#x",
		`{"iCalUID":"1@google.com","status":"confirmed","start":{"date":"2026-12-25"},"end":{"date":"2026-12-27"},"summary":"Holiday"}`,
		`{"iCalUID":"2@google.com","status":"confirmed","eventType":"workingLocation","start":{"date":"2026-12-25"},"end":{"date":"2026-12-26"},"summary":"Home"}`,
		`{"iCalUID":"3@google.com","status":"cancelled","start":{"dateTime":"2026-12-25T10:00:00+01:00"},"end":{"dateTime":"2026-12-25T10:00:00+01:00"}}`,
		`{"iCalUID":"4@google.com","status":"confirmed","htmlLink":"https://www.google.com/calendar/event?eid=x","summary":"Review","description":"<b>Q3</b><br>please read","location":"Room 4",
			"start":{"dateTime":"2026-12-25T10:00:00+01:00","timeZone":"Europe/Berlin"},"end":{"dateTime":"2026-12-25T11:00:00+01:00"},
			"originalStartTime":{"dateTime":"2026-12-25T09:00:00+01:00"},
			"organizer":{"email":"bo@example.com","displayName":"Bo"},
			"attendees":[{"email":"ana@example.com","self":true,"responseStatus":"declined"},{"email":"cleo@example.com","displayName":"Cleo","responseStatus":"needsAction"},
				{"email":"r4@example.com","resource":true,"responseStatus":"accepted"}],
			"hangoutLink":"https://meet.google.com/abc-defg-hij",
			"conferenceData":{"entryPoints":[{"entryPointType":"phone","uri":"tel:+49-30-1"},{"entryPointType":"video","uri":"https://zoom.us/j/1"}]}}`,
		`{"iCalUID":"5@google.com","status":"confirmed","start":{"dateTime":"2026-12-25T12:00:00Z"},"end":{"dateTime":"2026-12-25T12:30:00Z"},"summary":"Lunch","hangoutLink":"https://meet.google.com/abc-defg-hij"}`)
	c, _ := connected(t, g)
	here := time.FixedZone("", -5*3600)
	from := time.Date(2026, 12, 25, 0, 0, 0, 0, here)
	got, err := c.Events(t.Context(), "de.holidays#x", from, from.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d events: %+v", len(got), got)
	}
	holiday, review, lunch := got[0], got[1], got[2]
	if !holiday.AllDay || !holiday.Start.Equal(from) || !holiday.End.Equal(from.AddDate(0, 0, 2)) || holiday.Occurrence != nil || holiday.People != nil {
		t.Errorf("got %+v", holiday)
	}
	if review.UID != "4@google.com" || review.Start != time.Date(2026, 12, 25, 4, 0, 0, 0, here) || !review.Occurrence.Equal(review.Start.Add(-time.Hour)) ||
		review.Title != "Review" || review.Text != "Q3\nplease read" || review.Place != "Room 4" ||
		review.Call != "https://zoom.us/j/1" || review.Link != "https://www.google.com/calendar/event?eid=x" {
		t.Errorf("got %+v", review)
	}
	if want := []calendar.Person{
		{Name: "Bo", Email: "bo@example.com", Answer: calendar.Accepted},
		{Email: "ana@example.com", Answer: calendar.Declined, Me: true},
		{Name: "Cleo", Email: "cleo@example.com"},
	}; !slices.Equal(review.People, want) {
		t.Errorf("people = %+v, want %+v", review.People, want)
	}
	if lunch.Call != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("call = %q", lunch.Call)
	}

	asked := g.Requests()[len(g.Requests())-1]
	path, query, _ := strings.Cut(asked, "?")
	q, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/calendars/de.holidays#x/events" || q.Get("singleEvents") != "true" || q.Get("orderBy") != "startTime" || q.Get("maxResults") != "2500" ||
		q.Get("timeMin") != "2026-12-25T00:00:00-05:00" || q.Get("timeMax") != "2026-12-26T00:00:00-05:00" || q.Get("pageToken") != "3" {
		t.Errorf("asked for %s with %v", path, q)
	}
}

// count returns how often a path was asked for.
func count(g *googletest.Server, path string) int {
	n := 0
	for _, r := range g.Requests() {
		if r == path {
			n++
		}
	}
	return n
}

func TestCalendars_ATokenIsRenewedWhenItHasEnded(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	c, _ := connected(t, g)
	for range 3 {
		if _, err := c.Calendars(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(g, "/token"); n != 2 {
		t.Errorf("asked for a token %d times, want once for the sign-in and once for the calendars", n)
	}
	g.Expire()
	if _, err := c.Calendars(t.Context()); err != nil {
		t.Errorf("after the token has ended: %v", err)
	}
}

// Google ends the connections of an app in testing after 7 days.
func TestCalendars_AfterTheEndOfTheConnection(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	c, _ := connected(t, g)
	g.End()
	_, err := c.Calendars(t.Context())
	wantProblem(t, err, calendar.Ended)
	_, err = google.New(g.Service, new(kept)).Calendars(t.Context())
	wantProblem(t, err, calendar.NotKept)
	_, err = google.New(g.Service, new(kept("no JSON"))).Calendars(t.Context())
	wantProblem(t, err, calendar.NotKept)
}

func TestCalendars_Problems(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	c, _ := connected(t, g)
	for _, p := range []struct {
		status int
		reason string
		want   calendar.ProblemCode
	}{
		{http.StatusForbidden, "accessNotConfigured", calendar.APIOff},
		{http.StatusForbidden, "insufficientPermissions", calendar.Denied},
		{http.StatusForbidden, "rateLimitExceeded", calendar.Limited},
		{http.StatusForbidden, "userRateLimitExceeded", calendar.Limited},
		{http.StatusForbidden, "quotaExceeded", calendar.Limited},
		{http.StatusForbidden, "somethingNew", calendar.Failed},
		{http.StatusTooManyRequests, "rateLimitExceeded", calendar.Limited},
		{http.StatusUnauthorized, "authError", calendar.Ended},
		{http.StatusNotFound, "notFound", calendar.Refused},
		{http.StatusServiceUnavailable, "backendError", calendar.Unreachable},
	} {
		g.Refuse(func(w http.ResponseWriter, _ *http.Request) { googletest.Fail(w, p.status, p.reason) })
		_, err := c.Calendars(t.Context())
		wantProblem(t, err, p.want)
	}
	g.Refuse(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "<html>", http.StatusBadGateway) })
	_, err := c.Calendars(t.Context())
	wantProblem(t, err, calendar.Unreachable)
	g.Refuse(nil)
	g.SetEvents("x", `{"iCalUID":"1","status":"confirmed","start":{},"end":{}}`)
	_, err = c.Events(t.Context(), "x", time.Now(), time.Now().Add(time.Hour))
	wantProblem(t, err, calendar.Failed)
	g.GoAway(t)
	_, err = c.Calendars(t.Context())
	wantProblem(t, err, calendar.Unreachable)
}

// answering gives a service another address for tokens and for the end of a connection,
// which answers the same each time and tells got what was sent.
func answering(t *testing.T, g *googletest.Server, status int, body string, got func(url.Values)) google.Service {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got != nil && r.ParseForm() == nil {
			got(r.PostForm)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	service := g.Service
	service.Token, service.Revoke = srv.URL, srv.URL
	return service
}

func TestCalendars_WithoutAToken(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	_, k := connected(t, g)
	for _, p := range []struct {
		status int
		body   string
		want   calendar.ProblemCode
	}{
		{http.StatusTooManyRequests, `{"error":"rate_limit_exceeded"}`, calendar.Limited},
		{http.StatusServiceUnavailable, "<html>", calendar.Unreachable},
		{http.StatusForbidden, `{"error":"something_new"}`, calendar.Failed},
		{http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`, calendar.Ended},
		{http.StatusUnauthorized, `{"error":"deleted_client"}`, calendar.BadApp},
		{http.StatusOK, `{"expires_in":3599}`, calendar.Failed},
		{http.StatusOK, "<html>", calendar.Failed},
	} {
		_, err := google.New(answering(t, g, p.status, p.body, nil), k).Calendars(t.Context())
		wantProblem(t, err, p.want)
	}
}

// Google can give a new connection with a token, and the one before it ends some time.
func TestCalendars_ANewConnectionIsKept(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	_, k := connected(t, g)
	var sent []string
	service := answering(t, g, http.StatusOK, `{"access_token":"a","refresh_token":"the-next","expires_in":3599}`, func(form url.Values) {
		sent = append(sent, form.Get("refresh_token"))
	})
	for range 2 { // The second is after a restart. This token is good for nothing else.
		_, err := google.New(service, k).Calendars(t.Context())
		wantProblem(t, err, calendar.Ended)
	}
	if len(sent) != 4 || sent[0] == "the-next" || slices.ContainsFunc(sent[1:], func(s string) bool { return s != "the-next" }) {
		t.Errorf("asked with %q", sent)
	}

	_, k = connected(t, g)
	_, err := google.New(service, full{k}).Calendars(t.Context())
	wantProblem(t, err, calendar.NotKept)
}

// full is a place in which nothing more can be kept.
type full struct{ *kept }

func (full) Save(string) error { return errors.New("no space left") }

// locked is a place that cannot be read now.
type locked struct{ *kept }

func (locked) Load() (string, error) { return "", errors.New("the keyring is locked") }

func TestSignIn_WithoutAConnection(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	service := answering(t, g, http.StatusOK, `{"access_token":"private","scope":"https://www.googleapis.com/auth/calendar.calendarlist.readonly https://www.googleapis.com/auth/calendar.events.readonly"}`, nil)
	_, err := google.SignIn(t.Context(), service, g.App, calendar.Want{}, func(address string) { g.Browse(t, address) })
	wantProblem(t, err, calendar.Failed)
	if err != nil && strings.Contains(err.Error(), "private") {
		t.Errorf("the error has the token: %v", err)
	}
}

func TestEnd_ThatFails(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	_, k := connected(t, g)
	if err := google.New(answering(t, g, http.StatusServiceUnavailable, "", nil), k).End(t.Context()); err == nil {
		t.Error("Google did not end it, and nobody is told")
	}
	wantProblem(t, google.New(g.Service, locked{k}).End(t.Context()), calendar.NotKept)
	g.GoAway(t)
	wantProblem(t, google.New(g.Service, k).End(t.Context()), calendar.Unreachable)
}

func TestEnd(t *testing.T) {
	t.Parallel()
	g := googletest.New(t)
	c, _ := connected(t, g)
	if g.Connected() != 1 {
		t.Fatalf("%d connections", g.Connected())
	}
	for _, when := range []string{"while it is valid", "after it has ended"} {
		if err := c.End(t.Context()); err != nil {
			t.Errorf("%s: %v", when, err)
		}
		if g.Connected() != 0 {
			t.Errorf("%s: %d connections are left", when, g.Connected())
		}
	}
}

func TestRequestsCarryTheTrace(t *testing.T) {
	rec := oteltest.Install(t)
	g := googletest.New(t)
	srv := oteltest.NewServer(t, g.Config.Handler)
	grant, err := signIn(t, g, g.App)
	if err != nil {
		t.Fatal(err)
	}
	service := g.Service
	service.API = srv.URL + "/v3"
	c := google.New(service, new(kept(grant)))
	if _, err := c.Calendars(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv.RequireTraceparent(t)
	if names := oteltest.SpanNames(rec, trace.SpanKindClient); len(names) == 0 {
		t.Error("no span of a request was recorded")
	}
}
