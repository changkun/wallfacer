// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package sse

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// brokenStream is a client that goes away: it accepts the first ok writes and
// fails every later one.
type brokenStream struct {
	*httptest.ResponseRecorder
	ok int
}

var errGone = errors.New("client gone")

func (b *brokenStream) Write(p []byte) (int, error) {
	if b.ok == 0 {
		return 0, errGone
	}
	b.ok--
	return b.ResponseRecorder.Write(p)
}

// TestWriteErrorEndsTheFrame checks that a frame cut off at any of its writes
// reports the client's error, which is what ends a stream loop, and is not
// flushed as if it were complete.
func TestWriteErrorEndsTheFrame(t *testing.T) {
	data := []byte("a\nb")
	cases := []struct {
		name   string
		writes int
		send   func(*Writer) error
	}{
		{"Event", 4, func(w *Writer) error { return w.Event("update", data) }},
		{"EventID", 4, func(w *Writer) error { return w.EventID("7", "update", data) }},
		{"Message", 3, func(w *Writer) error { return w.Message(data) }},
		{"JSON", 3, func(w *Writer) error { return w.JSON("update", map[string]int{"x": 1}) }},
		{"Heartbeat", 1, func(w *Writer) error { return w.Heartbeat() }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for ok := range c.writes {
				rec := httptest.NewRecorder()
				w := NewWriter(&brokenStream{ResponseRecorder: rec, ok: ok})
				if err := c.send(w); !errors.Is(err, errGone) {
					t.Errorf("after %d writes: err = %v, want the client's error", ok, err)
				}
				if rec.Flushed {
					t.Errorf("after %d writes: the partial frame was flushed", ok)
				}
			}
			rec := httptest.NewRecorder()
			if err := c.send(NewWriter(&brokenStream{ResponseRecorder: rec, ok: c.writes})); err != nil || !rec.Flushed {
				t.Errorf("whole frame: err = %v, flushed = %v; want no error and a flush", err, rec.Flushed)
			}
		})
	}
}

func TestJSONWritesNothingForAValueThatDoesNotEncode(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := NewWriter(rec).JSON("update", func() {}); err == nil {
		t.Error("JSON returned no error for a function value")
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want nothing", rec.Body.String())
	}
}

func TestFlushOpensTheStream(t *testing.T) {
	rec := httptest.NewRecorder()
	NewWriter(rec).Flush()
	if !rec.Flushed || rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("flushed = %v, status = %d, body = %q; want the headers alone", rec.Flushed, rec.Code, rec.Body.String())
	}
}
