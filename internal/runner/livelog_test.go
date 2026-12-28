// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

func TestLiveLogContextCancellation(t *testing.T) {
	t.Parallel()
	ll := livelog.New()
	r := ll.NewReader()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := r.ReadChunk(ctx)
	if !isContextErr(err) {
		t.Fatalf("expected context error, got %v", err)
	}
}

func isContextErr(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func TestLiveLogConcurrentWriteAndRead(t *testing.T) {
	t.Parallel()
	ll := livelog.New()
	r := ll.NewReader()
	ctx := context.Background()

	const N = 100
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range N {
			_, _ = ll.Write([]byte{byte(i)})
		}
		ll.Close()
	})

	var got []byte
	for {
		chunk, err := r.ReadChunk(ctx)
		got = append(got, chunk...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()

	if len(got) != N {
		t.Fatalf("got %d bytes, want %d", len(got), N)
	}
	for i, b := range got {
		if b != byte(i) {
			t.Fatalf("byte %d: got %d, want %d", i, b, i)
		}
	}
}

func TestLiveLogDoubleClose(_ *testing.T) {
	ll := livelog.New()
	ll.Close()
	ll.Close() // should not panic
}
