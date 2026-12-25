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

func TestNew_ACodeIsDeclaredOnce(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a second failure took the code of the first")
		}
	}()
	failure.New(http.StatusTeapot, "internal", "Another sentence.")
}

func TestDecode(t *testing.T) {
	type name struct {
		Name string `json:"name"`
	}
	for body, want := range map[string]int{
		`{"name":"ada"}`:              http.StatusOK,
		`{"title":"ada"}`:             http.StatusBadRequest,
		`{"name":"ada"} {"name":"b"}`: http.StatusBadRequest,
		``:                            http.StatusBadRequest,
		`{"name":"` + long + `"}`:     http.StatusRequestEntityTooLarge,
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Body = http.MaxBytesReader(w, r.Body, 100)
		v, ok := failure.Decode[name](w, r)
		if w.Code != want || ok != (want == http.StatusOK) || ok && v.Name != "ada" {
			t.Errorf("%.40s: %d %s", body, w.Code, w.Body)
		}
	}
}

var long = strings.Repeat("x", 200)
