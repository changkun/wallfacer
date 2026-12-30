// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package githubtest is a GitHub for tests. It has the addresses of a GitHub
// Enterprise Server, so the code under test reaches it by its settings alone.
package githubtest

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Server is a GitHub with one app. Its tokens end when Expire is called.
type Server struct {
	*httptest.Server
	App github.App

	mu       sync.Mutex
	made     int
	code     deviceCode
	pairs    map[string]string // the login of each refresh token that can be used
	valid    map[string]string // the login of each access token
	requests map[string]int
	refused  map[string]http.HandlerFunc
	mux      *http.ServeMux
}

type deviceCode struct {
	device string
	login  string // who allowed it, or ""
	reason string // what GitHub says until then
}

// New starts a GitHub that ends with the test.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{pairs: map[string]string{}, valid: map[string]string{}, requests: map[string]int{}, refused: map[string]http.HandlerFunc{}, mux: http.NewServeMux()}
	s.mux.HandleFunc("POST /login/device/code", s.deviceCode)
	s.mux.HandleFunc("POST /login/oauth/access_token", s.token)
	s.mux.HandleFunc("GET /api/v3/user", func(w http.ResponseWriter, r *http.Request) {
		httpjson.Write(w, http.StatusOK, map[string]string{"login": s.Login(r)})
	})
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	s.App = github.App{URL: s.URL, ClientID: "Iv1.test", Name: "wallfacer-test"}
	return s
}

// serve counts the requests and lets none without a valid token to the API.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests[r.Method+" "+r.URL.Path]++
	refuse := s.refused[r.URL.Path]
	_, known := s.valid[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	s.mu.Unlock()
	switch {
	case refuse != nil:
		refuse(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/") && !known:
		httpjson.Write(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
	default:
		s.mux.ServeHTTP(w, r)
	}
}

// Handle answers an address of the API, such as "GET /api/v3/repos/a/b". The
// caller has a valid token.
func (s *Server) Handle(pattern string, answer http.HandlerFunc) { s.mux.HandleFunc(pattern, answer) }

// Refuse answers path with answer instead of its own, until answer is nil.
func (s *Server) Refuse(path string, answer http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused[path] = answer
}

// Requests returns how often an address such as "GET /api/v3/user" was asked.
func (s *Server) Requests(address string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[address]
}

// Login returns the person whose token r carries.
func (s *Server) Login(r *http.Request) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.valid[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
}

// Connected returns what a connection of login keeps, as after a sign-in with a
// code. A test that is not about the sign-in has no need to wait for one.
func (s *Server) Connected(login string) *Kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	access, refresh := s.issue(login)
	value, err := json.Marshal(map[string]any{
		"url": s.App.URL, "client_id": s.App.ClientID, "login": login,
		"access_token": access, "refresh_token": refresh, "expiry": time.Now().Add(8 * time.Hour),
	}, jsonopt.Write)
	if err != nil {
		panic(err) // strings and a time
	}
	return &Kept{value: string(value)}
}

// issue makes a pair of tokens and ends the access token before it.
func (s *Server) issue(login string) (access, refresh string) {
	s.made++
	access, refresh = fmt.Sprintf("ghu_%d", s.made), fmt.Sprintf("ghr_%d", s.made)
	clear(s.valid)
	s.valid[access], s.pairs[refresh] = login, login
	return access, refresh
}

// Kept keeps a connection for as long as the test runs.
type Kept struct {
	mu    sync.Mutex
	value string
	fail  error
}

// Load returns what was saved last.
func (k *Kept) Load() (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.value, nil
}

// Save keeps value, unless Fail was called.
func (k *Kept) Save(value string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail == nil {
		k.value = value
	}
	return k.fail
}

// Delete forgets the value.
func (k *Kept) Delete() error { return k.Save("") }

// Fail lets Save return err from now on.
func (k *Kept) Fail(err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.fail = err
}

// Graph answers the GraphQL API. answer gets the first word of the query's first
// field, such as "viewer" or "enqueuePullRequest", and returns the whole answer
// with its data.
func (s *Server) Graph(answer func(field, query string, vars map[string]any) any) {
	s.Handle("POST /api/graphql", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.UnmarshalRead(r.Body, &in, jsonopt.Read); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, inside, _ := strings.Cut(in.Query, "{")
		field := strings.TrimSpace(inside)
		if end := strings.IndexAny(field, " ({\n"); end >= 0 {
			field = field[:end]
		}
		// What is not there is null at GitHub, and a test writes it as a nil map.
		said, err := json.Marshal(answer(field, in.Query, in.Variables), jsonopt.Write)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(said)
	})
}

// Allow enters the code that was given last, as login.
func (s *Server) Allow(login string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code.login = login
}

// Answer lets the code that was given last be answered with reason, such as
// "access_denied".
func (s *Server) Answer(reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code.reason = reason
}

// Expire ends all tokens of the API. They can be renewed.
func (s *Server) Expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.valid)
}

// Revoke ends all connections, as a person does in their settings.
func (s *Server) Revoke() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.valid)
	clear(s.pairs)
}

func (s *Server) deviceCode(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("client_id") != s.App.ClientID {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.made++
	s.code = deviceCode{device: fmt.Sprintf("device-%d", s.made), reason: "authorization_pending"}
	httpjson.Write(w, http.StatusOK, map[string]any{
		"device_code": s.code.device, "user_code": fmt.Sprintf("ABCD-%04d", s.made),
		"verification_uri": s.URL + "/login/device", "expires_in": 900, "interval": 1,
	})
}

// token answers as GitHub does: a refusal has the status of a success.
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	refuse := func(reason string) { httpjson.Write(w, http.StatusOK, map[string]string{"error": reason}) }
	var login string
	switch r.FormValue("grant_type") {
	case "refresh_token":
		old := r.FormValue("refresh_token")
		who, known := s.pairs[old]
		if !known {
			refuse("bad_refresh_token")
			return
		}
		delete(s.pairs, old)
		login = who
	case "urn:ietf:params:oauth:grant-type:device_code":
		if r.FormValue("device_code") != s.code.device {
			refuse("incorrect_device_code")
			return
		}
		if s.code.login == "" {
			refuse(s.code.reason)
			return
		}
		login = s.code.login
	default:
		refuse("unsupported_grant_type")
		return
	}
	access, refresh := s.issue(login)
	httpjson.Write(w, http.StatusOK, map[string]any{
		"access_token": access, "refresh_token": refresh, "expires_in": 28800, "refresh_token_expires_in": 15897600, "token_type": "bearer",
	})
}
