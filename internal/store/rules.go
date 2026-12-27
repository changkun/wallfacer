// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/rules"
)

// Held is why no agent works on a task.
//
//ts:export
type Held struct {
	Rule rules.Rule `json:"rule"`
	Text string     `json:"text"` // for its person
}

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

// HeldBy returns the rule that keeps agents from working on the task at present, or nil when
// none does.
func (t *Task) HeldBy(book *rules.Book, workspace []string) *Held {
	under := t.Under(book, workspace)
	switch {
	case under.TaskCost > 0 && t.Usage.CostUSD >= under.TaskCost:
		return &Held{Rule: rules.RuleTask, Text: fmt.Sprintf("In %s a task costs at most %s. This one has cost %s.",
			book.Given().Organization, harness.Dollars(under.TaskCost), harness.Dollars(t.Usage.CostUSD))}
	case book.MonthIsSpent(under):
		return &Held{Rule: rules.RuleMonth, Text: fmt.Sprintf("In %s a member spends at most %s in a month. You have spent %s.",
			book.Given().Organization, harness.Dollars(under.MonthCost), harness.Dollars(book.Spent()))}
	}
	return nil
}

// Spend books what was used for work in some folders with the organization whose rules hold
// there, if any.
func (u TaskUsage) Spend(book *rules.Book, folders ...string) error {
	return book.Spend(u.CostUSD, int64(u.AllTokens()), folders...)
}

// Hold has a task wait that is in progress, until [Store.Release]. One that no agent has
// begun goes back to the backlog. What was said to it is read then. A test that has not
// ended has said nothing.
func (s *Store) Hold(ctx context.Context, id uuid.UUID, why Held) error {
	to := TaskStatusWaiting
	err := s.mutateTask(id, func(t *Task) error {
		if t.Turns == 0 && t.SessionID == nil && len(t.WorktreePaths) == 0 {
			to = TaskStatusBacklog
		}
		if err := TaskMachine.Validate(t.Status, to); err != nil {
			return err
		}
		if t.IsTestRun {
			t.dropTest()
		}
		t.Held = &why
		t.enter(to)
		return nil
	})
	if err == nil {
		s.recordChange(ctx, id, TaskStatusInProgress, to, TriggerSystem)
	}
	return err
}

// Release lets agents work on a task again. It does not start one.
func (s *Store) Release(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Held = nil
		return nil
	})
}

// AddException has a rule not count for the task until its work has landed, and not hold it
// any more. A second one for the same rule takes the place of the first.
func (s *Store) AddException(_ context.Context, id uuid.UUID, e rules.Exception) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Exceptions = append(slices.DeleteFunc(t.Exceptions, func(have rules.Exception) bool { return have.Rule == e.Rule }), e)
		if t.Held != nil && t.Held.Rule == e.Rule {
			t.Held = nil
		}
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
	return t.ReviewOutcome != ReviewClean && !(byPerson && t.ReviewOutcome == ReviewAttacks)
}
