// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package schedule

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
)

// every is a run after each interval.
type every struct{ time.Duration }

func (e every) Next(now time.Time) time.Time { return now.Add(e.Duration) }

// once is a single run.
type once struct{ at time.Time }

func (o once) Next(now time.Time) time.Time {
	if now.Before(o.at) {
		return o.at
	}
	return time.Time{}
}

// engine is an [Engine] in the bubble of a test that notes after how long it runs its one thing.
type engine struct {
	*Engine
	id    uuid.UUID
	begin time.Time

	during func() // what a run does; may be nil

	mu   sync.Mutex
	runs []time.Duration
}

func newEngine(t *testing.T) *engine {
	e := &engine{id: uuid.New(), begin: time.Now()}
	e.Engine = NewEngine(func(id uuid.UUID) {
		if id != e.id {
			t.Errorf("%s runs", id)
		}
		e.mu.Lock()
		defer e.mu.Unlock()
		e.runs = append(e.runs, time.Since(e.begin))
		if e.during != nil {
			e.during()
		}
	})
	return e
}

// ran checks after how long it has run until now.
func (e *engine) ran(t *testing.T, want ...time.Duration) {
	t.Helper()
	synctest.Wait()
	e.mu.Lock()
	defer e.mu.Unlock()
	if !slices.Equal(e.runs, want) {
		t.Errorf("it ran after %v, want %v", e.runs, want)
	}
}

// waits checks when the next run is.
func (e *engine) waits(t *testing.T, want time.Duration) {
	t.Helper()
	if next, ok := e.NextRuns()[e.id]; !ok || next.Sub(e.begin) != want {
		t.Errorf("the next run is after %s, registered = %v, want %s", next.Sub(e.begin), ok, want)
	}
}

func TestEngine_RunsAgainAndAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEngine(t)
		e.Register(e.id, every{10 * time.Second})
		e.waits(t, 10*time.Second)
		time.Sleep(35 * time.Second)
		e.ran(t, 10*time.Second, 20*time.Second, 30*time.Second)
		e.waits(t, 40*time.Second)
		e.Unregister(e.id)
		time.Sleep(time.Hour)
		e.ran(t, 10*time.Second, 20*time.Second, 30*time.Second)
		if left := e.NextRuns(); len(left) != 0 {
			t.Errorf("there is still %v", left)
		}
	})
}

// The next run is stored, which is a change after which everything is registered again. If that
// moved the run it would never come.
func TestEngine_TheSameTimesAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEngine(t)
		for range 6 {
			e.Register(e.id, every{time.Minute})
			time.Sleep(10 * time.Second)
		}
		e.ran(t, time.Minute)
		e.Unregister(e.id)
	})
}

func TestEngine_OtherTimes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEngine(t)
		e.Register(e.id, every{10 * time.Second})
		time.Sleep(5 * time.Second)
		e.Register(e.id, once{e.begin.Add(time.Minute)})
		e.waits(t, time.Minute)
		time.Sleep(time.Hour)
		e.ran(t, time.Minute)
		if next, ok := e.NextRuns()[e.id]; !ok || !next.IsZero() {
			t.Errorf("after its only run it is at %v, registered = %v", next, ok)
		}
	})
}

func TestEngine_Never(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEngine(t)
		e.Register(e.id, every{time.Minute})
		e.Register(e.id, nil)
		if next, ok := e.NextRuns()[e.id]; !ok || !next.IsZero() {
			t.Errorf("what never runs is at %v, registered = %v", next, ok)
		}
		time.Sleep(time.Hour)
		e.ran(t)
		e.Trigger(e.id)
		e.ran(t, time.Hour)
	})
}

func TestEngine_Trigger(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEngine(t)
		e.Trigger(uuid.New())
		e.Register(e.id, every{time.Minute})
		time.Sleep(40 * time.Second)
		e.Trigger(e.id)
		e.waits(t, 100*time.Second)
		time.Sleep(59 * time.Second)
		e.ran(t, 40*time.Second)
		time.Sleep(time.Second)
		e.ran(t, 40*time.Second, 100*time.Second)
		e.Unregister(e.id)
	})
}

// A run changes its task, and so what is registered. The next run is by the new times.
func TestEngine_OtherTimesDuringARun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEngine(t)
		e.during = func() { e.Register(e.id, every{time.Minute}) }
		e.Register(e.id, every{10 * time.Second})
		time.Sleep(70 * time.Second)
		e.ran(t, 10*time.Second, 70*time.Second)
		e.Unregister(e.id)
	})
}
