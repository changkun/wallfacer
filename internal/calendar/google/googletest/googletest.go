// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package googletest is a Google for tests, with the sign-in and the calendars of one
// person.
package googletest

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/calendar/google"
	"latere.ai/x/wallfacer/internal/oauth"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// Server is a Google that knows one app. Set its fields before it is asked.
type Server struct {
	*httptest.Server
	Service google.Service
	App     google.App

	Denies    bool     // the person does not allow it
	Leaves    string   // a scope that the person does not allow, by its last part
	Calendars []string // entries of the list, as JSON
	Page      int      // how many items a page has, 0 for all

	mu       sync.Mutex
	made     int
	codes    map[string]url.Values // the question for which each code was given
	refresh  map[string][]string   // the connections that are valid, with what they are for
	access   map[string][]string   // the tokens for requests, too
	events   map[string][]event    // of each calendar
	requests []string              // the paths that were asked for, and the queries of the API
	refuse   http.HandlerFunc
	serve    http.HandlerFunc // what refuse was called in place of
	loses    bool             // see LoseAnswers
	mails    int
}

// New starts a Google that ends with the test.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{
		App:   google.App{ClientID: "1.apps.example.com", ClientSecret: "not-so-secret"},
		codes: map[string]url.Values{}, refresh: map[string][]string{}, access: map[string][]string{}, events: map[string][]event{},
		Calendars: []string{`{"id":"ana@example.com","summary":"ana@example.com","backgroundColor":"#0b8043","accessRole":"owner","primary":true,"selected":true}`},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth", s.authorize)
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("POST /revoke", s.revoke)
	mux.HandleFunc("GET /v3/users/me/calendarList", s.api(s.list(func(*http.Request) []string { return s.Calendars })))
	mux.HandleFunc("GET /v3/calendars/{calendar}/events", s.api(s.list(s.eventsOf)))
	mux.HandleFunc("POST /v3/calendars/{calendar}/events", s.api(s.insert))
	mux.HandleFunc("/v3/calendars/{calendar}/events/{id}", s.api(s.one))
	s.Server = httptest.NewServer(mux)
	// Whoever asks after Close is refused a connection. On one from before, it could write its
	// request without having seen that it was closed, and would not know what became of it.
	s.Config.SetKeepAlivesEnabled(false)
	t.Cleanup(s.Close)
	s.Service = google.Service{Authorize: s.URL + "/auth", Token: s.URL + "/token", Revoke: s.URL + "/revoke", API: s.URL + "/v3"}
	return s
}

// Refuse has the API answer with refuse, until it is called with nil.
func (s *Server) Refuse(refuse http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refuse = refuse
}

// GoAway ends the server, and returns when a connection to it is refused. The system goes on taking
// connections for a moment after Close when a program is started at that time: until it runs, it has
// a copy of all that this one has open. A request on such a connection was sent, and is lost.
func (s *Server) GoAway(t testing.TB) {
	t.Helper()
	s.Close()
	testwait.Until(t, func() bool {
		conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", s.Listener.Addr().String())
		if err == nil {
			_ = conn.Close() // nothing was sent
		}
		return err != nil
	}, "the end of the server")
}

// Pass is for a function given to Refuse, and answers as if there were none.
func (s *Server) Pass(w http.ResponseWriter, r *http.Request) { s.serve(w, r) }

// Expire ends the tokens for requests, before their time.
func (s *Server) Expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.access)
}

// End ends the connections, as Google does with those of an app in testing.
func (s *Server) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.refresh)
	clear(s.access)
}

// Connected returns how many connections are valid.
func (s *Server) Connected() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.refresh)
}

// Requests returns what was asked for, in the order of it. Those that change something
// begin with their method.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Browse does what the browser and the person do with an address of the sign-in. It does
// not wait for them, but the end of the test does.
func (s *Server) Browse(t testing.TB, address string) {
	t.Helper()
	done := make(chan struct{})
	t.Cleanup(func() { <-done })
	go func() {
		defer close(done)
		// The context of the test ends before its cleanup.
		req, err := http.NewRequestWithContext(context.WithoutCancel(t.Context()), http.MethodGet, address, nil)
		if err != nil {
			t.Errorf("open a page: %v", err)
			return
		}
		resp, err := s.Client().Do(req)
		if err != nil {
			t.Errorf("open a page: %v", err)
			return
		}
		_ = resp.Body.Close()
	}()
}

func (s *Server) next(what string) string {
	s.made++
	return fmt.Sprintf("%s-%d", what, s.made)
}

