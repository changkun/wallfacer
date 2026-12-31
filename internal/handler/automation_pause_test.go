// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// A watcher that fails again and again waits longer each time, and pages hear when a pause begins
// and when it ends.
func TestWatcherBreaker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var told atomic.Int32
		wb := newWatcherBreaker(func() { told.Add(1) })
		if entry := wb.healthEntry("sync"); entry != (watcherHealthEntry{Name: "sync", Healthy: true}) || wb.isOpen() {
			t.Errorf("a new one is %+v", entry)
		}
		for i, pause := range []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 5 * time.Minute, 5 * time.Minute} {
			told.Store(0)
			wb.recordFailure("no network")
			entry := wb.healthEntry("sync")
			if !wb.isOpen() || entry.Healthy || entry.Failures != i+1 || entry.LastReason != "no network" ||
				entry.RetryAt == nil || time.Until(*entry.RetryAt) != pause || told.Load() != 1 {
				t.Errorf("after failure %d it is %+v at %v, and pages heard of %d changes", i+1, entry, time.Now(), told.Load())
			}
			time.Sleep(pause - time.Second)
			if !wb.isOpen() {
				t.Errorf("pause %d ends early", i+1)
			}
			time.Sleep(time.Second)
			synctest.Wait()
			if entry := wb.healthEntry("sync"); wb.isOpen() || entry != (watcherHealthEntry{Name: "sync", Healthy: true, Failures: i + 1}) || told.Load() != 2 {
				t.Errorf("after pause %d it is %+v, and pages heard of %d changes", i+1, entry, told.Load())
			}
		}
		told.Store(0)
		wb.recordSuccess()
		wb.recordSuccess()
		if entry := wb.healthEntry("sync"); entry.Failures != 0 || told.Load() != 1 {
			t.Errorf("after two successes it is %+v, and pages heard of %d changes", entry, told.Load())
		}
		wb.recordFailure("again")
		if wb.recordSuccess(); wb.isOpen() {
			t.Error("a success does not end the pause")
		}
	})
}

// TestWatcherHealth_SaysWhatHasPaused has a watcher fail, which the state of the workspace says.
func TestWatcherHealth_SaysWhatHasPaused(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.breakers["host"].recordFailure("test failure")
	for _, entry := range h.state(t.Context()).WatcherHealth {
		if failed := entry.Name == "host"; entry.Healthy == failed || (entry.LastReason == "test failure") != failed {
			t.Errorf("the state of the workspace has %+v", entry)
		}
	}
}
