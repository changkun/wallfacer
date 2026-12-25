// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestShutdown_NoBoardOutlivesTheServer holds that Shutdown ends all that runs
// for an open workspace. A goroutine that outlived the server created the folder
// of the chats in a config folder that its owner was already deleting.
func TestShutdown_NoBoardOutlivesTheServer(t *testing.T) {
	before := boardGoroutines()
	s := newWorkspaceServer(t)
	_, task := s.add("w", store.TaskStatusWaiting)
	s.start()
	if w := s.ask(http.MethodGet, task); w.Code != http.StatusOK {
		t.Fatalf("the board answers %d", w.Code)
	}
	// Its automation starts in the background. The number is not compared with
	// before: what earlier tests left may have ended meanwhile.
	waittest.For(t, testwait.Limit, func() bool { return boardGoroutines() > 0 })
	s.sc.Shutdown()

	// A goroutine is listed until it has returned, a moment after it is done.
	gone := make(chan struct{})
	go func() {
		for boardGoroutines() > before {
			time.Sleep(time.Millisecond)
		}
		close(gone)
	}()
	testwait.Closed(t, gone)
}

// boardGoroutines counts the goroutines that work for an open workspace. Tests
// that build a handler without a server may leave some running.
func boardGoroutines() int {
	stacks := make([]byte, 1<<20)
	for {
		n := runtime.Stack(stacks, true)
		if n < len(stacks) {
			return strings.Count(string(stacks[:n]), "internal/handler.(*Board).")
		}
		stacks = make([]byte, 2*len(stacks))
	}
}
