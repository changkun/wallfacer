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
		"Only changes that are merged can be taken back.")
	failTaskAtWorkAgain = newFailure(http.StatusConflict, "task_at_work_again",
		"This task goes on with its work. Accept or cancel that first, then take all of it back.")
	failTaskTakenBack = newFailure(http.StatusConflict, "task_taken_back",
		"Another task takes this work back already.")
	failNothingToTakeBack = newFailure(http.StatusConflict, "task_nothing_to_take_back",
		"The changes of this task are not on their branch any more, so there is nothing to take back.")
	failTakeBack = newFailure(http.StatusInternalServerError, "task_take_back_failed",
		"Git could not take this work back, and nothing has changed. The server log has the reason.")
)

// TakeBackTask makes a task that undoes what another one has landed. Git does it
// where it can, and then the new task is accepted at once. Where later work has
// changed the same files an agent does it, and the person sees the result first.
func (b *Board) TakeBackTask(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	// A second press waits here and finds the task that the first one made.
	b.telling.Lock()
	defer b.telling.Unlock()
	tasks := b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true)
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.ID == id })
	switch {
	case i < 0:
		fail(w, r, failTaskNotFound, nil)
		return
	case !tasks[i].HasLanded():
		fail(w, r, failTaskNotLanded, nil)
		return
	case tasks[i].Status != store.TaskStatusDone && tasks[i].Status != store.TaskStatusCancelled:
		fail(w, r, failTaskAtWorkAgain, nil)
		return
	case slices.ContainsFunc(tasks, func(t store.Task) bool { return takesBack(t, id) }):
		fail(w, r, failTaskTakenBack, nil)
		return
	}
	// What has begun is finished, also when the browser has gone.
	ctx := context.WithoutCancel(r.Context())
	opts := store.TaskCreateOptions{ID: uuid.New(), TakesBack: &id, Title: "Take back: " + tasks[i].Label(), Project: b.projectAfter(tasks[i].Project)}
	setOwner(r.Context(), &opts)
	back, err := b.runner.TakeBack(ctx, opts.ID, &tasks[i])
	switch {
	case err != nil:
		fail(w, r, failTakeBack, err)
		return
	case len(back.Worktrees) == 0:
		fail(w, r, failNothingToTakeBack, nil)
		return
	}
	opts.Work, opts.Prompt = back.Work, takeBackPrompt(&tasks[i], back)
	opts.Told = b.failuresOf(ctx, id, slices.Sorted(maps.Keys(back.Worktrees)), tasks)
	then := work.Start // an agent does what git could not
	if len(back.Conflicts) == 0 {
		then = work.Accept
	}
	task, err := b.createWithWork(ctx, then, opts)
	if err != nil {
		fail(w, r, failTaskNotSaved, err)
		return
	}
	reply.JSON(w, http.StatusCreated, task)
}

// takesBack reports whether a task is about to undo the work of the task with this ID.
func takesBack(t store.Task, id uuid.UUID) bool {
	return t.TakesBack != nil && *t.TakesBack == id && t.Status != store.TaskStatusDone && t.Status != store.TaskStatusCancelled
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
		broken, fails := b.brokenBranch(ctx, shipping.Place{Repo: remote.Repo, Branch: shipping.BranchOf(folder)}, folder, tasks)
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
