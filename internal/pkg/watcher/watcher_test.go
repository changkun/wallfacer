// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package watcher_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/pkg/watcher"
)

// watched is a watcher that notes what it does, and after how long.
type watched struct {
	changes *pubsub.Hub[struct{}]
	stop    context.CancelFunc

	mu  sync.Mutex
	did []string
}

// watch starts a watcher in the bubble of a test, whose Init and Action take a while.
func watch(t *testing.T, interval, settle, took time.Duration) *watched {
	w := &watched{changes: pubsub.NewHub[struct{}]()}
	start := time.Now()
	note := func(what string) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.did = append(w.did, what+" "+time.Since(start).String())
	}
	act := func(what string) func(context.Context) {
		return func(context.Context) {
			note(what)
			time.Sleep(took)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	w.stop = stop
	go watcher.Run(ctx, watcher.Config{
		Wake: w.changes, Interval: interval, SettleDelay: settle,
		Init: act("init"), Action: act("act"), Shutdown: func() { note("end") },
	})
	synctest.Wait()
	return w
}

func (w *watched) change() { w.changes.Publish(struct{}{}) }

// has checks what the watcher has done until now.
func (w *watched) has(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.Equal(w.did, want) {
		t.Errorf("it did %q, want %q", w.did, want)
	}
}

func TestRun_AtIntervals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, time.Minute, 0, 0)
		time.Sleep(150 * time.Second)
		w.stop()
		time.Sleep(time.Hour)
		w.has(t, "init 0s", "act 1m0s", "act 2m0s", "end 2m30s")
	})
}

func TestRun_AfterAChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, 0, 0, 0)
		time.Sleep(time.Hour)
		w.has(t, "init 0s")
		w.change()
		w.has(t, "init 0s", "act 1h0m0s")
		w.stop()
		w.has(t, "init 0s", "act 1h0m0s", "end 1h0m0s")
	})
}

// Only a change has others that follow it at once. An interval has nothing to wait for.
func TestRun_LetsChangesSettle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, time.Minute, 3*time.Second, 0)
		w.change()
		time.Sleep(3 * time.Second)
		w.has(t, "init 0s", "act 3s")
		time.Sleep(57 * time.Second)
		w.has(t, "init 0s", "act 3s", "act 1m0s")
		w.stop()
		synctest.Wait()
	})
}

func TestRun_EndsWhileAChangeSettles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, 0, time.Minute, 0)
		w.change()
		time.Sleep(time.Second)
		w.stop()
		w.has(t, "init 0s", "end 1s")
	})
}

// What changes while the watcher is at work may not be in what it has read.
func TestRun_WhatChangesMeanwhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := watch(t, 0, 0, 10*time.Second)
		time.Sleep(time.Second)
		w.change() // during Init
		time.Sleep(10 * time.Second)
		w.has(t, "init 0s", "act 10s")
		for range 3 { // during an Action
			w.change()
		}
		time.Sleep(time.Minute)
		w.has(t, "init 0s", "act 10s", "act 20s")
		w.stop()
		synctest.Wait()
	})
}
