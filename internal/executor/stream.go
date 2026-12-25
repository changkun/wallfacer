// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"bytes"
	"io"
	"sync"
)

// stream holds what a process wrote until somebody reads it. A write never
// waits for a reader, so a process cannot hang because its caller reads the
// other stream first, or none.
type stream struct {
	mu     sync.Mutex
	ready  *sync.Cond
	buf    bytes.Buffer
	ended  bool // no more writes
	closed bool // no more reads
}

func newStream() *stream {
	s := &stream{}
	s.ready = sync.NewCond(&s.mu)
	return s
}

func (s *stream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.buf.Write(p)
		s.ready.Broadcast()
	}
	return len(p), nil
}

// end lets readers finish once they have read everything.
func (s *stream) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended = true
	s.ready.Broadcast()
}

// Read waits for output and returns io.EOF after the last of it.
func (s *stream) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.buf.Len() == 0 && !s.ended && !s.closed && len(p) > 0 {
		s.ready.Wait()
	}
	switch {
	case s.closed:
		return 0, io.ErrClosedPipe
	case s.buf.Len() == 0 && len(p) > 0:
		return 0, io.EOF
	}
	return s.buf.Read(p)
}

// Close drops what is unread and whatever is still written.
func (s *stream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.buf = bytes.Buffer{}
	s.ready.Broadcast()
	return nil
}
