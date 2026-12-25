// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package schedule

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestTimerCallsAtItsTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		called := make(chan time.Time, 2)
		begin := time.Now()
		Clock{}.AfterFunc(10*time.Hour, func() { called <- time.Now() })
		time.Sleep(10*time.Hour - time.Nanosecond)
		synctest.Wait()
		if len(called) != 0 {
			t.Fatal("the timer was early")
		}
		if got := (<-called).Sub(begin); got != 10*time.Hour {
			t.Errorf("the timer called after %s", got)
		}
		time.Sleep(time.Hour)
		if len(called) != 0 {
			t.Error("the timer called twice")
		}
	})
}

func TestTimerOfThePastCallsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		called := false
		Clock{}.At(time.Now().Add(-time.Hour), func() { called = true })
		synctest.Wait()
		if !called {
			t.Error("the timer waits")
		}
	})
}

func TestStoppedTimerDoesNotCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		timer := Clock{}.AfterFunc(time.Hour, func() { t.Error("called") })
		time.Sleep(59 * time.Minute)
		if !timer.Stop() {
			t.Error("Stop says that the timer was over")
		}
		if timer.Stop() {
			t.Error("the timer was stopped twice")
		}
		time.Sleep(time.Hour)
		called := Clock{}.AfterFunc(time.Second, func() {})
		time.Sleep(time.Minute)
		if called.Stop() {
			t.Error("a timer that has called was stopped")
		}
	})
}

// A computer that sleeps moves the clock on and leaves the timers of Go where they
// were. No test can do that, so what a Timer relies on is tested: it never waits
// longer than longestWait in one go, and counts from the clock each time.
func TestTimerLooksAtTheClockOften(t *testing.T) {
	now := Clock{}.Now()
	if now != now.Round(0) {
		t.Error("the time has a reading of the monotonic clock, which stands still in sleep")
	}
	for _, c := range []struct{ left, want time.Duration }{
		{12 * time.Hour, longestWait}, {longestWait, longestWait}, {time.Second, time.Second}, {0, 0}, {-time.Hour, 0},
	} {
		if got := wait(now, now.Add(c.left)); got != c.want {
			t.Errorf("with %s left the clock is looked at after %s, want %s", c.left, got, c.want)
		}
	}
}
