// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func decodeFailure(t *testing.T, w *httptest.ResponseRecorder) httpjson.Error {
	t.Helper()
	var env httpjson.ErrorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env, jsonopt.Read); err != nil {
		t.Fatalf("the answer is no error envelope: %v\n%s", err, w.Body)
	}
	return env.Error
}

func TestFailSeparatesTheSentenceFromTheReason(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/tasks/x", nil)

	failWith(w, r, failTaskNotFound, errors.New("open /home/me/.wallfacer: no such file"), map[string]any{"task": "x"})

	got := decodeFailure(t, w)
	if w.Code != http.StatusNotFound || got.Code != "task_not_found" || got.Message != failTaskNotFound.message {
		t.Errorf("answer = %d %+v", w.Code, got)
	}
	if strings.Contains(got.Message, "/home/me") {
		t.Errorf("the sentence carries the reason: %q", got.Message)
	}
	if got.Details["reason"] != "open /home/me/.wallfacer: no such file" || got.Details["task"] != "x" {
		t.Errorf("details = %v", got.Details)
	}
}

// Every declared sentence is read by a person, so it has the form of one.
func TestFailuresReadAsSentences(t *testing.T) {
	t.Parallel()
	code := regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)
	for _, f := range failures {
		if !code.MatchString(f.code) {
			t.Errorf("code %q is not in snake case", f.code)
		}
		if f.status < 400 || http.StatusText(f.status) == "" {
			t.Errorf("%s: status %d is no failure", f.code, f.status)
		}
		first, last := f.message[:1], f.message[len(f.message)-1:]
		if first != strings.ToUpper(first) || (last != "." && last != "?") {
			t.Errorf("%s: %q is not a full sentence", f.code, f.message)
		}
		for _, inside := range []string{"%", "UUID", "nil", "handler", "store ", "_"} {
			if strings.Contains(f.message, inside) {
				t.Errorf("%s: %q contains %q, which the reader cannot place", f.code, f.message, inside)
			}
		}
	}
}

func TestNewFailureRefusesACodeInUse(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("the code of another failure was accepted")
		}
	}()
	newFailure(http.StatusBadRequest, failTaskNotFound.code, "Another sentence.")
}

func TestDecodeBody(t *testing.T) {
	t.Parallel()
	type body struct {
		Name string `json:"name"`
	}
	for _, tc := range []struct {
		name, body string
		optional   bool
		limit      int64
		want       string // the name read, or the code of the failure
	}{
		{name: "value", body: `{"name":"a"}`, want: "a"},
		{name: "unknown field", body: `{"title":"a"}`, want: "invalid_body"},
		{name: "second value", body: `{"name":"a"} {"name":"b"}`, want: "invalid_body"},
		{name: "no body", body: "", want: "invalid_body"},
		{name: "no optional body", body: "", optional: true, want: ""},
		{name: "broken optional body", body: `{`, optional: true, want: "invalid_body"},
		{name: "too large", body: `{"name":"` + strings.Repeat("a", 64) + `"}`, limit: 16, want: "body_too_large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			if tc.limit > 0 {
				r.Body = http.MaxBytesReader(w, r.Body, tc.limit)
			}
			read := decodeBody[body]
			if tc.optional {
				read = decodeOptionalBody[body]
			}
			v, ok := read(w, r)
			var got string
			if ok {
				got = v.Name
			} else {
				got = decodeFailure(t, w).Code
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
