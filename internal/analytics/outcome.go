// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package analytics

import (
	"cmp"
	"slices"

	"latere.ai/x/wallfacer/internal/store"
)

// Outcome is what became of the work that money was spent on.
type Outcome string

// The outcomes. What a task has spent has the one that the task has now, also on the days
// before, so a day changes when a task that worked on it is merged.
const (
	Merged  Outcome = "merged"  // stays so when the task goes on afterwards
	Waiting Outcome = "waiting" // for a person or for the host
	Working Outcome = "working"
	Failed  Outcome = "failed"
	Dropped Outcome = "dropped"
	// Other is what cannot be merged: chats, notes, tasks that have not started and have a
	// title already, and those that ended without a change, as one that answers a question.
	Other Outcome = "other"
)

func outcomeOf(t *store.Task) Outcome {
	if t.HasLanded() && (!t.Unchanged || len(t.Merges) > 0) {
		return Merged
	}
	switch t.Status {
	case store.TaskStatusInProgress, store.TaskStatusCommitting:
		return Working
	case store.TaskStatusWaiting:
		return Waiting
	case store.TaskStatusFailed:
		return Failed
	case store.TaskStatusCancelled:
		return Dropped
	default:
		return Other
	}
}

const (
	mostTop    = 10
	mostInVain = 5
)

// rank puts the tasks into the report that spent the most, and those that spent the most and
// failed or were dropped.
func (r *Report) rank(all []TaskCost) {
	slices.SortStableFunc(all, func(a, b TaskCost) int { return cmp.Compare(b.CostUSD, a.CostUSD) })
	r.TopTasks = all[:min(mostTop, len(all))]
	for _, t := range all {
		if o := outcomeOf(t.Task); (o == Failed || o == Dropped) && t.CostUSD > 0 && len(r.InVain) < mostInVain {
			r.InVain = append(r.InVain, t)
		}
	}
}
