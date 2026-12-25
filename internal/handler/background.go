// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"

	"latere.ai/x/pkg/watcher"
)

// goBackground runs fn in a goroutine that WaitBackground waits for. Work a
// handler starts and does not wait for itself goes through it: such work
// writes to the store after the request or the watcher pass that started it.
func (h *Handler) goBackground(label string, fn func()) {
	h.background.Go(label, fn)
}

// startWatcher starts a watcher loop that WaitBackground waits for. The loop
// ends when ctx does.
func (h *Handler) startWatcher(ctx context.Context, label string, cfg watcher.Config) {
	if !h.background.Add(label) {
		return
	}
	shutdown := cfg.Shutdown
	cfg.Shutdown = func() {
		defer h.background.Done(label)
		if shutdown != nil {
			shutdown()
		}
	}
	watcher.Start(ctx, cfg)
}

// PendingBackground names the work in the background that has not ended.
func (h *Handler) PendingBackground() []string { return h.background.Pending() }

// WaitBackground blocks until every watcher and every goroutine the handler
// started has ended, and keeps new ones from starting. Watchers end with the
// context they were started under. Intended for tests, which remove the store
// directory these goroutines write to.
func (h *Handler) WaitBackground() {
	h.background.Wait()
}
