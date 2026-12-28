// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/circuitbreaker"
)

// watcherBreaker stops one watcher after repeated failures and lets it try again
// after a while. The other watchers go on.
//
// It wraps the generic [circuitbreaker.BackoffBreaker] and adds domain-specific
// metadata (last failure reason and task ID) for health reporting.
type watcherBreaker struct {
	breaker *circuitbreaker.BackoffBreaker
	// changed is called when the watcher begins or ends a pause.
	changed    func()
	mu         sync.Mutex
	lastReason string
	lastTaskID *uuid.UUID
}

// newWatcherBreaker creates a watcherBreaker with default backoff configuration.
func newWatcherBreaker(changed func()) *watcherBreaker {
	return &watcherBreaker{
		breaker: circuitbreaker.NewBackoff(circuitbreaker.BackoffConfig{}),
		changed: changed,
	}
}

// isOpen reports whether the breaker is currently in the open (tripped) state.
func (wb *watcherBreaker) isOpen() bool {
	return wb.breaker.IsOpen()
}

// recordFailure records a failure with metadata for health reporting and
// delegates to the underlying backoff breaker. Returns the new failure count.
func (wb *watcherBreaker) recordFailure(taskID *uuid.UUID, reason string) int {
	wb.mu.Lock()
	wb.lastReason = reason
	if taskID != nil {
		cp := *taskID
		wb.lastTaskID = &cp
	} else {
		wb.lastTaskID = nil
	}
	wb.mu.Unlock()
	failures := wb.breaker.RecordFailure()
	wb.changed()
	// A pause ends without anybody doing anything.
	if ends, paused := wb.breaker.RetryAt(); paused {
		time.AfterFunc(time.Until(ends), wb.changed)
	}
	return failures
}

// recordSuccess resets the failure state and clears the last failure metadata.
func (wb *watcherBreaker) recordSuccess() {
	if wb.breaker.Failures() > 0 {
		defer wb.changed()
	}
	wb.breaker.RecordSuccess()
	wb.mu.Lock()
	wb.lastReason = ""
	wb.lastTaskID = nil
	wb.mu.Unlock()
}

// watcherHealthEntry is how a watcher stands, as [workspaceState] tells it.
//
//ts:export WatcherHealth
type watcherHealthEntry struct {
	Name       string     `json:"name"`
	Healthy    bool       `json:"healthy"`
	Failures   int        `json:"failures,omitzero"`
	RetryAt    *time.Time `json:"retry_at,omitempty"`
	LastReason string     `json:"last_reason,omitempty"`
}

// healthEntry is how the watcher of this name stands now. The cause is in it during a pause only.
func (wb *watcherBreaker) healthEntry(name string) watcherHealthEntry {
	open := wb.breaker.IsOpen()
	entry := watcherHealthEntry{
		Name:     name,
		Healthy:  !open,
		Failures: wb.breaker.Failures(),
	}
	if open {
		if retryAt, ok := wb.breaker.RetryAt(); ok {
			entry.RetryAt = &retryAt
		}
		wb.mu.Lock()
		entry.LastReason = wb.lastReason
		wb.mu.Unlock()
	}
	return entry
}

// incAutoimplementAction increments the autoimplement action counter for the given
// watcher and outcome. It is a no-op when no registry is configured.
func (h *Handler) incAutoimplementAction(watcher, outcome string) {
	if h.reg == nil {
		return
	}
	h.reg.Counter("wallfacer_autoimplement_actions_total", "").Inc(map[string]string{
		"watcher": watcher,
		"outcome": outcome,
	})
}

// incAutoimplementPhase2Miss counts a pass in which nothing that a watcher had
// found could still be started once it held the lock.
func (h *Handler) incAutoimplementPhase2Miss(watcher string) {
	if h.reg == nil {
		return
	}
	h.reg.Counter("wallfacer_autoimplement_phase2_miss_total", "").Inc(map[string]string{
		"watcher": watcher,
	})
}
