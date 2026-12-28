// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package reply_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/reply"
)

func TestJSON(t *testing.T) {
	type list struct {
		Names []string       `json:"names"`
		Of    map[string]int `json:"of"`
		By    *string        `json:"by"`
		Left  []string       `json:"left,omitempty"`
	}
	rec := httptest.NewRecorder()
	reply.JSON(rec, http.StatusCreated, list{})
	if got, want := rec.Body.String(), `{"names":[],"of":{},"by":null}`+"\n"; rec.Code != http.StatusCreated || got != want {
		t.Errorf("the answer is %d %s, want %s", rec.Code, got, want)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("the type of the answer is %q", got)
	}
}

func TestJSON_OfWhatHasNone(t *testing.T) {
	rec := httptest.NewRecorder()
	reply.JSON(rec, http.StatusOK, map[string]any{"names": []string{"a"}, "wait": make(chan int)})
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"internal"`) || strings.Contains(rec.Body.String(), "names") {
		t.Errorf("the answer is %d %s", rec.Code, rec.Body)
	}
}
