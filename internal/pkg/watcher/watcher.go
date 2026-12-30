// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package watcher does something again and again: at fixed intervals, whenever something has
// changed, or both, so that a change that was missed is found at the next interval.
package watcher

import (
	"context"
	"time"

	"latere.ai/x/pkg/wait"
)

// Source tells that something has changed. Its channel holds one signal, so any number of changes
// that come while the watcher is at work are one more Action after it, and none is lost.
type Source interface {
	SubscribeWake() (id int, changed <-chan struct{})
	UnsubscribeWake(id int)
}

// Config says what a watcher does and when.
type Config struct {
	Wake        Source        // may be nil
	Interval    time.Duration // zero for a watcher that only waits for Wake
	SettleDelay time.Duration // passes between a change and Action, for others that follow at once

	Init     func(context.Context) // is called once at the beginning; may be nil
	Action   func(context.Context) // is called at each interval and change, never twice at a time
	Shutdown func()                // is called once at the end; may be nil
}

// Run watches until ctx ends.
func Run(ctx context.Context, cfg Config) {
	// What changes while Init is at work is not missed.
	var changed <-chan struct{}
	if cfg.Wake != nil {
		var id int
		id, changed = cfg.Wake.SubscribeWake()
		defer cfg.Wake.UnsubscribeWake(id)
	}
	var tick <-chan time.Time
	if cfg.Interval > 0 {
		ticker := time.NewTicker(cfg.Interval)
		defer ticker.Stop()
		tick = ticker.C
	}
	if cfg.Shutdown != nil {
		defer cfg.Shutdown()
	}
	if cfg.Init != nil {
		cfg.Init(ctx)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
			if cfg.SettleDelay > 0 && wait.Sleep(ctx, cfg.SettleDelay) != nil {
				return
			}
		case <-tick:
		}
		cfg.Action(ctx)
	}
}
