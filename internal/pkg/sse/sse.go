// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package sse writes Server-Sent Events to an http.ResponseWriter.
//
// The package handles the small but repetitive boilerplate every SSE
// handler shares: asserting the writer supports flushing, setting the
// Content-Type / Cache-Control / Connection headers, formatting event
// frames, and emitting heartbeat keepalives. Callers stay imperative
// — drive their own loop, choose what to send — and only delegate the
// wire format.
package sse

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Writer writes Server-Sent Events to an http.ResponseWriter. Construct
// one with New; methods return the underlying io.Writer error so
// callers can break out of their stream loop on client disconnect.
type Writer struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

// ErrNoFlush is returned by New for a connection that cannot send an answer
// piece by piece.
var ErrNoFlush = errors.New("sse: the connection cannot be flushed")

// New sets the response headers of an event stream and returns its writer. It
// writes nothing when it fails.
func New(w http.ResponseWriter) (*Writer, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, ErrNoFlush
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	return &Writer{w: w, flusher: flusher}, nil
}

// NewWriter is New for a caller that leaves the answer to it: it answers 500
// and returns nil when the connection cannot be flushed.
func NewWriter(w http.ResponseWriter) *Writer {
	s, err := New(w)
	if err != nil {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return nil
	}
	return s
}

// Event writes a named SSE event with the given pre-encoded data
// payload and flushes. Pre-marshal JSON yourself, or use JSON for the
// common case.
func (s *Writer) Event(name string, data []byte) error {
	if _, err := fmt.Fprintf(s.w, "event: %s\n", name); err != nil {
		return err
	}
	if err := s.writeData(data); err != nil {
		return err
	}
	if _, err := fmt.Fprint(s.w, "\n"); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

// EventID writes a named event with an SSE id, used by clients that
// reconnect with Last-Event-ID for delta replay. id is written
// verbatim; callers typically format an int64 sequence as decimal.
func (s *Writer) EventID(id, name string, data []byte) error {
	if _, err := fmt.Fprintf(s.w, "id: %s\nevent: %s\n", id, name); err != nil {
		return err
	}
	if err := s.writeData(data); err != nil {
		return err
	}
	if _, err := fmt.Fprint(s.w, "\n"); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

// JSON marshals v as JSON and writes it as a named event. Returns
// the marshal error or the underlying write error.
func (s *Writer) JSON(name string, v any) error {
	data, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		return err
	}
	return s.Event(name, data)
}

// Message writes a frame without an event field. SSE clients dispatch
// these as the default "message" event (EventSource.onmessage). Used
// by streams that never name their events, e.g. a single-purpose
// status feed.
func (s *Writer) Message(data []byte) error {
	if err := s.writeData(data); err != nil {
		return err
	}
	if _, err := fmt.Fprint(s.w, "\n"); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}

func (s *Writer) writeData(data []byte) error {
	for {
		line, rest, found := bytes.Cut(data, []byte{'\n'})
		if _, err := fmt.Fprintf(s.w, "data: %s\n", line); err != nil {
			return err
		}
		if !found {
			return nil
		}
		data = rest
	}
}

// Flush pushes the headers and any buffered frames to the client without
// writing a frame. Call it once after NewWriter so an EventSource sees the
// stream open before the first event arrives.
func (s *Writer) Flush() { s.flusher.Flush() }

// Heartbeat writes a "heartbeat" event with empty data. Sent as a real
// event (not an SSE comment) so the browser EventSource dispatches it
// to JavaScript — the frontend uses heartbeat arrivals to detect stale
// connections and trigger a recovery fetch.
func (s *Writer) Heartbeat() error {
	if _, err := fmt.Fprint(s.w, "event: heartbeat\ndata: {}\n\n"); err != nil {
		return err
	}
	s.flusher.Flush()
	return nil
}
