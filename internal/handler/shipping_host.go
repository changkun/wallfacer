// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
)

// What a person sees and does on the host from the shipping page, without going
// there.

var (
	failNotOnHost = newFailure(http.StatusConflict, "repository_not_on_github",
		"This repository is not on GitHub.")
	failCheckNumber = newFailure(http.StatusBadRequest, "check_not_named",
		"This is not the number of a check.")
	failPullGone = newFailure(http.StatusNotFound, "pull_request_not_open",
		"This pull request is not open any more.")
	failMerge = newFailure(http.StatusConflict, "pull_request_not_merged",
		"GitHub did not merge the pull request.")
	failRunAgain = newFailure(http.StatusConflict, "check_not_run_again",
		"GitHub did not run the check again.")
)

// placeOf returns where the repository in folder lives. It answers the request
// when it returns false.
func (b *Board) placeOf(w http.ResponseWriter, r *http.Request, folder string) (shipping.Place, bool) {
	if !b.requireGitFolder(w, r, folder) {
		return shipping.Place{}, false
	}
	if b.github == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return shipping.Place{}, false
	}
	remote := b.remoteOf(folder)
	if remote == nil {
		fail(w, r, failNotOnHost, nil)
		return shipping.Place{}, false
	}
	return shipping.Place{Repo: remote.Repo, Branch: shipping.BranchOf(folder)}, true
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
	checks, err := b.github.Checks(r.Context(), place.Repo, q.Get("commit"), pull)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, checkList{Checks: append([]github.Check{}, checks...)})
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
	log, err := b.github.Log(r.Context(), place.Repo, job, logShown)
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, checkLog{Log: log})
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
	if err := b.github.RunAgain(r.Context(), place.Repo, job); err != nil {
		failSaid(w, r, failRunAgain, err)
		return
	}
	b.shipped.Forget(place)
	httpjson.Write(w, http.StatusAccepted, savedResponse{Status: "ok"})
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
	runs, err := b.github.RunsOf(r.Context(), place.Repo, q.Get("tag"))
	if err != nil {
		failGitHub(w, r, err)
		return
	}
	httpjson.Write(w, http.StatusOK, runList{Runs: append([]github.Run{}, runs...)})
}

// A mergeRequest says what the person saw when they pressed: the pull request with
// its last commit, and what the button said it does.
//
//ts:export MergeRequest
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
	known := b.shipped.Get(r.Context(), place, "", nil, shippingAge)
	pull, open := openPull(known.State, req.Number)
	if !open {
		if known.Err != nil {
			failGitHub(w, r, known.Err)
			return
		}
		fail(w, r, failPullGone, nil)
		return
	}
	if err := b.github.Merge(r.Context(), pull.ID, req.Head, req.Way); err != nil {
		failSaid(w, r, failMerge, err)
		return
	}
	b.shipped.Forget(place)
	httpjson.Write(w, http.StatusOK, savedResponse{Status: "ok"})
}

func openPull(s github.State, number int) (github.Pull, bool) {
	i := slices.IndexFunc(s.Pulls, func(p github.Pull) bool { return p.Number == number && p.State == github.PullOpen })
	if i < 0 {
		return github.Pull{}, false
	}
	return s.Pulls[i], true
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
