// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package livelog provides a concurrency-safe append-only byte buffer with
// multiple independent readers. It is used to copy what an agent prints
// while it runs, so that HTTP handlers can serve live output.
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
	mu     sync.Mutex
	buf    []byte
	done   bool
	notify chan struct{} // closed-and-replaced on every mutation to wake readers
}

// New creates a new Log.
func New() *Log {
	return &Log{notify: make(chan struct{})}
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
	ch := l.notify
	l.notify = make(chan struct{})
	l.mu.Unlock()
	close(ch) // wake all waiting readers
	return len(p), nil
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

// snapshot returns the current buffer contents (as a slice into the
// internal array — caller must copy before releasing), whether the
// writer has closed, and a channel that will be closed when the next
// mutation occurs.
func (l *Log) snapshot() (buf []byte, done bool, wake <-chan struct{}) {
	l.mu.Lock()
	buf = l.buf
	done = l.done
	wake = l.notify
	l.mu.Unlock()
	return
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
		buf, done, wake := r.log.snapshot()
		if r.offset < len(buf) {
			data := bytes.Clone(buf[r.offset:])
			r.offset = len(buf)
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
