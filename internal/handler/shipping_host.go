// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// What a person sees and does on the host from the shipping page, without going
// there.

var (
	failNotOnHost = newFailure(http.StatusConflict, "repository_not_on_github",
		"This repository is not on GitHub.")
	failCheckNumber = newFailure(http.StatusBadRequest, "check_not_named",
		"This is not the number of a check.")
	// failPullGone is a pull request that is not open, or no longer.
	failPullGone = newFailure(http.StatusNotFound, "pull_request_not_open",
		"This pull request is not open any more.")
	failMerge = newFailure(http.StatusConflict, "pull_request_not_merged",
		"GitHub did not merge the pull request.")
	failAnswerEmpty = newFailure(http.StatusBadRequest, "review_answer_empty",
		"The reply is empty. Write something first.")
	failAnswer = newFailure(http.StatusConflict, "review_answer_not_posted",
		"GitHub did not take the reply.")
	failRunAgain = newFailure(http.StatusConflict, "check_not_run_again",
		"GitHub did not run the check again.")
)

// placeOf returns where the repository in folder lives. It answers the request
// when it returns false.
func (b *Board) placeOf(w http.ResponseWriter, r *http.Request, folder string) (shipping.Place, bool) {
	if !b.requireGitFolder(w, r, folder) {
		return shipping.Place{}, false
	}
	if b.GitHub() == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return shipping.Place{}, false
	}
	remote := b.remoteOf(folder)
	if remote == nil {
		fail(w, r, failNotOnHost, nil)
		return shipping.Place{}, false
	}
	return shipping.Place{Repo: remote.Repo, Branch: shipping.BranchOf(r.Context(), folder)}, true
}

// checkList has the checks of a commit, those that failed first.
//
//ts:export CheckList
type checkList struct {
	Checks []github.Check `json:"checks"`
}

// ShippingChecks answers with the checks of a commit. A commit of a pull request
// comes with its number, because only then GitHub says which checks are required.
func (b *Board) ShippingChecks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	place, ok := b.placeOf(w, r, q.Get("folder"))
	if !ok {
		return
	}
	pull, _ := strconv.Atoi(q.Get("pull")) // 0 for a commit of the branch
	checks, err := b.GitHub().Checks(r.Context(), place.Repo, q.Get("commit"), pull)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, checkList{Checks: append([]github.Check{}, checks...)})
}

// checkLog is the end of the log of a check.
//
//ts:export CheckLog
type checkLog struct {
	Log string `json:"log"`
}

// jobOf reads the number of a check from the address. It answers the request when
// it returns false.
func jobOf(w http.ResponseWriter, r *http.Request) (int64, bool) {
	job, err := strconv.ParseInt(r.PathValue("job"), 10, 64)
	if err != nil || job <= 0 {
		fail(w, r, failCheckNumber, err)
		return 0, false
	}
	return job, true
}

// logShown is how much of a log the page gets, in bytes.
const logShown = 16 << 10

// ShippingCheckLog answers with the end of the log of a check, up to its last
// error.
func (b *Board) ShippingCheckLog(w http.ResponseWriter, r *http.Request) {
	job, ok := jobOf(w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, r.URL.Query().Get("folder"))
	if !ok {
		return
	}
	log, err := b.GitHub().Log(r.Context(), place.Repo, job, logShown)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, checkLog{Log: log})
}

// RunCheckAgain runs a check once more.
func (b *Board) RunCheckAgain(w http.ResponseWriter, r *http.Request) {
	job, ok := jobOf(w, r)
	if !ok {
		return
	}
	req, ok := decodeBody[struct {
		Folder string `json:"folder"`
	}](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	if err := b.GitHub().RunAgain(r.Context(), place.Repo, job); err != nil {
		failSaid(w, r, failRunAgain, err)
		return
	}
	b.hostChanged(place)
	reply.JSON(w, http.StatusAccepted, savedResponse{Status: "ok"})
}

// runList has what a tag started.
//
//ts:export WorkflowRuns
type runList struct {
	Runs []github.Run `json:"runs"`
}

// ReleaseRuns answers with what the push of a tag started.
func (b *Board) ReleaseRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	place, ok := b.placeOf(w, r, q.Get("folder"))
	if !ok {
		return
	}
	runs, err := b.GitHub().RunsOf(r.Context(), place.Repo, q.Get("tag"))
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	reply.JSON(w, http.StatusOK, runList{Runs: append([]github.Run{}, runs...)})
}

// A mergeRequest says what the person saw when they pressed: the pull request with
// its last commit, and what the button said it does.
type mergeRequest struct {
	Folder string          `json:"folder"`
	Number int             `json:"number"`
	Head   string          `json:"head"`
	Way    github.MergeWay `json:"way"`
}

