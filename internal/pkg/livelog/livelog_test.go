// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package livelog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
)

// TestWriteAfterCloseNoPanic guards against a double-close of the notify
// channel: Close seals the buffer and closes l.notify; a Write arriving
// afterwards must not close that already-closed channel again.
func TestWriteAfterCloseNoPanic(t *testing.T) {
	l := New()
	l.Close()
	// Before the fix this panics with "close of closed channel".
	if n, err := l.Write([]byte("late")); n != 4 || err != nil {
		t.Fatalf("Write after Close = (%d, %v), want (4, nil)", n, err)
	}
}

// TestWriteAfterCloseConcurrent reproduces the live race where a writer is
// still appending (e.g. a tee goroutine draining buffered stdout) while
// another goroutine seals the log.
func TestWriteAfterCloseConcurrent(_ *testing.T) {
	for range 100 {
		l := New()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = l.Write([]byte("data")) }()
		go func() { defer wg.Done(); l.Close() }()
		wg.Wait()
	}
}

// TestPostCloseReaderGetsEOF confirms a write dropped after Close does not
// resurrect the sealed buffer: readers still observe EOF.
func TestPostCloseReaderGetsEOF(t *testing.T) {
	l := New()
	_, _ = l.Write([]byte("hello"))
	l.Close()
	_, _ = l.Write([]byte("dropped"))

	r := l.NewReader()
	got, err := r.ReadChunk(context.Background())
	if err != nil {
		t.Fatalf("first ReadChunk err = %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("ReadChunk = %q, want %q", got, "hello")
	}
	if _, err := r.ReadChunk(context.Background()); !errors.Is(err, io.EOF) {
		t.Fatalf("second ReadChunk err = %v, want io.EOF", err)
	}
}

// A reader that fell behind goes on with a whole line of what is left, and one that kept
// up misses nothing.
func TestTailKeepsTheEnd(t *testing.T) {
	const limit = 100
	l := Tail(limit)
	quick, slow := l.NewReader(), l.NewReader()
	var all, followed strings.Builder
	for i := range 200 {
		line := fmt.Sprintf("line %03d\n", i)
		all.WriteString(line)
		_, _ = l.Write([]byte(line))
		chunk, err := quick.ReadChunk(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		followed.Write(chunk)
	}
	l.Close()
	if followed.String() != all.String() {
		t.Errorf("a reader that kept up read %d of %d bytes", followed.Len(), all.Len())
	}
	left, err := slow.ReadChunk(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(left) < limit-len("line 000\n") || len(left) > 2*limit {
		t.Errorf("%d bytes are left of a log that keeps %d", len(left), limit)
	}
	if !strings.HasPrefix(string(left), "line ") || !strings.HasSuffix(all.String(), string(left)) {
		t.Errorf("what is left is not the end from the beginning of a line: %q", left)
	}
	if _, err := slow.ReadChunk(t.Context()); !errors.Is(err, io.EOF) {
		t.Errorf("after the end: %v", err)
	}
}
