// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package schedule

import (
	"reflect"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Times says when something runs.
type Times interface {
	// Next returns the first run after now, or the zero time when there is none.
	Next(now time.Time) time.Time
}

// An Engine runs things again and again, each at its own times by the [Clock].
type Engine struct {
	run func(uuid.UUID)

	mu      sync.Mutex
	entries map[uuid.UUID]*entry
}

type entry struct {
	times Times // nil for never
	next  time.Time
	timer *Timer // nil when there is no next run
}

// NewEngine returns an engine that calls run for each run, in a goroutine of its own.
func NewEngine(run func(uuid.UUID)) *Engine {
	return &Engine{run: run, entries: map[uuid.UUID]*entry{}}
}

// Register runs id at the given times from now on, or never when they are nil. With the times that
// it has already nothing happens, and the next run stays where it is: whoever stores that run hears
// of a change, and registers everything again.
func (e *Engine) Register(id uuid.UUID, times Times) {
	e.mu.Lock()
	defer e.mu.Unlock()
	known, ok := e.entries[id]
	switch {
	case !ok:
		known = &entry{}
		e.entries[id] = known
	case reflect.DeepEqual(known.times, times):
		return
	}
	known.times = times
	e.wait(id, known)
}

// Unregister forgets id. A run that has begun goes on.
func (e *Engine) Unregister(id uuid.UUID) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if known, ok := e.entries[id]; ok {
		known.stop()
		delete(e.entries, id)
	}
}

// Trigger runs id now, unless it is not registered. The next run is the first one after now.
func (e *Engine) Trigger(id uuid.UUID) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if known, ok := e.entries[id]; ok {
		go e.run(id)
		e.wait(id, known)
	}
}

// NextRuns returns when each id that is registered runs next, which is the zero time for never.
func (e *Engine) NextRuns() map[uuid.UUID]time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	next := make(map[uuid.UUID]time.Time, len(e.entries))
	for id, known := range e.entries {
		next[id] = known.next
	}
	return next
}

// wait sets the timer for the next run. The caller holds mu.
func (e *Engine) wait(id uuid.UUID, known *entry) {
	known.stop()
	if known.times == nil {
		return
	}
	if known.next = known.times.Next(Clock{}.Now()); !known.next.IsZero() {
		known.timer = Clock{}.At(known.next, func() { e.Trigger(id) })
	}
}

func (e *entry) stop() {
	if e.timer != nil {
		e.timer.Stop()
	}
	e.timer, e.next = nil, time.Time{}
}
