// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
)

// EndPart is EndTurn for a part whose work has passed what is asked of it. One that reads is done,
// because its answer is all that there is to look at, and the lead does that. One that changes
// files is TaskStatusCommitting until its work is with that of its lead.
func (s *Store) EndPart(ctx context.Context, id uuid.UUID) (next TaskStatus, err error) {
	return s.endWork(ctx, id, func(t *Task) TaskStatus {
		if next := t.goesOnOrWaits(0); next == TaskStatusInProgress || t.WaitsForAnswer() {
			return next
		}
		if t.Part.Reads {
			return TaskStatusDone
		}
		return TaskStatusCommitting
	})
}

// PartsToMerge returns the parts of a task whose work is to be brought together with that of the
// task, in the order in which it has passed.
func (s *Store) PartsToMerge(ctx context.Context, lead uuid.UUID) []Task {
	parts := slices.DeleteFunc(s.PartsOf(ctx, lead), func(t Task) bool { return t.Status != TaskStatusCommitting })
	slices.SortStableFunc(parts, func(a, b Task) int { return a.UpdatedAt.Compare(b.UpdatedAt) })
	return parts
}

// PartMerged ends a part whose work is with that of its lead now. When the part has changed
// something, the task has come further, and its turns without a person count from here. It returns
// ErrNotLanding for a part that was given up meanwhile.
func (s *Store) PartMerged(ctx context.Context, id uuid.UUID, changed bool) error {
	part, err := s.GetTask(ctx, id)
	if err != nil {
		return err
	}
	if changed {
		if err := s.mutateTask(part.Part.Lead, func(t *Task) error { t.Alone = 0; return nil }); err != nil {
			return err
		}
	}
	return s.leaveLine(ctx, id, TriggerSystem, func(t *Task) error {
		t.enter(TaskStatusDone)
		return nil
	})
}

// ReturnPart has a part wait whose work does not fit that of its lead. Its agent is told so and goes
// on as soon as there is room. onto has the commits of the lead, by folder, that the work has to be
// put on, so that what comes from there does not count as work of the part. After the part has come
// back so many times in a row, it waits for its lead, and its agent reads that when it goes on.
func (s *Store) ReturnPart(ctx context.Context, id uuid.UUID, text string, onto map[string]string, most int) error {
	return s.partWaits(ctx, id, onto, func(t *Task) Message {
		t.Part.Returns++
		if t.Part.Returns >= most {
			return Message{About: AboutConflict, Text: text}
		}
		return Message{About: AboutMerge, Text: text}
	})
}

// BlockPart has a part wait for its lead whose work cannot be merged for a reason that its agent
// has nothing to do with. text says so to the agent, for when it goes on. For onto see
// [Store.ReturnPart].
func (s *Store) BlockPart(ctx context.Context, id uuid.UUID, text string, onto map[string]string) error {
	return s.partWaits(ctx, id, onto, func(*Task) Message { return Message{About: AboutVerdict, Text: text} })
}

// partWaits has a part wait that was to be merged, with a message for its agent.
func (s *Store) partWaits(ctx context.Context, id uuid.UUID, onto map[string]string, why func(*Task) Message) error {
	return s.leaveLine(ctx, id, TriggerSystem, func(t *Task) error {
		if t.BaseCommitHashes == nil {
			t.BaseCommitHashes = map[string]string{}
		}
		maps.Copy(t.BaseCommitHashes, onto)
		m := why(t)
		m.ID, m.From, m.Sent = uuid.New(), Sender{Kind: FromWallfacer}, time.Now()
		t.put(m)
		t.enter(TaskStatusWaiting)
		return nil
	})
}
