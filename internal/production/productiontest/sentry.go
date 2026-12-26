// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package productiontest has a server that answers like Sentry, for tests and the demo.
package productiontest

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"
)

// The names that the server knows.
const (
	Organization = "acme"
	Key          = "sntrys_only-reads"
)

// An Issue is an error that the server has.
type Issue struct {
	ID, Title    string
	Count, Users int
	First, Last  time.Time
	Release      string
	// Frames are the places of its newest event as the service lists them, the outermost
	// first. Without any there is no event.
	Frames []Frame
}

// A Frame is one place in the code.
type Frame struct {
	File  string
	Line  int
	InApp bool
}

// Sentry is a server with one organization. It answers questions like the service, and
// refuses everything else.
type Sentry struct {
	URL string

	mu     sync.Mutex
	issues []Issue
	limit  time.Time
	asked  []*url.URL
}

// NewSentry starts a server that ends with the test.
func NewSentry(t testing.TB) *Sentry {
	s := &Sentry{}
	mux := http.NewServeMux()
	base := "GET /api/0/organizations/" + Organization + "/issues/"
	mux.HandleFunc(base+"{$}", s.list)
	mux.HandleFunc(base+"{id}/{$}", s.issue)
	mux.HandleFunc(base+"{id}/events/latest/{$}", s.event)
	server := httptest.NewServer(s.checked(mux))
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

// Set gives the server its issues.
func (s *Sentry) Set(issues ...Issue) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.issues = issues
}

// Limit has the server take no question until a time.
func (s *Sentry) Limit(until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limit = until
}

// Asked returns the questions since the last time.
func (s *Sentry) Asked() []*url.URL {
	s.mu.Lock()
	defer s.mu.Unlock()
	asked := s.asked
	s.asked = nil
	return asked
}

func (s *Sentry) checked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.asked = append(s.asked, r.URL)
		limit := s.limit
		s.mu.Unlock()
		switch {
		case r.Header.Get("Authorization") != "Bearer "+Key:
			httpjson.Write(w, http.StatusUnauthorized, map[string]string{"detail": "Invalid token"})
		case time.Now().Before(limit):
			w.Header().Set("X-Sentry-Rate-Limit-Reset", strconv.FormatInt(limit.Unix(), 10))
			httpjson.Write(w, http.StatusTooManyRequests, map[string]string{"detail": "You are attempting to use this endpoint too frequently."})
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func (s *Sentry) list(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := []map[string]any{}
	for _, i := range s.issues {
		all = append(all, s.show(i))
	}
	httpjson.Write(w, http.StatusOK, all)
}

func (s *Sentry) show(i Issue) map[string]any {
	return map[string]any{
		"id": i.ID, "title": i.Title, "count": strconv.Itoa(i.Count), "userCount": i.Users,
		"firstSeen": i.First, "lastSeen": i.Last, "permalink": s.URL + "/issues/" + i.ID + "/", "status": "unresolved",
	}
}

func (s *Sentry) find(w http.ResponseWriter, r *http.Request) (Issue, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at := slices.IndexFunc(s.issues, func(i Issue) bool { return i.ID == r.PathValue("id") })
	if at < 0 {
		httpjson.Write(w, http.StatusNotFound, map[string]string{"detail": "The requested resource does not exist"})
		return Issue{}, false
	}
	return s.issues[at], true
}

func (s *Sentry) issue(w http.ResponseWriter, r *http.Request) {
	i, ok := s.find(w, r)
	if !ok {
		return
	}
	shown := maps.Clone(s.show(i))
	shown["firstRelease"] = nil
	if i.Release != "" {
		shown["firstRelease"] = map[string]any{"version": i.Release}
	}
	httpjson.Write(w, http.StatusOK, shown)
}

func (s *Sentry) event(w http.ResponseWriter, r *http.Request) {
	i, ok := s.find(w, r)
	if !ok {
		return
	}
	if len(i.Frames) == 0 {
		httpjson.Write(w, http.StatusNotFound, map[string]string{"detail": "Event not found"})
		return
	}
	frames := []map[string]any{}
	for _, f := range i.Frames {
		frames = append(frames, map[string]any{"filename": f.File, "lineNo": f.Line, "inApp": f.InApp})
	}
	cause := map[string]any{"type": "Error", "stacktrace": map[string]any{"frames": []map[string]any{{"filename": "cause.js", "lineNo": 1, "inApp": true}}}}
	httpjson.Write(w, http.StatusOK, map[string]any{
		"id": "e1", "user": map[string]string{"email": "someone@example.com"},
		"entries": []map[string]any{
			{"type": "breadcrumbs", "data": map[string]any{"values": []map[string]any{{"message": "clicked"}}}},
			{"type": "exception", "data": map[string]any{"values": []map[string]any{cause, {"type": "TypeError", "stacktrace": map[string]any{"frames": frames}}}}},
			{"type": "request", "data": map[string]any{"url": "https://tally.example/week"}},
		},
	})
}
