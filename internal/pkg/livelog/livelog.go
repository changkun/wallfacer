// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package livelog provides a concurrency-safe append-only byte buffer with
// multiple independent readers. It is used to copy what an agent or another program
// prints while it runs, so that HTTP handlers can serve live output.
package livelog

import (
	"bytes"
	"context"
	"io"
	"sync"
)

// Log is a concurrency-safe, append-only byte buffer that supports
// multiple independent readers. Writers append data via Write; readers
// created via NewReader receive both existing and future data. When the
// writer calls Close the buffer is sealed: subsequent reads drain any
// remaining data and then return io.EOF.
type Log struct {
	mu      sync.Mutex
	buf     []byte
	dropped int // how many bytes were written before buf begins
	limit   int // how much is kept, or 0 for everything
	done    bool
	notify  chan struct{} // closed-and-replaced on every mutation to wake readers
}

// New creates a Log that keeps everything.
func New() *Log {
	return &Log{notify: make(chan struct{})}
}

// Tail creates a Log that keeps at least the last limit bytes, for a program that may run
// for days. A reader that falls behind goes on with what is left, at the beginning of a
// line.
func Tail(limit int) *Log {
	return &Log{notify: make(chan struct{}), limit: limit}
}

// Write appends p to the buffer and wakes all blocked readers.
// It is safe to call from multiple goroutines. The wake mechanism uses a
// close-and-replace pattern: the current notify channel is closed (waking
// all readers blocked in ReadChunk), then replaced with a fresh channel
// for the next wait cycle. This avoids maintaining a subscriber list.
func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	if l.done {
		// Sealed: drop the write rather than double-close the notify
		// channel (Close already closed it without replacement).
		l.mu.Unlock()
		return len(p), nil
	}
	l.buf = append(l.buf, p...)
	l.shorten()
	ch := l.notify
	l.notify = make(chan struct{})
	l.mu.Unlock()
	close(ch) // wake all waiting readers
	return len(p), nil
}

// shorten drops the beginning once twice as much is there as has to be kept, so that not
// every write moves the rest. The readers have a copy or read from what is left.
func (l *Log) shorten() {
	if l.limit == 0 || len(l.buf) <= 2*l.limit {
		return
	}
	cut := len(l.buf) - l.limit
	if end := bytes.IndexByte(l.buf[cut:], '\n'); end >= 0 {
		cut += end + 1
	}
	l.buf, l.dropped = bytes.Clone(l.buf[cut:]), l.dropped+cut
}

// Close seals the buffer. Readers that have consumed all data will
// receive io.EOF on subsequent reads.
func (l *Log) Close() {
	l.mu.Lock()
	if l.done {
		l.mu.Unlock()
		return
	}
	l.done = true
	ch := l.notify
	l.mu.Unlock()
	close(ch)
}

// since returns a copy of what was written after the first offset bytes and is still
// there, the offset behind it, whether the writer has closed, and a channel that will be
// closed when the next mutation occurs.
func (l *Log) since(offset int) (data []byte, end int, done bool, wake <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	from := max(0, offset-l.dropped)
	return bytes.Clone(l.buf[from:]), l.dropped + len(l.buf), l.done, l.notify
}

// NewReader creates an independent reader positioned at the start of
// the buffer. Multiple readers may be active concurrently.
func (l *Log) NewReader() *Reader {
	return &Reader{log: l}
}

// Reader reads from a Log, blocking when caught up until new data
// arrives or the Log is closed.
type Reader struct {
	log    *Log
	offset int
}

// ReadChunk returns new data appended since the last call, blocking
// until data is available, the Log is closed (io.EOF), or the
// context is cancelled.
func (r *Reader) ReadChunk(ctx context.Context) ([]byte, error) {
	for {
		data, end, done, wake := r.log.since(r.offset)
		if len(data) > 0 {
			r.offset = end
			return data, nil
		}
		if done {
			return nil, io.EOF
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-wake:
			// New data or close — re-check.
		}
	}
}
