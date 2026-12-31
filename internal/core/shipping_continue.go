// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// What can be in the way of a task that goes on with a pull request.
var (
	failPullOfFork = failure.New(failure.Conflict, "pull_request_from_a_fork",
		"The branch of this pull request is in another repository, to which Wallfacer cannot push.")
	FailPullNotTaken = failure.New(failure.Upstream, "pull_request_not_fetched",
		"The branch of this pull request could not be fetched. Check your access to the remote repository, then try again.")
	failPullNeedsNothing = failure.New(failure.Conflict, "pull_request_needs_nothing",
		"There is nothing to do in this pull request: no check failed, it has no conflict, and no review asks for a change.")
)

// GoOnWithPull has an agent go on with an open pull request, in a task for it. It reports whether
// there is a new one, which there is not when a task works on the pull request already.
func (b *Board) GoOnWithPull(ctx context.Context, place shipping.Place, name *PullName) (told ToldTask, made bool, refused *Refusal) {
	// Whoever asks a second time waits here and finds the task that was made first.
	b.telling.Lock()
	defer b.telling.Unlock()

	tasks := b.Store.ListTasks(ctx, false)
	ours := pullsIn(tasks, name.Folder)
	pull, refused := b.FindPull(ctx, place, name.Number, ours)
	if refused != nil {
		return ToldTask{}, false, refused
	}
	if task, taken := TaskOfPull(tasks, name.Folder, pull); taken {
		return ToldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: task.Status == store.TaskStatusInProgress}, false, nil
	}
	if pull.Fork {
		return ToldTask{}, false, &Refusal{Failure: failPullOfFork}
	}
	// The host names the reviews only of those that it is asked for.
	if pull, refused = b.FindPull(ctx, place, name.Number, append(ours, pull.ID)); refused != nil {
		return ToldTask{}, false, refused
	}
	// What has begun is finished, also when the browser has gone.
	told, refused = b.goOnWith(context.WithoutCancel(ctx), place, name.Folder, pull, store.TaskCreateOptions{CreatedBy: PersonIn(ctx)})
	return told, refused == nil, refused
}

// goOnWith makes a task for a pull request that has none, and starts it.
func (b *Board) goOnWith(ctx context.Context, place shipping.Place, folder string, pull github.Pull, opts store.TaskCreateOptions) (ToldTask, *Refusal) {
	news := shipping.NewsOf(pull, nil)
	if len(news) == 0 {
		return ToldTask{}, &Refusal{Failure: failPullNeedsNothing}
	}
	letter, err := shipping.AboutPull(ctx, b.github, place.Repo, pull, news)
	if err != nil {
		return ToldTask{}, &Refusal{Failure: GitHubFailure(err), Cause: err}
	}
	opts.ID, opts.Title, opts.Told = uuid.New(), pull.Title, letter.News
	opts.Prompt = fmt.Sprintf("Go on with the pull request #%d of %s, %q. Your branch has all of its commits.\n\n%s", pull.Number, pull.Author, pull.Title, letter.Text)
	if opts.Work, err = b.Runner.TakeOver(ctx, opts.ID, folder, place.Branch, pull); err != nil {
		return ToldTask{}, &Refusal{Failure: FailPullNotTaken, Cause: err}
	}
	task, err := b.createWithWork(ctx, work.Start, opts)
	if err != nil {
		return ToldTask{}, &Refusal{Failure: FailTaskNotSaved, Cause: err}
	}
	return ToldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: task.Status == store.TaskStatusInProgress}, nil
}
