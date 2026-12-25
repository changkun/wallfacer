// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package googletest

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/teambition/rrule-go"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// An event is one as the API has it. One of a series that is not like the others is an
// event of its own, which names the series.
type event map[string]any

func (e event) text(name string) string {
	s, _ := e[name].(string)
	return s
}

// SetEvents gives a calendar its events, as JSON. One with a recurrence is a series and
// is listed as its occurrences.
func (s *Server) SetEvents(calendar string, events ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events[calendar] = nil
	for _, raw := range events {
		e := event{}
		if err := json.Unmarshal([]byte(raw), &e, jsonopt.Read); err != nil {
			panic(fmt.Sprintf("googletest: %v: %s", err, raw))
		}
		if e["etag"] == nil {
			e["etag"] = s.nextETag()
		}
		s.events[calendar] = append(s.events[calendar], e)
	}
}

// Event returns an event as it is now, and fails when there is none with the ID.
func (s *Server) Event(t testing.TB, calendar, id string) map[string]any {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.find(calendar, id)
	if e == nil {
		t.Fatalf("Google has no event %q in %q", id, calendar)
	}
	return maps.Clone(e)
}

// Edit changes an event as somebody does who uses Google itself.
func (s *Server) Edit(t testing.TB, calendar, id string, change map[string]any) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.find(calendar, id) == nil {
		t.Fatalf("Google has no event %q in %q", id, calendar)
	}
	s.patch(calendar, id, change)
}

// LoseAnswers has the API do what it is asked to change and end the connection in place
// of an answer.
func (s *Server) LoseAnswers(lose bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loses = lose
}

// Mails returns how many requests would have had Google send mails.
func (s *Server) Mails() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mails
}

func (s *Server) nextETag() string { return `"` + s.next("etag") + `"` }

// find returns an event, a series, or one of a series, or nil.
func (s *Server) find(calendar, id string) event {
	for _, e := range s.events[calendar] {
		if e.text("id") == id && id != "" {
			return e
		}
	}
	series, _, ok := strings.Cut(id, "_")
	if !ok {
		return nil
	}
	for _, e := range s.events[calendar] {
		if e.text("id") == series {
			for _, one := range occurrences(e, time.Time{}, time.Time{}) {
				if one.text("id") == id {
					return one
				}
			}
		}
	}
	return nil
}

// patch merges change into an event. One of a series becomes different from the others.
func (s *Server) patch(calendar, id string, change map[string]any) event {
	i := slices.IndexFunc(s.events[calendar], func(e event) bool { return e.text("id") == id })
	if i < 0 {
		s.events[calendar] = append(s.events[calendar], s.find(calendar, id))
		i = len(s.events[calendar]) - 1
	}
	e := event(merge(s.events[calendar][i], change))
	e["etag"] = s.nextETag()
	s.events[calendar][i] = e
	return e
}

// merge returns the fields of old with those of change. A null takes one away, and a list
// comes in the place of the old one.
func merge(old, change map[string]any) map[string]any {
	all := maps.Clone(old)
	if all == nil {
		all = map[string]any{}
	}
	for name, value := range change {
		switch value := value.(type) {
		case nil:
			delete(all, name)
		case map[string]any:
			before, _ := all[name].(map[string]any)
			all[name] = merge(before, value)
		default:
			all[name] = value
		}
	}
	return all
}

// listed returns the events that take place between two times, with each of a series.
func (s *Server) listed(calendar string, from, to time.Time) []event {
	var all []event
	for _, e := range s.events[calendar] {
		if e["recurrence"] == nil {
			all = append(all, e)
			continue
		}
		for _, one := range occurrences(e, from, to) {
			// One that is different is in the list by itself.
			if !slices.ContainsFunc(s.events[calendar], func(e event) bool { return e.text("id") == one.text("id") }) {
				all = append(all, one)
			}
		}
	}
	return all
}

// occurrences returns those of a series that begin between two times, or all of the first
// year when these are zero.
func occurrences(series event, from, to time.Time) []event {
	start, end := momentOf(series["start"]), momentOf(series["end"])
	rules, _ := series["recurrence"].([]any)
	lines := make([]string, 0, len(rules))
	for _, line := range rules {
		lines = append(lines, fmt.Sprint(line))
	}
	set, err := rrule.StrSliceToRRuleSetInLoc(lines, start.Location())
	if err != nil {
		panic(fmt.Sprintf("googletest: %v: %q", err, lines))
	}
	set.DTStart(start)
	if from.IsZero() {
		from, to = start, start.AddDate(1, 0, 0)
	}
	var all []event
	for _, at := range set.Between(from.AddDate(0, 0, -1), to, true) {
		one := maps.Clone(series)
		delete(one, "recurrence")
		one["start"], one["end"] = like(series["start"], at), like(series["end"], at.Add(end.Sub(start)))
		one["originalStartTime"], one["recurringEventId"] = one["start"], series["id"]
		one["id"] = series.text("id") + "_" + at.UTC().Format("20060102T150405Z")
		all = append(all, one)
	}
	return all
}

