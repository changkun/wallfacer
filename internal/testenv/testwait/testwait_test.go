// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package testwait_test

import (
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// recorder notes that a test would have failed.
type recorder struct {
	testing.TB
	failed bool
}

func (r *recorder) Helper()               {}
func (r *recorder) Fatalf(string, ...any) { r.failed = true }

func TestUntil(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		r := &recorder{TB: t}
		if testwait.Until(r, func() bool { return time.Since(start) >= testwait.Limit-time.Second }, "a while"); r.failed {
			t.Error("a condition that holds within the limit fails the test")
		}
		if testwait.Until(r, func() bool { return false }, "nothing"); !r.failed {
			t.Error("a condition that never holds does not fail the test")
		}
	})
}

func TestClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		done := make(chan struct{})
		time.AfterFunc(testwait.Limit-time.Second, func() { close(done) })
		r := &recorder{TB: t}
		if testwait.Closed(r, done); r.failed {
			t.Error("a channel closed within the limit fails the test")
		}
		start := time.Now()
		testwait.Closed(r, make(chan int))
		if !r.failed || time.Since(start) != testwait.Limit {
			t.Errorf("a channel that stays open: failed = %v after %v, want a failure after %v", r.failed, time.Since(start), testwait.Limit)
		}
	})
}

// The clock of a bubble stands still between two sleeps, as the one of Windows does.
func TestTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		testwait.Tick(t)
		if !time.Now().After(start) {
			t.Error("the clock shows the same time")
		}
	})
}
