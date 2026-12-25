// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/pkg/watcher"
)

// goBackground runs fn in a goroutine that background keeps count of. Work a
// board starts and does not wait for itself goes through it: such work writes to
// the store after the request or the watcher pass that started it, so the board
// and its tasks stay open for it.
func (b *Board) goBackground(label string, fn func()) {
	done := b.stay()
	if !b.background.Go(label, func() {
		defer done()
		fn()
	}) {
		done() // the server stops and takes no more work
	}
}

// stay keeps the board and its tasks open until done is called. It is for who
// has the board in use already.
func (b *Board) stay() (done func()) {
	b.boards.mu.Lock()
	leave := b.boards.use(b.slot)
	b.boards.mu.Unlock()
	release := b.workspace.Hold(b.key)
	return func() {
		release()
		leave()
	}
}

// startWatcher starts a watcher loop that background keeps count of. The loop
// ends when ctx does, and the board does not close before.
func (b *Board) startWatcher(ctx context.Context, label string, cfg watcher.Config) {
	if !b.background.Add(label) {
		return
	}
	b.watchers.Add(1)
	shutdown := cfg.Shutdown
	cfg.Shutdown = func() {
		defer b.watchers.Done()
		defer b.background.Done(label)
		if shutdown != nil {
			shutdown()
		}
	}
	watcher.Start(ctx, cfg)
}

// PendingBackground names the work in the background that has not ended.
func (h *Handler) PendingBackground() []string { return h.background.Pending() }