// momentOf reads a start or an end. It is the zero time when it is not one.
func momentOf(v any) time.Time {
	at, _ := v.(map[string]any)
	if day, ok := at["date"].(string); ok {
		t, _ := time.Parse(time.DateOnly, day) // The zero time says that it is none.
		return t
	}
	written, _ := at["dateTime"].(string)
	t, _ := time.Parse(time.RFC3339, written) // too
	if zone, ok := at["timeZone"].(string); ok {
		if in, err := time.LoadLocation(zone); err == nil {
			t = t.In(in)
		}
	}
	return t
}

// like writes a time in the way in which v is written.
func like(v any, t time.Time) map[string]any {
	at, _ := v.(map[string]any)
	if at["date"] != nil {
		return map[string]any{"date": t.Format(time.DateOnly)}
	}
	return merge(at, map[string]any{"dateTime": t.Format(time.RFC3339)})
}

const scopeOfChanges = "https://www.googleapis.com/auth/calendar.events.owned"

// mayChange answers the request when the person did not allow to change a calendar, or
// does not own it.
func (s *Server) mayChange(w http.ResponseWriter, r *http.Request) bool {
	calendar := r.PathValue("calendar")
	owns := slices.ContainsFunc(s.Calendars, func(entry string) bool {
		e := event{}
		return json.Unmarshal([]byte(entry), &e, jsonopt.Read) == nil && e.text("id") == calendar && e.text("accessRole") == "owner"
	})
	if !slices.Contains(s.scopesOf(r), scopeOfChanges) || !owns {
		Fail(w, http.StatusForbidden, "insufficientPermissions")
		return false
	}
	if r.URL.Query().Get("sendUpdates") != "none" {
		s.mails++
	}
	return true
}

// readBody reads what an event is to have.
func readBody(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	fields := map[string]any{}
	if err := json.UnmarshalRead(r.Body, &fields, jsonopt.Read); err != nil {
		Fail(w, http.StatusBadRequest, "parseError")
		return nil, false
	}
	return fields, true
}

// complete reports whether Google takes an event. The start and the end are both days or
// both times, and those of a series have a zone.
func complete(e event) bool {
	for _, name := range []string{"start", "end"} {
		at, _ := e[name].(map[string]any)
		if momentOf(at).IsZero() || at["date"] != nil && at["dateTime"] != nil || e["recurrence"] != nil && at["date"] == nil && at["timeZone"] == nil {
			return false
		}
	}
	return !momentOf(e["end"]).Before(momentOf(e["start"]))
}

var validID = regexp.MustCompile(`^[a-v0-9]{5,100}$`)

func (s *Server) insert(w http.ResponseWriter, r *http.Request) {
	calendar := r.PathValue("calendar")
	fields, ok := readBody(w, r)
	if !ok || !s.mayChange(w, r) {
		return
	}
	e := event(fields)
	if !validID.MatchString(e.text("id")) || !complete(e) {
		Fail(w, http.StatusBadRequest, "invalid")
		return
	}
	if slices.ContainsFunc(s.events[calendar], func(old event) bool { return old.text("id") == e.text("id") }) {
		Fail(w, http.StatusConflict, "duplicate")
		return
	}
	e["etag"], e["iCalUID"], e["status"] = s.nextETag(), e.text("id")+"@google.com", "confirmed"
	e["htmlLink"] = "https://www.google.com/calendar/event?eid=" + e.text("id")
	e["organizer"] = map[string]any{"email": calendar, "self": true}
	s.events[calendar] = append(s.events[calendar], e)
	s.done(w, e)
}

func (s *Server) one(w http.ResponseWriter, r *http.Request) {
	calendar, id := r.PathValue("calendar"), r.PathValue("id")
	e := s.find(calendar, id)
	if e == nil {
		Fail(w, http.StatusNotFound, "notFound")
		return
	}
	if r.Method == http.MethodGet {
		httpjson.Write(w, http.StatusOK, e)
		return
	}
	if !s.mayChange(w, r) {
		return
	}
	switch match := r.Header.Get("If-Match"); {
	case e.text("status") == "cancelled":
		Fail(w, http.StatusGone, "deleted")
	case match != "" && match != e.text("etag"):
		Fail(w, http.StatusPreconditionFailed, "conditionNotMet")
	case r.Method == http.MethodDelete && e["recurringEventId"] != nil:
		Fail(w, http.StatusBadRequest, "invalid") // Google describes only how to cancel it.
	case r.Method == http.MethodDelete:
		s.patch(calendar, id, map[string]any{"status": "cancelled", "recurrence": nil})
		s.done(w, nil)
	default:
		change, ok := readBody(w, r)
		if !ok {
			return
		}
		if !complete(merge(e, change)) {
			Fail(w, http.StatusBadRequest, "invalid")
			return
		}
		s.done(w, s.patch(calendar, id, change))
	}
}

// done answers a request that changed something.
func (s *Server) done(w http.ResponseWriter, e event) {
	if s.loses {
		panic(http.ErrAbortHandler)
	}
	if e == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	httpjson.Write(w, http.StatusOK, e)
}
