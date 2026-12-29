// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"maps"
	"time"

	"github.com/google/uuid"
)

// A Budget is what a task may take, as its person thinks. Nothing is stopped by it. A part
// that is 0 has no bound.
//
//ts:export
type Budget struct {
	Minutes int     `json:"minutes,omitzero"` // in which agents work, all turns together
	CostUSD float64 `json:"cost_usd,omitzero"`
	Tokens  int     `json:"tokens,omitzero"` // all input tokens
}

// Worked returns for how long agents have worked on the task, all turns and tests together. The
// time in which several of them work counts once. Work of before schema version 6 is not in it.
func (t *Task) Worked() time.Duration { return time.Duration(t.WorkedMS) * time.Millisecond }

// Spent returns what the agents of the task have used, with those of its parts.
func (t *Task) Spent() TaskUsage {
	spent := t.Usage
	spent.Add(t.Parts.Usage)
	return spent
}

// spentByActivity splits what [Task.Spent] returns. The caller holds s.mu.
func (s *Store) spentByActivity(t *Task) map[SandboxActivity]TaskUsage {
	spent := maps.Clone(t.UsageBreakdown)
	for _, part := range partsIn(s.tasks, t.ID) {
		for activity, used := range part.UsageBreakdown {
			if spent == nil {
				spent = map[SandboxActivity]TaskUsage{}
			}
			sum := spent[activity]
			sum.Add(used)
			spent[activity] = sum
		}
	}
	return spent
}

// WorkedByAll is [Task.Worked] with the parts of the task. The time in which several of them work
// counts for each.
func (t *Task) WorkedByAll() time.Duration {
	return t.Worked() + time.Duration(t.Parts.WorkedMS)*time.Millisecond
}

// AddWorked adds whole milliseconds to the time that agents have worked on a task.
func (s *Store) AddWorked(_ context.Context, id uuid.UUID, d time.Duration) error {
	return s.mutateTask(id, func(t *Task) error {
		t.WorkedMS += d.Milliseconds()
		return nil
	})
}
