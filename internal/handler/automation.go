// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"sync"
	"time"

	"latere.ai/x/pkg/retry"
)

// watcherPauses is how long a watcher waits after its first failure, its second and so on.
var watcherPauses = retry.Policy{Base: 30 * time.Second, Max: 5 * time.Minute, Jitter: -1}

// watcherBreaker stops one watcher for a while after a failure, and longer after each that
// follows. The other watchers go on.
type watcherBreaker struct {
	// changed is called when the watcher begins or ends a pause.
	changed func()

	mu         sync.Mutex
	failures   int // since the last success
	paused     time.Time
	lastReason string
}

func newWatcherBreaker(changed func()) *watcherBreaker { return &watcherBreaker{changed: changed} }

// isOpen reports whether the watcher pauses.
func (wb *watcherBreaker) isOpen() bool {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	return time.Now().Before(wb.paused)
}

// recordFailure begins a pause and keeps the reason for whoever looks at the watcher.
func (wb *watcherBreaker) recordFailure(reason string) {
	wb.mu.Lock()
	wb.failures++
	pause := watcherPauses.Delay(wb.failures)
	wb.paused, wb.lastReason = time.Now().Add(pause), reason
	wb.mu.Unlock()
	wb.changed()
	time.AfterFunc(pause, wb.changed) // a pause ends without anybody doing anything
}

// recordSuccess ends a pause and forgets the failures.
func (wb *watcherBreaker) recordSuccess() {
	wb.mu.Lock()
	failed := wb.failures > 0
	wb.failures, wb.paused, wb.lastReason = 0, time.Time{}, ""
	wb.mu.Unlock()
	if failed {
		wb.changed()
	}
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
	wb.mu.Lock()
	defer wb.mu.Unlock()
	entry := watcherHealthEntry{Name: name, Healthy: true, Failures: wb.failures}
	if time.Now().Before(wb.paused) {
		entry.Healthy, entry.RetryAt, entry.LastReason = false, new(wb.paused), wb.lastReason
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
