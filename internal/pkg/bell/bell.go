// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package bell tells that something has changed, and not what: whoever hears it looks again.
package bell

import "sync"

// Bell is heard by everybody who watches it. The zero value is ready.
type Bell struct {
	mu    sync.Mutex
	heard map[chan struct{}]struct{}
}

// Ring tells all who watch. It waits for nobody: the signals that come until somebody has taken the
// last one are one signal.
func (b *Bell) Ring() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for changed := range b.heard {
		select {
		case changed <- struct{}{}:
		default: // it has a signal that it did not take yet
		}
	}
}

// Watch returns a channel with a signal after each Ring, until stop is called. Whoever watches before
// the first look misses no change.
func (b *Bell) Watch() (changed <-chan struct{}, stop func()) {
	mine := make(chan struct{}, 1)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.heard == nil {
		b.heard = map[chan struct{}]struct{}{}
	}
	b.heard[mine] = struct{}{}
	return mine, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.heard, mine)
		select {
		case <-mine:
		default:
		}
	}
}
