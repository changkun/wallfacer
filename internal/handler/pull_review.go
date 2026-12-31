// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pullreview"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// A person reviews a pull request that no task has made, and has agents read it first. What
// they find is for the person: only what the person posts reaches the host.

var (
	failReviewEmpty = newFailure(http.StatusBadRequest, "pull_review_empty",
		"Enter a comment for the review.")
	failReviewVerdict = newFailure(http.StatusBadRequest, "pull_review_verdict_unknown",
		"Choose Comment, Approve or Send back.")
	failReviewPost = newFailure(http.StatusConflict, "pull_review_not_posted",
		"GitHub rejected the review.")
	failPullChange = newFailure(http.StatusConflict, "pull_request_not_readable",
		"The changes of this pull request could not be loaded.")
)

// shelf returns what agents found in the pull requests of the workspace.
func (b *Board) shelf() pullreview.Shelf {
	return pullreview.Of(filepath.Join(b.workspace.DataDir, b.key))
}

// submission returns the open pull request with a number. It answers the request when it
// returns false.
func (b *Board) submission(w http.ResponseWriter, r *http.Request, place shipping.Place, number int) (github.Submission, bool) {
	sub, err := b.GitHub().Submission(r.Context(), place.Repo, number)
	if err == nil && sub.State != github.PullOpen || errors.Is(err, github.ErrNotFound) {
		fail(w, r, failPullGone, err)
		return sub, false
	}
	if err != nil {
		failGitHub(w, r, err)
		return sub, false
	}
	return sub, true
}

// nameOf returns how a pull request is called where its readings are kept.
func nameOf(sub github.Submission) pullreview.Pull {
	return pullreview.Pull{Repository: sub.Repo.String(), Number: sub.Number}
}

// errNotFetched is a pull request whose commits cannot be fetched.
var errNotFetched = errors.New("fetch the commits of the pull request")

// changeOf returns what a pull request changes, and fetches its commits into folder when
// they are not there.
func changeOf(ctx context.Context, folder string, sub github.Submission) (pullreview.Change, error) {
	var missing []string
	for _, commit := range []string{sub.Target, sub.Head} {
		here, err := gitref.Tip(ctx, folder, commit)
		if err != nil {
			return pullreview.Change{}, err
		}
		if here == "" {
			missing = append(missing, commit)
		}
	}
	if len(missing) > 0 {
		if err := gitremote.FetchCommits(ctx, folder, missing...); err != nil {
			return pullreview.Change{}, fmt.Errorf("%w: %w", errNotFetched, err)
		}
	}
	return pullreview.Between(ctx, folder, sub.Target, sub.Head)
}

// A pullToReview is a pull request with all that a person needs for a review.
//
//ts:export PullToReview
type pullToReview struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Author string `json:"author"`
	Text   string `json:"text"` // what the author has written, in Markdown
	Head   string `json:"head"` // the last commit
	Mine   bool   `json:"mine"` // GitHub lets nobody approve their own
	Diff   string `json:"diff"`
}

// PullToReview answers with an open pull request and its changes.
func (b *Board) PullToReview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	place, ok := b.placeOf(w, r, q.Get("folder"))
	if !ok {
		return
	}
	number, _ := strconv.Atoi(q.Get("number")) // 0 is no pull request
	sub, ok := b.submission(w, r, place, number)
	if !ok {
		return
	}
	change, err := changeOf(r.Context(), q.Get("folder"), sub)
	if errors.Is(err, errNotFetched) {
		fail(w, r, failPullNotTaken, err)
		return
	}
	var diff string
	if err == nil {
		diff, err = change.Patch(r.Context())
	}
	if err != nil {
		fail(w, r, failPullChange, err)
		return
	}
	reply.JSON(w, http.StatusOK, pullToReview{
		Number: sub.Number, Title: sub.Title, URL: sub.URL, Author: sub.Author, Text: sub.Text, Head: sub.Head, Mine: sub.Mine, Diff: diff,
	})
}

