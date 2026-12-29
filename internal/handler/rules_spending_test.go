// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/rules"
)

// TestSpending_WhatCounts is what agents do without a task as well: they write up a note. None of
// it counts in a workspace that the rules are not about.
func TestSpending_WhatCounts(t *testing.T) {
	t.Parallel()
	repo := atHost(t)
	a := newManagedAPI(t, repo)
	team := a.follows(t, repo)
	team.says(t, rules.Rules{})
	spent := func(want float64) {
		t.Helper()
		if got := team.book.Report("computer", "").Spent; len(got) != 1 || got[0].USD != want {
			t.Errorf("the month has %+v, want %v", got, want)
		}
	}
	a.writes(t)
	a.writeUp(t, a.note(t, map[string]any{"title": "Plan", "text": "Ship it."}).ID)
	spent(0.5)
	team.about = "github.com/acme/other"
	team.says(t, rules.Rules{})
	a.writeUp(t, a.note(t, map[string]any{"title": "Another", "text": "Ship it."}).ID)
	spent(0.5)
}
