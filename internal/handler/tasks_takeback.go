// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failTaskNotLanded = newFailure(http.StatusConflict, "task_not_landed",
		"Only merged changes can be reverted.")
	failTaskAtWorkAgain = newFailure(http.StatusConflict, "task_at_work_again",
		"This task is still being worked on. Accept or cancel it first, then revert it.")
	failTaskTakenBack = newFailure(http.StatusConflict, "task_taken_back",
		"Another task is already reverting this work.")
	failNothingToTakeBack = newFailure(http.StatusConflict, "task_nothing_to_take_back",
		"The changes of this task are no longer on their branch. There is nothing to revert.")
	failTakeBack = newFailure(http.StatusInternalServerError, "task_take_back_failed",
		"The revert failed. See the server log.")
)

// TakeBackTask makes a task that undoes what another one has landed. Git does it
// where it can, and then the new task is accepted at once. Where later work has
// changed the same files an agent does it, and the person sees the result first.
func (b *Board) TakeBackTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	task, refused := b.takeBack(r.Context(), id)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusCreated, task)
}

// takeBack makes the task that takes the work of another one back, because a person wants it.
func (b *Board) takeBack(ctx context.Context, id uuid.UUID) (*store.Task, *refusal) {
	// Whoever asks a second time waits here and finds the task that was made first.
	b.telling.Lock()
	defer b.telling.Unlock()
	tasks := b.store.ListTasks(ctx, true)
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.ID == id })
	switch {
	case i < 0:
		return nil, &refusal{failure: failTaskNotFound}
	case !tasks[i].HasLanded():
		return nil, &refusal{failure: failTaskNotLanded}
	case !tasks[i].Status.IsFinished():
		return nil, &refusal{failure: failTaskAtWorkAgain}
	case slices.ContainsFunc(tasks, func(t store.Task) bool { return takesBack(t, id) }):
		return nil, &refusal{failure: failTaskTakenBack}
	}
	// What has begun is finished, also when the browser has gone.
	ctx = context.WithoutCancel(ctx)
	opts := store.TaskCreateOptions{ID: uuid.New(), TakesBack: &id, Title: "Revert: " + tasks[i].Label(), Project: b.projectAfter(tasks[i].Project), CreatedBy: personIn(ctx)}
	back, err := b.runner.TakeBack(ctx, opts.ID, &tasks[i])
	switch {
	case err != nil:
		return nil, &refusal{failure: failTakeBack, cause: err}
	case len(back.Worktrees) == 0:
		return nil, &refusal{failure: failNothingToTakeBack}
	}
	opts.Work, opts.Prompt = back.Work, takeBackPrompt(&tasks[i], back)
	opts.Told = b.failuresOf(ctx, id, slices.Sorted(maps.Keys(back.Worktrees)), tasks)
	then := work.Start // an agent does what git could not
	if len(back.Conflicts) == 0 {
		then = work.Accept
	}
	task, err := b.createWithWork(ctx, then, opts)
	if err != nil {
		return nil, &refusal{failure: failTaskNotSaved, cause: err}
	}
	return task, nil
}

// takesBack reports whether a task is about to undo the work of the task with this ID.
func takesBack(t store.Task, id uuid.UUID) bool {
	return t.TakesBack != nil && *t.TakesBack == id && !t.Status.IsFinished()
}

// createWithWork makes a task that has work before an agent begins, which goes away when the
// task cannot be made.
func (b *Board) createWithWork(ctx context.Context, then work.Then, opts store.TaskCreateOptions) (*store.Task, error) {
	task, err := b.createOne(ctx, store.TriggerUser, then, opts)
	if task == nil && len(opts.Work.Worktrees) > 0 {
		b.runner.CleanupWorktrees(opts.ID, opts.Work.Worktrees, opts.Work.Branch)
	}
	return task, err
}

// failuresOf names the failures that are over when the work of a task is taken back:
// those of the branches that fail because of this task alone.
func (b *Board) failuresOf(ctx context.Context, id uuid.UUID, folders []string, tasks []store.Task) []string {
	var news []string
	for _, folder := range folders {
		remote := b.remoteOf(folder)
		if remote == nil {
			continue
		}
		broken, fails := b.brokenBranch(ctx, shipping.Place{Repo: remote.Repo, Branch: shipping.BranchOf(ctx, folder)}, folder, tasks)
		if note := broken.note; fails && !note.Others && len(note.Tasks) == 1 && note.Tasks[0].ID == id {
			news = append(news, shipping.NewsOfFailure(broken.failure))
		}
	}
	return news
}

// takeBackPrompt tells an agent what has to be undone, and how far git got.
func takeBackPrompt(task *store.Task, back runner.TakenBack) string {
	var text, open strings.Builder
	fmt.Fprintf(&text, "Take back what the task %q has changed. These are its changes:\n\n", task.Label())
	for _, folder := range slices.Sorted(maps.Keys(back.Worktrees)) {
		name := filepath.Base(back.Worktrees[folder])
		for _, m := range task.Landings() {
			if commit := m.Commits[folder]; commit != "" {
				fmt.Fprintf(&text, "- %s: `git diff %s %s`\n", name, m.Bases[folder], commit)
			}
		}
		if files := back.Conflicts[folder]; len(files) > 0 {
			fmt.Fprintf(&open, "- %s: %s\n", name, strings.Join(files, ", "))
		}
	}
	text.WriteString("\nKeep what came after them. If later work needs what is taken back, change it so that it works without.\n")
	if open.Len() > 0 {
		fmt.Fprintf(&text, "\nGit cannot do this by itself where later work has changed the same files, and has left these repositories as they are. Take the changes back there:\n\n%s", &open)
		if len(back.Conflicts) < len(back.Worktrees) {
			text.WriteString("\nIn the others it is done.\n")
		}
	}
	return text.String()
}
