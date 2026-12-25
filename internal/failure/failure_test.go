// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package failure_test

import (
	"errors"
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
	const want = `{"error":{"code":"internal","message":"The request could not be completed. The server log has the reason.","details":{"reason":"the disk is full"}}}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != http.StatusInternalServerError || got != want {
		t.Errorf("%d %s", w.Code, got)
	}
	w = httptest.NewRecorder()
	failure.SignInRequired.Answer(w, r, nil)
	if w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), "reason") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

// The sentence is for a person, so the cause and what a client acts on stand
// beside it.
func TestAnswerWith_KeepsTheCauseOutOfTheSentence(t *testing.T) {
	w := httptest.NewRecorder()
	failure.InvalidBody.AnswerWith(w, httptest.NewRequest("GET", "/", nil), errors.New("open /home/me/.wallfacer: no such file"), map[string]any{"task": "x"})
	const want = `{"error":{"code":"invalid_body","message":"The request is not in the expected form.","details":{"reason":"open /home/me/.wallfacer: no such file","task":"x"}}}`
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
