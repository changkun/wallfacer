// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

// What can be in the way of a task that goes on with a pull request.
var (
	failPullOfFork = newFailure(http.StatusConflict, "pull_request_from_a_fork",
		"The branch of this pull request is in another repository, to which Wallfacer cannot push.")
	failPullNotTaken = newFailure(http.StatusBadGateway, "pull_request_not_fetched",
		"The branch of this pull request could not be fetched. Check your access to the remote repository, then try again.")
	failPullNeedsNothing = newFailure(http.StatusConflict, "pull_request_needs_nothing",
		"There is nothing to do in this pull request: no check failed, it has no conflict, and no review asks for a change.")
)

// ContinuePull has a new task go on with the pull request of somebody else, for what
// its checks and its reviews ask for.
func (b *Board) ContinuePull(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[pullName](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	told, made, refused := b.goOnWithPull(r.Context(), place, req)
	switch {
	case refused != nil:
		refused.answer(w, r)
	case made:
		reply.JSON(w, http.StatusCreated, told)
	default:
		reply.JSON(w, http.StatusOK, told)
	}
}

// goOnWithPull has an agent go on with an open pull request, in a task for it. It reports whether
// there is a new one, which there is not when a task works on the pull request already.
func (b *Board) goOnWithPull(ctx context.Context, place shipping.Place, name *pullName) (told toldTask, made bool, refused *refusal) {
	// Whoever asks a second time waits here and finds the task that was made first.
	b.telling.Lock()
	defer b.telling.Unlock()

	tasks := b.store.ListTasks(ctx, false)
	ours := pullsIn(tasks, name.Folder)
	pull, refused := b.findPull(ctx, place, name.Number, ours)
	if refused != nil {
		return toldTask{}, false, refused
	}
	if task, taken := taskOf(tasks, name.Folder, pull); taken {
		return toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: task.Status == store.TaskStatusInProgress}, false, nil
	}
	if pull.Fork {
		return toldTask{}, false, &refusal{failure: failPullOfFork}
	}
	// The host names the reviews only of those that it is asked for.
	if pull, refused = b.findPull(ctx, place, name.Number, append(ours, pull.ID)); refused != nil {
		return toldTask{}, false, refused
	}
	// What has begun is finished, also when the browser has gone.
	told, refused = b.goOnWith(context.WithoutCancel(ctx), place, name.Folder, pull, store.TaskCreateOptions{CreatedBy: personIn(ctx)})
	return told, refused == nil, refused
}

// goOnWith makes a task for a pull request that has none, and starts it.
func (b *Board) goOnWith(ctx context.Context, place shipping.Place, folder string, pull github.Pull, opts store.TaskCreateOptions) (toldTask, *refusal) {
	news := shipping.NewsOf(pull, nil)
	if len(news) == 0 {
		return toldTask{}, &refusal{failure: failPullNeedsNothing}
	}
	letter, err := shipping.AboutPull(ctx, b.github, place.Repo, pull, news)
	if err != nil {
		return toldTask{}, &refusal{failure: githubFailure(err), cause: err}
	}
	opts.ID, opts.Title, opts.Told = uuid.New(), pull.Title, letter.News
	opts.Prompt = fmt.Sprintf("Go on with the pull request #%d of %s, %q. Your branch has all of its commits.\n\n%s", pull.Number, pull.Author, pull.Title, letter.Text)
	if opts.Work, err = b.runner.TakeOver(ctx, opts.ID, folder, place.Branch, pull); err != nil {
		return toldTask{}, &refusal{failure: failPullNotTaken, cause: err}
	}
	task, err := b.createWithWork(ctx, work.Start, opts)
	if err != nil {
		return toldTask{}, &refusal{failure: failTaskNotSaved, cause: err}
	}
	return toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: task.Status == store.TaskStatusInProgress}, nil
}
