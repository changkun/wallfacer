// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package failure_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/failure"
)

func TestAnswer(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	failure.Internal.Answer(w, r, errors.New("the disk is full"))
	const want = `{"error":{"code":"internal","message":"Something went wrong. See the server log.","details":{"reason":"the disk is full"}}}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusInternalServerError || got != want {
		t.Errorf("%d %s", w.Code, got)
	}
	w = httptest.NewRecorder()
	failure.SignInRequired.Answer(w, r, nil)
	if w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), "reason") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// A page that is closed gives its requests up, and git is ended with them. That is no fault that
// somebody has to look for in the log.
func TestAnswer_LogsNoRequestThatWasGivenUp(t *testing.T) {
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	r := httptest.NewRequestWithContext(ctx, "GET", "/diff", nil)
	for _, want := range []int{1, 1} {
		failure.Internal.Answer(httptest.NewRecorder(), r, errors.New("git: signal: killed"))
		if n := strings.Count(log.String(), "signal: killed"); n != want {
			t.Errorf("the log has the fault %d times, want %d:\n%s", n, want, &log)
		}
		leave()
	}
}

// The sentence is for a person, so the cause and what a client acts on stand
// beside it.
func TestAnswerWith_KeepsTheCauseOutOfTheSentence(t *testing.T) {
	w := httptest.NewRecorder()
	failure.InvalidBody.AnswerWith(w, httptest.NewRequest("GET", "/", nil), errors.New("open /home/me/.latere: no such file"), map[string]any{"task": "x"})
	const want = `{"error":{"code":"invalid_body","message":"The request is not valid.","details":{"reason":"open /home/me/.latere: no such file","task":"x"}}}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusBadRequest || got != want {
		t.Errorf("%d %s", w.Code, got)
	}
}

func TestNew_RefusesWhatAClientOrAReaderCannotUse(t *testing.T) {
	const sentence = "This does not work. Try again."
	for name, declare := range map[string]func(){
		"the code of another failure": func() { failure.New(http.StatusTeapot, "internal", sentence) },
		"a status of success":         func() { failure.New(http.StatusOK, "status_ok", sentence) },
		"a status that is none":       func() { failure.New(599, "status_none", sentence) },
		"a code with a space":         func() { failure.New(http.StatusTeapot, "no code", sentence) },
		"no message":                  func() { failure.New(http.StatusTeapot, "message_none", "") },
		"no capital letter":           func() { failure.New(http.StatusTeapot, "message_small", "this does not work.") },
		"no end":                      func() { failure.New(http.StatusTeapot, "message_open", "This does not work") },
		"a value left out":            func() { failure.New(http.StatusTeapot, "message_verb", "This is %s.") },
		"a name of a field":           func() { failure.New(http.StatusTeapot, "message_field", "The org_id is wrong.") },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("the failure was declared")
				}
			}()
			declare()
		})
	}
}

// The logic says of what kind a refusal is, and a client gets the status that this stands for.
func TestKind_IsAStatus(t *testing.T) {
	f := failure.New(failure.Conflict, "kind_of_test", "This does not fit.")
	w := httptest.NewRecorder()
	f.Answer(w, httptest.NewRequest("GET", "/", nil), nil)
	if w.Code != http.StatusConflict || f.Status() != http.StatusConflict {
		t.Errorf("answered with %d, the status is %d", w.Code, f.Status())
	}
}

func TestOfServer(t *testing.T) {
	for f, want := range map[failure.Failure]bool{
		failure.InvalidBody:    false,
		failure.SignInRequired: false,
		failure.BodyTooLarge:   false,
		failure.Internal:       true,
		failure.New(failure.Upstream, "away_of_test", "It does not answer."): true,
	} {
		if f.OfServer() != want {
			t.Errorf("%s: it is the server's fault: %t, want %t", f.Code(), !want, want)
		}
	}
}

func TestDecode(t *testing.T) {
	type name struct {
		Name string `json:"name"`
	}
	decode, optional := failure.Decode[name], failure.DecodeOptional[name]
	for _, c := range []struct {
		body   string
		decode func(http.ResponseWriter, *http.Request) (*name, bool)
		want   int
		name   string
	}{
		{`{"name":"ada"}`, decode, http.StatusOK, "ada"},
		{`{"title":"ada"}`, decode, http.StatusBadRequest, ""},
		{`{"name":"ada"} {"name":"b"}`, decode, http.StatusBadRequest, ""},
		{``, decode, http.StatusBadRequest, ""},
		{`{"name":"` + strings.Repeat("x", 200) + `"}`, decode, http.StatusRequestEntityTooLarge, ""},
		{``, optional, http.StatusOK, ""},
		{`{"name":"ada"}`, optional, http.StatusOK, "ada"},
		{`{`, optional, http.StatusBadRequest, ""},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(c.body))
		r.Body = http.MaxBytesReader(w, r.Body, 100)
		v, ok := c.decode(w, r)
		if w.Code != c.want || ok != (c.want == http.StatusOK) || ok && v.Name != c.name {
			t.Errorf("%.40s: %d %s", c.body, w.Code, w.Body)
		}
	}
}