// pullReadingAnswer has what agents found in a pull request, or how far they are.
//
//ts:export PullReadingAnswer
type pullReadingAnswer struct {
	Reading *pullreview.Reading `json:"reading"` // null when none has read it
}

// PullReading answers with what agents found in a pull request. It does not ask the host, so
// that a page can look often.
func (b *Board) PullReading(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	place, ok := b.placeOf(w, r, q.Get("folder"))
	if !ok {
		return
	}
	number, _ := strconv.Atoi(q.Get("number")) // 0 is no pull request
	reading, err := b.shelf().Get(pullreview.Pull{Repository: place.Repo.String(), Number: number})
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}
	reply.JSON(w, http.StatusOK, pullReadingAnswer{Reading: reading})
}

// ReadPull has agents read an open pull request up to its last commit. When they are at it
// already, they go on.
func (b *Board) ReadPull(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string `json:"folder"`
		Number int    `json:"number"`
	}](w, r)
	if !ok {
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	sub, ok := b.submission(w, r, place, req.Number)
	if !ok {
		return
	}
	reading, err := b.shelf().Begin(nameOf(sub), sub.Head)
	if err != nil && !errors.Is(err, pullreview.ErrAtWork) {
		fail(w, r, failInternal, err)
		return
	}
	if err == nil {
		b.goBackground("pull review", func() { b.read(sub, req.Folder) })
	}
	reply.JSON(w, http.StatusAccepted, pullReadingAnswer{Reading: &reading})
}

// read has two agents read a pull request.
func (b *Board) read(sub github.Submission, folder string) {
	at := atwork.Piece{Kind: atwork.Pull, ID: strconv.Itoa(sub.Number), Folder: folder, Name: sub.Title}
	agents := pullreview.Agents{
		Finder:  b.withoutTools(at, store.SandboxActivityPullReview, false),
		Checker: b.withoutTools(at, store.SandboxActivityPullReview, true),
	}
	err := b.shelf().Fill(b.open, nameOf(sub), func(ctx context.Context) (pullreview.Subject, error) {
		change, err := changeOf(ctx, folder, sub)
		return pullreview.Subject{Title: sub.Title, Author: sub.Author, Text: sub.Text, Change: change}, err
	}, agents)
	if err != nil {
		logger.Handler.Warn("a pull request was not read, or its findings were not checked", "workspace", b.id, "repository", sub.Repo, "pull", sub.Number, "error", err)
	}
}

// A pullReview is what a person says about a pull request.
type pullReview struct {
	Folder   string               `json:"folder"`
	Number   int                  `json:"number"`
	Head     string               `json:"head"` // the commit that the person has seen
	Verdict  github.Verdict       `json:"verdict"`
	Text     string               `json:"text"`
	Comments []github.LineComment `json:"comments"`
}

// PostReview posts a review in the name of the person.
func (b *Board) PostReview(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[pullReview](w, r)
	if !ok {
		return
	}
	if !req.Verdict.IsValid() {
		fail(w, r, failReviewVerdict, nil)
		return
	}
	if req.Verdict != github.VerdictApprove && strings.TrimSpace(req.Text) == "" && len(req.Comments) == 0 {
		fail(w, r, failReviewEmpty, nil)
		return
	}
	place, ok := b.placeOf(w, r, req.Folder)
	if !ok {
		return
	}
	if err := b.GitHub().Post(r.Context(), place.Repo, req.Number, req.Head, req.Verdict, req.Text, req.Comments); err != nil {
		failSaid(w, r, failReviewPost, err)
		return
	}
	if err := b.shelf().Remove(pullreview.Pull{Repository: place.Repo.String(), Number: req.Number}); err != nil {
		// The review is posted. What is left goes after some weeks.
		logger.Handler.WarnContext(r.Context(), "what agents found in a pull request stays", "pull", req.Number, "error", err)
	}
	b.hostChanged(place)
	reply.JSON(w, http.StatusCreated, savedResponse{Status: "ok"})
}
