// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"slices"
	"weak"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// describedAtOnce is for how many tasks DescribeTasks writes at one opening of a workspace. Each
// can take two runs of an agent that nobody has asked for.
const describedAtOnce = 10

// DescribeTasks writes the titles and summaries that tasks lack, because an earlier version did
// not write them or the agent for it has failed. It does so in every workspace that is open or
// opened later: for the newest tasks, one after the other, and once for a task for which it
// fails. It returns when ctx ends.
func (r *Runner) DescribeTasks(ctx context.Context) {
	done := map[weak.Pointer[store.Store]]bool{} // a workspace that is opened again has another one
	r.atEveryOpening(ctx, func(h home) {
		if opened := weak.Make(h.store); !done[opened] {
			done[opened] = true
			r.describeSome(ctx, h.store)
		}
	})
}

func (r *Runner) describeSome(ctx context.Context, s *store.Store) {
	lacking := slices.DeleteFunc(s.ListTasks(ctx, true), func(t store.Task) bool { return !lacksTitle(&t) && !lacksSummary(s, &t) })
	slices.SortFunc(lacking, func(a, b store.Task) int { return b.CreatedAt.Compare(a.CreatedAt) })
	for _, task := range lacking[:min(len(lacking), describedAtOnce)] {
		if ctx.Err() != nil || !r.describe(s, task.ID) {
			return
		}
	}
}

// describe writes what a task lacks. It reports whether another one makes sense now: without an
// account, or with one that is at its limit, the agents fail for all of them.
func (r *Runner) describe(s *store.Store, id uuid.UUID) bool {
	defer r.holdHome(id)()
	if r.taskStore(id) != s {
		return false // the workspace has closed since, and its tasks have their turn when it is opened
	}
	t := r.recordIn(s, id)
	task, err := t.read()
	if err != nil {
		return true // it was deleted since
	}
	if lacksTitle(task) {
		if !r.isReadyFor(agents.Title, task) {
			return false
		}
		err = r.giveTitle(id, task.Prompt)
	}
	if err == nil && lacksSummary(s, task) {
		if !r.isReadyFor(agents.Oversight, task) {
			return false
		}
		err = r.summarizeOnce(s, id)
	}
	if r.shutdownCtx.Err() != nil {
		return false // it was cut off, and is written at the next opening
	}
	if err == nil {
		return true
	}
	logger.Runner.Warn("a title or a summary that a task lacks was not written", "task", id, "error", err)
	if errors.Is(err, ErrLimit) {
		return false
	}
	t.check("that a task stays without a description", s.LeaveUndescribed(t.ctx, id))
	return errors.Is(err, errNothingDone)
}

// summarizeOnce is GenerateOversight for a task whose own summary may have come meanwhile.
func (r *Runner) summarizeOnce(s *store.Store, id uuid.UUID) error {
	mu := r.oversightLock(id)
	mu.Lock()
	defer mu.Unlock()
	if o, err := s.GetOversight(id); err != nil || o.Status == store.OversightStatusReady {
		return err
	}
	return r.summarize(id)
}

// lacksTitle reports whether a title is to be written for the task. A run of a routine is called
// like the routine, also when that has no title.
func lacksTitle(t *store.Task) bool {
	return t.Title == "" && !t.TitleGenerating && !t.Undescribed && !t.IsRoutine() && t.Routine() == uuid.Nil
}

// lacksSummary reports whether agents have worked on the task, none does now, and no summary
// tells what they did. Work of which parts are open gets its summary at its end.
func lacksSummary(s *store.Store, t *store.Task) bool {
	if t.Undescribed || t.Turns == 0 || t.Parts.Open() > 0 {
		return false
	}
	switch t.Status {
	case store.TaskStatusBacklog, store.TaskStatusInProgress, store.TaskStatusCommitting:
		return false
	}
	o, err := s.GetOversight(t.ID)
	return err == nil && o.Status != store.OversightStatusReady
}

// isReadyFor reports whether a harness is there that can do the work of role for a task.
func (r *Runner) isReadyFor(role AgentRole, task *store.Task) bool {
	_, err := r.computerFor(task).For(choiceFor(r.settings(), role, task), needOf(role, task))
	return err == nil
}
