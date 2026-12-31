// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// FailHooksToAllow is work in a repository whose hooks wait for the answer of the person.
var FailHooksToAllow = failure.New(failure.Conflict, "hooks_not_allowed",
	"The hooks of this repository are not allowed yet.")

// MakeTaskAfter makes the task of an instruction that follows a landing or a release, see
// [runner.TaskMaker]. Its date is now, so it starts as soon as there is room, unless a rule is
// against that.
func (a *App) MakeTaskAfter(ctx context.Context, workspace string, task store.TaskCreateOptions) error {
	b, leave, err := a.OpenBoard(workspace)
	if err != nil {
		return err
	}
	defer leave()
	owner := b.Record()
	task.CreatedBy, task.ScheduledAt = cmp.Or(task.CreatedBy, owner.CreatedBy), new(time.Now())
	_, err = b.MakeTask(ctx, store.TriggerSystem, work.Wait, task)
	return err
}

// goOnAfterLandings has begin what follows the landings of tasks whose hooks were not allowed
// until now, in the order in which they have landed.
func (b *Board) goOnAfterLandings(ctx context.Context) {
	tasks := slices.DeleteFunc(b.Store.ListTasksByStatus(ctx, store.TaskStatusDone), func(t store.Task) bool { return t.HeldHooks == nil })
	slices.SortFunc(tasks, func(x, y store.Task) int { return x.UpdatedAt.Compare(y.UpdatedAt) })
	for _, task := range tasks {
		if err := b.Runner.GoOnAfterLanding(task.ID); err != nil && !errors.Is(err, store.ErrNotLanded) {
			logger.Core.ErrorContext(ctx, "the hooks after a landing do not begin", "task", task.ID, "error", err)
		}
	}
}

// HeldByHooks reports whether the person has to answer to the hooks of a repository first.
func HeldByHooks(err error) bool {
	_, held := errors.AsType[*hookfile.Held](err)
	return held
}

// releaseIsNews is how long the person is shown what went wrong after a release. It has no task
// that could be archived.
const releaseIsNews = 24 * time.Hour

// failedAfterwards returns what went wrong once work was with others, by the task or the run
// after a release. Only the last run of each hook in a repository counts, because a deployment
// that works makes up for those before it.
func (b *Board) failedAfterwards(tasks []store.Task) map[string]*need {
	type hook struct {
		at         hooks.Moment
		folder, of string
	}
	last, released := map[hook]store.HookRun{}, b.Store.Released().Runs()
	note := func(runs []store.HookRun) {
		for _, run := range runs {
			of := hook{run.Moment, run.Folder, run.Of}
			if run.Moment.IsAfter() && !run.Started.Before(last[of].Started) {
				last[of] = run
			}
		}
	}
	for _, t := range tasks {
		note(t.Hooks)
	}
	note(released)
	wrong := func(run store.HookRun) bool {
		return run.Moment.IsAfter() && run.Outcome != "" && run.Outcome != hooks.Passed && last[hook{run.Moment, run.Folder, run.Of}].ID == run.ID
	}

	needs := map[string]*need{}
	for _, t := range tasks {
		if i := slices.IndexFunc(t.Hooks, wrong); i >= 0 && t.Status == store.TaskStatusDone && !t.Archived {
			needs[t.ID.String()] = &need{Kind: InboxTask, Title: t.Label(), project: &t.Project, Task: &t, stop: stopAfterwards(t.Hooks[i]), At: lastSeen(t.Hooks[i]), Path: pathOfTask(&t)}
		}
	}
	for _, run := range released {
		if until := lastSeen(run).Add(releaseIsNews); wrong(run) && time.Now().Before(until) {
			name := filepath.Base(run.Folder)
			needs[run.ID] = &need{
				Kind: InboxHook, Title: run.Version + " of " + name, stop: stopAfterwards(run), At: lastSeen(run), until: until,
				Path: pathOfRepository(name, "releases"), Repository: &InboxRepository{Folder: run.Folder, Name: name}, Hook: &run,
			}
		}
	}
	return needs
}

// lastSeen is when a run has ended, or has begun when nobody has seen its end.
func lastSeen(run store.HookRun) time.Time {
	if run.Ended.IsZero() {
		return run.Started
	}
	return run.Ended
}

func stopAfterwards(run store.HookRun) stop {
	switch run.Outcome {
	case hooks.Failed:
		return stop{why: "“" + run.Name + "” failed", do: "Read its output"}
	case hooks.Stopped:
		return stop{why: "“" + run.Name + "” was interrupted", do: "See how far it came before you run it again"}
	default:
		return stop{why: "“" + run.Name + "” could not run", do: "Read its output"}
	}
}

// RunAgainAfterRelease runs a hook again on the release after which it ran.
func (b *Board) RunAgainAfterRelease(ctx context.Context, run store.HookRun) error {
	return b.Runner.RunAgainAfterRelease(ctx, b.key, run)
}
