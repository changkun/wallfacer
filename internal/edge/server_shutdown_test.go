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

// TestShutdown_WaitsForAllThatTheServerStarted has a server run and looks for what it
// started with nobody who waits for its end. That could still write after the server has
// left its folder to another one.
func TestShutdown_WaitsForAllThatTheServerStarted(t *testing.T) {
	s := newWorkspaceServer(t)
	s.start()
	for goroutine := range strings.SplitSeq(goroutines(), "\n\n") {
		// What a group of goroutines starts says so instead.
		if strings.Contains(goroutine, "created by latere.ai/x/wallfacer/internal/edge.start") || strings.Contains(goroutine, "created by latere.ai/x/wallfacer/internal/edge.Start") {
			t.Errorf("nobody waits for the end of\n%s", goroutine)
		}
	}
	s.sc.Shutdown()
	for _, loop := range []string{"DeleteDueSound", "agenda.mornings", "agenda.follow", "(*Accounts).Run", "(*Keeper).Run", "(*Connector).Run"} {
		if strings.Contains(goroutines(), loop) {
			t.Errorf("%s works after the server has stopped", loop)
		}
	}
}

// boardGoroutines counts the goroutines that work for an open workspace. Tests
// that build a handler without a server may leave some running.
func boardGoroutines() int { return strings.Count(goroutines(), "internal/handler.(*Board).") }

// goroutines returns the stacks of all goroutines, with an empty line between two.
func goroutines() string {
	stacks := make([]byte, 1<<20)
	for {
		n := runtime.Stack(stacks, true)
		if n < len(stacks) {
			return string(stacks[:n])
		}
		stacks = make([]byte, 2*len(stacks))
	}
}
