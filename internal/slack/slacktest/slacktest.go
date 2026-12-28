// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package slacktest is a Slack for tests: one place that takes messages, and refuses in the
// words in which Slack does.
package slacktest

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

const path = "/services/T0/B0/only-for-tests"

// A Refusal is how the server answers in place of taking a message.
type Refusal struct {
	Status     int
	Word       string
	RetryAfter int
}

// The ways in which Slack refuses.
var (
	Removed     = Refusal{Status: http.StatusNotFound, Word: "no_service"}
	Archived    = Refusal{Status: http.StatusGone, Word: "channel_is_archived"}
	Prohibited  = Refusal{Status: http.StatusForbidden, Word: "action_prohibited"}
	Invalid     = Refusal{Status: http.StatusBadRequest, Word: "invalid_payload"}
	TooMany     = Refusal{Status: http.StatusTooManyRequests, RetryAfter: 30}
	Unavailable = Refusal{Status: http.StatusServiceUnavailable}
)

// A Message is one that the server has taken.
type Message struct {
	Text   string // for the notification
	Blocks []string
}

// Server is a Slack that ends with the test.
type Server struct {
	URL     string // of the service
	Address string // of its place

	mu      sync.Mutex
	taken   []Message
	refusal Refusal
}

// New starts a server.
func New(t testing.TB) *Server {
	s := &Server{}
	server := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(server.Close)
	s.URL, s.Address = server.URL, server.URL+path
	return s
}

// Refuse has the server refuse each message, until the refusal is the zero one.
func (s *Server) Refuse(how Refusal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusal = how
}

// Taken returns the messages since the last time.
func (s *Server) Taken() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := s.taken
	s.taken = nil
	return taken
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	var m struct {
		Text   string `json:"text"`
		Blocks []struct {
			Type string `json:"type"`
			Text struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Verbatim bool   `json:"verbatim"`
			} `json:"text"`
		} `json:"blocks"`
	}
	raw, err := io.ReadAll(r.Body)
	if err == nil {
		err = json.Unmarshal(raw, &m, jsonopt.Read)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	how := s.refusal
	switch {
	case r.URL.Path != path:
		how = Removed
	case err != nil || r.Method != http.MethodPost || m.Text == "":
		how = Invalid
	}
	taken := Message{Text: m.Text}
	for _, b := range m.Blocks {
		if b.Type != "section" || b.Text.Type != "mrkdwn" || !b.Text.Verbatim || b.Text.Text == "" || len(b.Text.Text) > 3000 {
			how = Invalid
		}
		taken.Blocks = append(taken.Blocks, b.Text.Text)
	}
	if how != (Refusal{}) {
		if how.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(how.RetryAfter))
		}
		w.WriteHeader(how.Status)
		_, _ = w.Write([]byte(how.Word)) // the test sees what it gets
		return
	}
	s.taken = append(s.taken, taken)
	_, _ = w.Write([]byte("ok"))
}
