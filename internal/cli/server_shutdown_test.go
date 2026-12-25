// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestShutdown_NobodyFollowsTheWorkspaceAfterwards holds that Shutdown ends the
// goroutine that applies a change of the workspace. One that outlived the
// server created the folder of the chats in a config folder that its owner was
// already deleting.
func TestShutdown_NobodyFollowsTheWorkspaceAfterwards(t *testing.T) {
	before := followers()
	sc, _ := runServerOn(t, 0, "# empty\n")
	if got := followers(); got != before+1 {
		t.Fatalf("%d goroutines follow the workspace of a running server, want 1", got-before)
	}
	sc.Shutdown()

	// A goroutine is listed until it has returned, a moment after it is done.
	gone := make(chan struct{})
	go func() {
		for followers() > before {
			time.Sleep(time.Millisecond)
		}
		close(gone)
	}()
	testwait.Closed(t, gone)
}

// followers counts the goroutines that apply changes of the workspace. Tests
// that build a handler without a server leave theirs running.
func followers() int {
	stacks := make([]byte, 1<<20)
	for {
		n := runtime.Stack(stacks, true)
		if n < len(stacks) {
			return strings.Count(string(stacks[:n]), "created by latere.ai/x/wallfacer/internal/handler.(*Handler).followWorkspaces")
		}
		stacks = make([]byte, 2*len(stacks))
	}
}
