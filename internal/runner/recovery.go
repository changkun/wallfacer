// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// RecoverOrphanedTasks settles the tasks of a store that were under way when
// the server stopped. Their agents ended with it.
//
//   - A task in progress waits for its person, who has it go on. A part, and a task whose
//     parts are not over, goes on by itself when there is room. Without
//     its worktree it fails. When its agent had finished and hooks ran on its work, they
//     run again, see [Runner.KeepHooks].
//   - A task that was landing stays in the line, see [Runner.KeepLine].
//
// The worktrees of tasks that are over are collected at the end.
func (r *Runner) RecoverOrphanedTasks(ctx context.Context, s *store.Store) {
	r.adoptWorktrees(ctx, s)
	tasks := s.ListWork(ctx)
	for _, task := range tasks {
		if task.Status == store.TaskStatusInProgress {
			r.movePictures(task.ID, task.WorktreePaths)
			t := r.recordIn(s, task.ID)
			if _, open := hooksRan(&task); open && len(r.missingWorktrees(ctx, task)) == 0 {
				r.openCopies(ctx, t, task)
				r.hooking.goesOn(task.ID)
				continue
			}
			r.recoverRun(ctx, t, task)
		}
	}
	r.sendWhatIsLeft(tasks, s)
	r.collectWorktrees(ctx, s)
}

func (r *Runner) recoverRun(ctx context.Context, t taskRecord, task store.Task) {
	t.cutOff()
	t.evidenceIsOld()
	if missing := r.missingWorktrees(ctx, task); len(missing) > 0 {
		t.failsFor(store.FailureCategoryWorktree)
		t.event(store.EventTypeError, map[string]string{"error": fmt.Sprintf("The server was restarted, and the working copy of the task is gone for %s.", strings.Join(missing, ", "))})
		_ = t.force(store.TaskStatusFailed, store.TriggerRecovery) // logged; the next start tries again
		return
	}
	r.openCopies(ctx, t, task)
	goesOn := task.IsPart() || task.Parts.Open() > 0
	if !goesOn {
		t.failsFor(store.FailureCategoryInterrupted)
		t.filesUnchanged(r.hasNoChange(ctx, &task))
	}
	if t.force(store.TaskStatusWaiting, store.TriggerRecovery) != nil {
		return
	}
	if !goesOn {
		t.note("The server restarted while the agent was working, and the agent was stopped. Select Resume to continue.")
		return
	}
	// Whoever has started the task wants all of its parts done, and nobody else would write to them.
	t.note("The server restarted while the agent was working. The agent continues.")
	_, err := t.store.Post(ctx, t.id, store.Message{
		ID: uuid.New(), From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutRestart,
		Text: "Wallfacer was restarted in the middle of your turn. Look at your files first, because the last thing that you did can be half done. Then go on.",
	})
	t.check("that an agent goes on after a restart", err)
}

// openCopies puts the working copies of a task in order after a sync that has stopped in the
// middle.
func (r *Runner) openCopies(ctx context.Context, t taskRecord, task store.Task) {
	for folder, dir := range task.WorktreePaths {
		t.check("the end of a sync", r.place.Copy(folder, dir).Resume(ctx))
	}
}

// hooksRan reports whether the agents of a task in progress had finished and its hooks ran, or a
// review, when the server stopped: no agent has begun since, but theirs. It returns the last run.
func hooksRan(task *store.Task) (last store.HookRun, open bool) {
	ofHooks := map[int]bool{}
	for _, run := range task.Hooks {
		for _, answer := range run.Answers {
			ofHooks[answer.Turn] = true
		}
		if (run.Moment == hooks.Done || run.Kind == hooks.Review && run.Outcome == hooks.Stopped) && run.Started.After(last.Started) {
			last = run
		}
	}
	return last, last.ID != "" && !slices.ContainsFunc(task.Steps, func(s store.StepRun) bool {
		return !ofHooks[s.Turn] && s.Started.After(last.Started)
	})
}

// KeepHooks goes on with the hooks or the review that ran on finished work when the server stopped, in every
// workspace that is open or opened later. It returns when ctx ends.
func (r *Runner) KeepHooks(ctx context.Context) {
	r.atEveryOpening(ctx, func(h home) {
		for _, task := range h.store.ListWork(ctx, store.TaskStatusInProgress) {
			if !r.hooking.takesUp(task.ID) {
				continue
			}
			if last, _ := hooksRan(&task); last.Kind == hooks.Review {
				r.ReviewBackground(task.ID, last.Method)
				continue
			}
			r.HooksBackground(task.ID, "")
		}
	})
}

// missingWorktrees returns the folders whose working copy is gone.
func (r *Runner) missingWorktrees(ctx context.Context, task store.Task) []string {
	var missing []string
	for _, repo := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		if r.place.Copy(repo, task.WorktreePaths[repo]).Stands(ctx) == place.Missing {
			missing = append(missing, repo)
		}
	}
	return missing
}
