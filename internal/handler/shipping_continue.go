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

var (
	failPullOfFork = newFailure(http.StatusConflict, "pull_request_from_a_fork",
		"The branch of this pull request is in another repository, where wallfacer cannot push to.")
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
	// A second press waits here and finds the task that the first one made.
	b.telling.Lock()
	defer b.telling.Unlock()

	tasks := b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), false)
	ours := pullsIn(tasks, req.Folder)
	pull, ok := b.openPull(w, r, place, req.Number, ours)
	if !ok {
		return
	}
	if task, taken := taskOf(tasks, req.Folder, pull); taken {
		reply.JSON(w, http.StatusOK, toldTask{Task: shipping.TaskName{ID: task.ID, Title: task.Label()}, Works: task.Status == store.TaskStatusInProgress})
		return
	}
	if pull.Fork {
		fail(w, r, failPullOfFork, nil)
		return
	}
	// The host names the reviews only of those that it is asked for.
	if pull, ok = b.openPull(w, r, place, req.Number, append(ours, pull.ID)); !ok {
		return
	}
	var opts store.TaskCreateOptions
	setOwner(r.Context(), &opts)
	// What has begun is finished, also when the browser has gone.
	told, refused := b.goOnWith(context.WithoutCancel(r.Context()), place, req.Folder, pull, opts)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	reply.JSON(w, http.StatusCreated, told)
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
