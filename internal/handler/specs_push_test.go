// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net/http"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// What a button does to a spec is pushed where the work is, like what a chat writes. What the
// person has committed goes along then, but is no reason for a push.
func TestSpecRoutes_ChangesArePushed(t *testing.T) {
	t.Parallel()
	for land, pushed := range map[shipchoice.Land]bool{shipchoice.LandPush: true, shipchoice.LandHere: false, shipchoice.LandPull: false} {
		t.Run(string(land), func(t *testing.T) {
			t.Parallel()
			ws := initGitTestRepo(t)
			writeFanoutSpec(t, ws, "local/login.md", "drafted", "Login.", nil, nil)
			gitRun(t, ws, "add", ".")
			gitRun(t, ws, "commit", "-q", "-m", "a spec")
			origin := onGitHub(t, ws)
			f := newTurnFixture(t, []string{ws}, scriptedTurn{
				stdout:   agentReply("s1", "Wrote another spec."),
				onLaunch: func() { writeFanoutSpec(t, ws, "local/logout.md", "drafted", "Logout.", nil, nil) },
			})
			landsBy(t, f.h, land)
			has := func(what string, commits int) {
				t.Helper()
				waittest.For(t, testwait.Limit, func() bool { return len(f.h.PendingBackground()) == 0 })
				if !pushed {
					commits = 2 // as at the start
				}
				if got := gitRun(t, origin, "rev-list", "--count", "--all"); got != fmt.Sprint(commits) {
					t.Errorf("after %s the remote has %s commits, want %d", what, got, commits)
				}
			}
			const login = "specs/local/login.md"
			wantResponse(t, transitionSpec(t, f.h, "validate", login), http.StatusOK, "")
			has("the change of a status", 3)
			gitRun(t, ws, "commit", "-q", "--allow-empty", "-m", "of the person")
			wantResponse(t, transitionSpec(t, f.h, "unstale", login), http.StatusUnprocessableEntity, "")
			has("a refusal", 3)
			wantResponse(t, transitionSpec(t, f.h, "stale", login), http.StatusOK, "")
			has("another change", 5)
			wantResponse(t, transitionSpec(t, f.h, "archive", login), http.StatusOK, "")
			has("the archive", 6)
			f.sendAccepted(t, map[string]any{"message": "write another"})
			has("the chat", 7)
			wantResponse(t, f.undo(t), http.StatusOK, "")
			has("the undo", 8)
		})
	}
}