// authorize sends the browser back with a code, or shows a page of its own when the
// question is not as it should be.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.URL.Path)
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || back.Hostname() != "127.0.0.1" || back.Scheme != "http" || q.Get("client_id") != s.App.ClientID ||
		q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("access_type") != "offline" || q.Get("prompt") != "consent" {
		http.Error(w, "Error 400: invalid_request", http.StatusBadRequest)
		return
	}
	answer := url.Values{"state": {q.Get("state")}}
	if s.Denies {
		answer.Set("error", "access_denied")
	} else {
		code := s.next("code")
		s.codes[code] = q
		answer.Set("code", code)
	}
	back.RawQuery = answer.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.URL.Path)
	refuse := func(code string) { httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": code}) }
	if r.PostFormValue("client_id") != s.App.ClientID || r.PostFormValue("client_secret") != s.App.ClientSecret {
		httpjson.Write(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	answer := map[string]any{"expires_in": 3599, "token_type": "Bearer"}
	var allowed []string
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		q, ok := s.codes[r.PostFormValue("code")]
		delete(s.codes, r.PostFormValue("code"))
		if !ok || q.Get("redirect_uri") != r.PostFormValue("redirect_uri") || q.Get("code_challenge") != oauth.S256Challenge(r.PostFormValue("code_verifier")) {
			refuse("invalid_grant")
			return
		}
		allowed = slices.DeleteFunc(strings.Fields(q.Get("scope")), func(scope string) bool { return s.Leaves != "" && strings.HasSuffix(scope, s.Leaves) })
		refresh := s.next("refresh")
		s.refresh[refresh] = allowed
		answer["refresh_token"], answer["scope"] = refresh, strings.Join(allowed, " ")
	case "refresh_token":
		var ok bool
		if allowed, ok = s.refresh[r.PostFormValue("refresh_token")]; !ok {
			refuse("invalid_grant")
			return
		}
	default:
		refuse("unsupported_grant_type")
		return
	}
	access := s.next("access")
	s.access[access] = allowed
	answer["access_token"] = access
	httpjson.Write(w, http.StatusOK, answer)
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.URL.Path)
	if _, ok := s.refresh[r.PostFormValue("token")]; !ok {
		httpjson.Write(w, http.StatusBadRequest, map[string]string{"error": "invalid_token"})
		return
	}
	delete(s.refresh, r.PostFormValue("token"))
	clear(s.access)
}

// api has serve answer whoever has a valid token.
func (s *Server) api(serve http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		asked := strings.TrimPrefix(r.URL.Path, "/v3") + "?" + r.URL.RawQuery
		if r.Method != http.MethodGet {
			asked = r.Method + " " + asked
		}
		s.requests = append(s.requests, asked)
		if s.scopesOf(r) == nil {
			Fail(w, http.StatusUnauthorized, "authError")
			return
		}
		if s.refuse != nil {
			s.serve = serve
			s.refuse(w, r)
			return
		}
		serve(w, r)
	}
}

// scopesOf returns what the token of a request is for, or nil when it is not valid.
func (s *Server) scopesOf(r *http.Request) []string {
	return s.access[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
}

func (s *Server) eventsOf(r *http.Request) []string {
	at := func(name string) time.Time {
		t, _ := time.Parse(time.RFC3339, r.URL.Query().Get(name)) // The zero time is for all.
		return t
	}
	var all []string
	for _, e := range s.listed(r.PathValue("calendar"), at("timeMin"), at("timeMax")) {
		raw, err := json.Marshal(e, jsonopt.Write)
		if err != nil {
			panic(err)
		}
		all = append(all, string(raw))
	}
	return all
}

// list answers with a page of a list.
func (s *Server) list(items func(r *http.Request) []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		all := items(r)
		first, _ := strconv.Atoi(r.URL.Query().Get("pageToken")) // 0 for the first page
		size := s.Page
		if size == 0 {
			size = len(all)
		}
		end := min(first+size, len(all))
		answer := struct {
			Items []jsontext.Value `json:"items"`
			Next  string           `json:"nextPageToken,omitempty"`
		}{}
		for _, item := range all[first:end] {
			answer.Items = append(answer.Items, jsontext.Value(item))
		}
		if end < len(all) {
			answer.Next = strconv.Itoa(end)
		}
		httpjson.Write(w, http.StatusOK, answer)
	}
}

// Fail writes an error as the API does.
func Fail(w http.ResponseWriter, status int, reason string) {
	raw, err := json.Marshal(map[string]any{"error": map[string]any{
		"code": status, "message": "No.", "errors": []map[string]string{{"domain": "usageLimits", "reason": reason, "message": "No."}},
	}}, jsonopt.Write)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}