// MergePull merges an open pull request, or has GitHub do it when it is ready.
func (b *Board) MergePull(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[mergeRequest](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	pull, ok := b.openPull(w, r, place, req.Number)
	if !ok {
		return
	}
	var of *store.Task
	if task, ok := taskOf(b.store.ListTasks(r.Context(), true), req.Folder, pull); ok {
		of = &task
	}
	if f, rule := b.mayMerge(req.Folder, of, pull, true); rule != "" {
		b.against(f, rule, false, req.Folder).answer(w, r)
		return
	}
	if err := b.GitHub().Merge(r.Context(), pull.ID, req.Head, req.Way); err != nil {
		failSaid(w, r, failMerge, err)
		return
	}
	b.hostChanged(place)
	reply.JSON(w, http.StatusOK, savedResponse{Status: "ok"})
}

// openPull returns an open pull request. It answers the request when it returns false.
func (b *Board) openPull(w http.ResponseWriter, r *http.Request, place shipping.Place, number int) (github.Pull, bool) {
	pull, refused := b.findPull(r.Context(), place, number, nil)
	if refused != nil {
		refused.answer(w, r)
	}
	return pull, refused == nil
}

// findPull returns an open pull request, with its reviews when its ID is in asked.
func (b *Board) findPull(ctx context.Context, place shipping.Place, number int, asked []string) (github.Pull, *refusal) {
	known := b.shipped.Get(ctx, place, "", asked, shippingAge)
	pulls := known.State.Pulls
	i := slices.IndexFunc(pulls, func(p github.Pull) bool { return p.Number == number && p.State == github.PullOpen })
	switch {
	case i >= 0:
		return pulls[i], nil
	case known.Err != nil:
		return github.Pull{}, &refusal{failure: githubFailure(known.Err), cause: known.Err}
	}
	return github.Pull{}, &refusal{failure: failPullGone}
}

// hostChanged has the host asked again about a branch, because something was done there.
func (h *Handler) hostChanged(place shipping.Place) { h.shipped.Forget(place) }

// reviewList has what was written about a pull request, each list oldest first.
//
//ts:export PullReviews
type reviewList struct {
	Reviews []github.Review `json:"reviews"`
	// Comments are below the pull request and on no line.
	Comments []github.PullComment `json:"comments"`
	// Told has the IDs of those that the agent of its task was sent.
	Told []string `json:"told"`
}

// ShippingReviews answers with what was written about a pull request.
func (b *Board) ShippingReviews(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	place, ok := b.placeOf(w, r, q.Get("folder"))
	if !ok {
		return
	}
	number, _ := strconv.Atoi(q.Get("number")) // 0 is no pull request
	pull, ok := b.openPull(w, r, place, number)
	if !ok {
		return
	}
	said, err := b.GitHub().Discussion(r.Context(), pull.ID)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	answer := reviewList{Reviews: said.Reviews, Comments: said.Comments, Told: []string{}}
	task, _ := taskOf(b.store.ListTasks(r.Context(), true), q.Get("folder"), pull)
	for _, review := range said.Reviews {
		if shipping.WasToldOf(task.Told, review.ID) {
			answer.Told = append(answer.Told, review.ID)
		}
	}
	reply.JSON(w, http.StatusOK, answer)
}

// A reviewAnswer is written in the name of the person, in the thread of a comment
// or, without one, below the pull request.
type reviewAnswer struct {
	Folder string `json:"folder"`
	Number int    `json:"number"`
	Thread string `json:"thread,omitempty"`
	Text   string `json:"text"`
}

// AnswerReview writes an answer to a review.
func (b *Board) AnswerReview(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[reviewAnswer](w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		fail(w, r, failAnswerEmpty, nil)
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	pull, ok := b.openPull(w, r, place, req.Number)
	if !ok {
		return
	}
	var err error
	if req.Thread != "" {
		err = b.GitHub().Answer(r.Context(), req.Thread, req.Text)
	} else {
		_, err = b.GitHub().Comment(r.Context(), place.Repo, pull.Number, req.Text)
	}
	if err != nil {
		failSaid(w, r, failAnswer, err)
		return
	}
	reply.JSON(w, http.StatusCreated, savedResponse{Status: "ok"})
}

// failSaid answers with f and with the reason that GitHub gives in its own words.
// When GitHub took no request at all, the person has something else to do.
func failSaid(w http.ResponseWriter, r *http.Request, f failure, err error) {
	said := github.Said(err)
	if said == "" || errors.Is(err, github.ErrUnauthorized) || errors.Is(err, github.ErrRateLimited) {
		failGitHub(w, r, err)
		return
	}
	failGit(w, r, f, err, said)
}
