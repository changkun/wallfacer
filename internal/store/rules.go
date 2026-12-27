// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"maps"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/rules"
)

// Folders returns those that the task works in: the folders of its workspace, and what it
// has a working copy of, which the workspace may have lost meanwhile.
func (t *Task) Folders(workspace []string) []string {
	return slices.AppendSeq(slices.Clone(workspace), maps.Keys(t.WorktreePaths))
}

// Under returns the rules that hold for the task in a workspace with these folders. Those
// that it has an exception from do not.
func (t *Task) Under(book *rules.Book, workspace []string) rules.Rules {
	return book.Of(t.Folders(workspace)...).Without(t.Exceptions)
}

// Spend books what was used for work in some folders with the organization whose rules hold
// there, if any.
func (u TaskUsage) Spend(book *rules.Book, folders ...string) error {
	return book.Spend(u.CostUSD, int64(u.AllTokens()), folders...)
}

// AddException has a rule not count for the task until its work has landed. A second one for
// the same rule takes the place of the first.
func (s *Store) AddException(_ context.Context, id uuid.UUID, e rules.Exception) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Exceptions = append(slices.DeleteFunc(t.Exceptions, func(have rules.Exception) bool { return have.Rule == e.Rule }), e)
		return nil
	})
}

// LacksReview reports whether the rules want agents to look at work before it lands and they
// have not looked at this as it is now. When no person accepts it, they also have to have
// found nothing. Work that git has undone, without an agent, is what was there before.
func (t *Task) LacksReview(under rules.Rules, byPerson bool) bool {
	if under.Review != rules.ByAgent || t.TakesBack != nil && t.SessionID == nil {
		return false
	}
	return t.ReviewOutcome != ReviewClean && (!byPerson || t.ReviewOutcome != ReviewAttacks)
}
