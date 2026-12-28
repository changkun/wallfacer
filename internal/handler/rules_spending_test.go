// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// TestSpending_WhatCounts is what agents do without a task as well: they review one, and
// write up a note. None of it counts in a workspace that the rules are not about.
func TestSpending_WhatCounts(t *testing.T) {
	t.Parallel()
	adversarialtest.NeedEngine(t)
	repo := atHost(t)
	a := newManagedAPI(t, repo)
	team := a.follows(t, repo)
	team.says(t, rules.Rules{})
	oneRoundReview(t, a, func(context.Context, string) (string, error) { return noAttacks, nil })
	spent := func(want float64) {
		t.Helper()
		if got := team.book.Report("computer", "").Spent; len(got) != 1 || got[0].USD != want {
			t.Errorf("the month has %+v, want %v", got, want)
		}
	}
	reviewed := func(branch string) {
		t.Helper()
		id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, addWorktree(t, repo, branch))
		wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
		a.settle(t)
	}
	reviewed("task/one")
	spent(0.5)
	a.writes(t)
	a.writeUp(t, a.note(t, map[string]any{"title": "Plan", "text": "Ship it."}).ID)
	spent(1)
	team.about = "github.com/acme/other"
	team.says(t, rules.Rules{})
	reviewed("task/another")
	a.writeUp(t, a.note(t, map[string]any{"title": "Another", "text": "Ship it."}).ID)
	spent(1)
}
