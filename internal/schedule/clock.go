// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package schedule

import (
	"sync"
	"time"

	"latere.ai/x/pkg/routine"
)

// longestWait is how late a timer can be after the computer slept.
const longestWait = 30 * time.Second

// A Clock is the clock on the wall. The timers of package time stand still while the
// computer sleeps: one that is set in the evening for nine in the morning comes as
// many hours late as the lid was closed. A timer of a Clock looks at the clock again
// and again until its time has come.
type Clock struct{}

var _ routine.Clock = Clock{}

// Now returns the time that the clock shows. It has no reading of the monotonic
// clock, with which package time would compare instead.
func (Clock) Now() time.Time { return time.Now().Round(0) }

// AfterFunc calls f in a goroutine of its own when the clock is d further than now.
func (c Clock) AfterFunc(d time.Duration, f func()) routine.Timer {
	return c.At(c.Now().Add(d), f)
}

// At calls f in a goroutine of its own when the clock shows at, or at once when it
// has.
func (c Clock) At(at time.Time, f func()) *Timer {
	t := &Timer{at: at.Round(0), f: f}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.timer = time.AfterFunc(wait(c.Now(), t.at), func() { t.look(c) })
	return t
}

// wait returns after how long the clock is looked at again.
func wait(now, at time.Time) time.Duration { return max(0, min(at.Sub(now), longestWait)) }

// A Timer waits for a time.
type Timer struct {
	at time.Time
	f  func()

	mu    sync.Mutex
	timer *time.Timer
	over  bool // it was stopped, or f is called
}

func (t *Timer) look(c Clock) {
	t.mu.Lock()
	if t.over {
		t.mu.Unlock()
		return
	}
	if now := c.Now(); now.Before(t.at) {
		t.timer.Reset(wait(now, t.at))
		t.mu.Unlock()
		return
	}
	t.over = true
	t.mu.Unlock()
	t.f()
}

// Stop keeps the timer from calling its function. It reports whether it did: false
// when the function was called already or the timer was stopped before.
func (t *Timer) Stop() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.over {
		return false
	}
	t.over = true
	t.timer.Stop()
	return true
}
