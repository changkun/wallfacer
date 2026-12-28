// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package sse

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// nonFlushingRecorder embeds httptest.ResponseRecorder and hides the
// Flush method via a wrapper that intentionally does NOT implement
// http.Flusher, so we can exercise the streaming-unsupported branch.
type nonFlushingRecorder struct {
	rec *httptest.ResponseRecorder
}

func (n *nonFlushingRecorder) Header() http.Header         { return n.rec.Header() }
func (n *nonFlushingRecorder) Write(b []byte) (int, error) { return n.rec.Write(b) }
func (n *nonFlushingRecorder) WriteHeader(code int)        { n.rec.WriteHeader(code) }

func open(t *testing.T, w http.ResponseWriter) *Writer {
	t.Helper()
	s, err := New(w)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNew_SetsHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	open(t, rec)
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
	if got := rec.Header().Get("Connection"); got != "keep-alive" {
		t.Errorf("Connection = %q, want keep-alive", got)
	}
}

func TestNew_NoFlusher(t *testing.T) {
	rec := httptest.NewRecorder()
	if _, err := New(&nonFlushingRecorder{rec: rec}); !errors.Is(err, ErrNoFlush) {
		t.Errorf("err = %v, want ErrNoFlush", err)
	}
	if len(rec.Header()) != 0 {
		t.Errorf("headers %v were set; the caller still has to answer", rec.Header())
	}
}

func TestEvent_MultilineData(t *testing.T) {
	rec := httptest.NewRecorder()
	s := open(t, rec)
	if err := s.Event("update", []byte("line one\nline two")); err != nil {
		t.Fatalf("Event: %v", err)
	}
	got := rec.Body.String()
	want := "event: update\ndata: line one\ndata: line two\n\n"
	if got != want {
		t.Errorf("frame = %q, want %q", got, want)
	}
}

func TestEventID_MultilineData(t *testing.T) {
	rec := httptest.NewRecorder()
	s := open(t, rec)
	if err := s.EventID("42", "delta", []byte("first\nsecond")); err != nil {
		t.Fatalf("EventID: %v", err)
	}
	got := rec.Body.String()
	want := "id: 42\nevent: delta\ndata: first\ndata: second\n\n"
	if got != want {
		t.Errorf("frame = %q, want %q", got, want)
	}
}

func TestJSON_EncodesAndWrites(t *testing.T) {
	rec := httptest.NewRecorder()
	s := open(t, rec)
	if err := s.JSON("snapshot", map[string][]int{"n": {7}, "none": nil}); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if got, want := rec.Body.String(), "event: snapshot\ndata: {\"n\":[7],\"none\":[]}\n\n"; got != want {
		t.Errorf("frame = %q, want %q", got, want)
	}
}

func TestMessage_MultilineData(t *testing.T) {
	rec := httptest.NewRecorder()
	s := open(t, rec)
	if err := s.Message([]byte("one\ntwo")); err != nil {
		t.Fatalf("Message: %v", err)
	}
	got := rec.Body.String()
	want := "data: one\ndata: two\n\n"
	if got != want {
		t.Errorf("frame = %q, want %q", got, want)
	}
}

func TestHeartbeat_Format(t *testing.T) {
	rec := httptest.NewRecorder()
	s := open(t, rec)
	if err := s.Heartbeat(); err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	got := rec.Body.String()
	want := "event: heartbeat\ndata: {}\n\n"
	if got != want {
		t.Errorf("heartbeat = %q, want %q", got, want)
	}
}
