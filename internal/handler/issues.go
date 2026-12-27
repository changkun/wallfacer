// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// A task can begin with an issue on GitHub. The person chooses one, reads its text as the
// prompt of a new task, and starts it. No issue starts a task by itself.

var (
	failIssueAddress = newFailure(http.StatusBadRequest, "issue_address_invalid",
		"This is not the address of an issue on the GitHub that you are connected to.")
	failIssueNotFound = newFailure(http.StatusNotFound, "issue_not_found",
		"GitHub has no such issue, or the connection does not reach its repository.")
	failIssuesForbidden = newFailure(http.StatusForbidden, "issues_forbidden",
		"The connection to GitHub may not read issues. Allow “Issues: Read-only” in the settings of its app on GitHub.")
)

// issueFailure returns the answer for a question about issues that GitHub refused.
func issueFailure(err error) failure {
	switch {
	case errors.Is(err, issues.ErrForbidden):
		return failIssuesForbidden
	case errors.Is(err, issues.ErrNotFound):
		return failIssueNotFound
	}
	return githubFailure(err)
}

// issueList has what there is to do in the repositories of a workspace, by those who write
// issues there. Those of the person come first, then the last changed.
//
//ts:export IssueList
type issueList struct {
	Issues []issueNote `json:"issues"`
	// Unread has the repositories whose issues could not be read.
	Unread []string `json:"unread"`
}

// issueNote is an issue as the list shows it.
//
//ts:export IssueNote
type issueNote struct {
	Repository string    `json:"repository"` // "owner/name"
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	Author     string    `json:"author"`
	Mine       bool      `json:"mine"` // the person is to do it
	UpdatedAt  time.Time `json:"updated_at"`
	// Task is the last one that was made for it, or null.
	Task *shipping.TaskName `json:"task"`
}

// ListIssues answers with the open issues of the repositories of the workspace.
func (b *Board) ListIssues(w http.ResponseWriter, r *http.Request) {
	if b.github == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	var sources []string
	for _, remote := range b.reposOnGitHub() {
		sources = append(sources, remote.Repo.String())
	}
	answer, err := issuesIn(r.Context(), github.Tracker{Connection: b.github}, sources)
	if err != nil {
		fail(w, r, issueFailure(err), err)
		return
	}
	tasks := b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true)
	for i, issue := range answer.Issues {
		answer.Issues[i].Task = lastTaskFor(tasks, issue)
	}
	httpjson.Write(w, http.StatusOK, answer)
}

// reposOnGitHub returns the repositories that the folders of the workspace come from, each
// once.
func (b *Board) reposOnGitHub() []shipping.Remote {
	var remotes []shipping.Remote
	for _, folder := range b.Folders() {
		if remote := b.remoteOf(folder); remote != nil && !slices.Contains(remotes, *remote) {
			remotes = append(remotes, *remote)
		}
	}
	return remotes
}

// pagesOnGitHub returns the addresses of these repositories.
func (b *Board) pagesOnGitHub() []string {
	pages := []string{}
	for _, remote := range b.reposOnGitHub() {
		pages = append(pages, remote.URL)
	}
	return pages
}

// issuesIn asks for the issues of several sources of a tracker at once. It fails when none
// could be read.
func issuesIn(ctx context.Context, tracker issues.Tracker, sources []string) (issueList, error) {
	answers, errs := make([][]issues.Issue, len(sources)), make([]error, len(sources))
	var asking sync.WaitGroup
	for i, source := range sources {
		asking.Go(func() { answers[i], errs[i] = tracker.Open(ctx, source) })
	}
	asking.Wait()
	all := issueList{Issues: []issueNote{}, Unread: []string{}}
	for i, source := range sources {
		if errs[i] != nil {
			all.Unread = append(all.Unread, source)
		}
		for _, issue := range answers[i] {
			number, err := strconv.Atoi(issue.ID)
			if err != nil {
				return issueList{}, fmt.Errorf("the issue %s of %s has no number: %w", issue.ID, source, err)
			}
			all.Issues = append(all.Issues, issueNote{
				Repository: source, Number: number, Title: issue.Title, URL: issue.URL, Author: issue.Author, Mine: issue.Mine, UpdatedAt: issue.UpdatedAt,
			})
		}
	}
	if len(sources) > 0 && len(all.Unread) == len(sources) {
		return issueList{}, errs[0]
	}
	slices.SortStableFunc(all.Issues, func(x, y issueNote) int {
		switch {
		case x.Mine == y.Mine:
			return y.UpdatedAt.Compare(x.UpdatedAt)
		case x.Mine:
			return -1
		}
		return 1
	})
	return all, nil
}

// lastTaskFor returns the newest of the tasks for an issue that was not cancelled, or nil.
func lastTaskFor(tasks []store.Task, issue issueNote) *shipping.TaskName {
	var last *store.Task
	for i, t := range tasks {
		if t.About == nil || t.About.Kind != store.AboutIssue || t.About.ID != strconv.Itoa(issue.Number) || !strings.EqualFold(t.About.Source, issue.Repository) || t.Status == store.TaskStatusCancelled {
			continue
		}
		if last == nil || t.CreatedAt.After(last.CreatedAt) {
			last = &tasks[i]
		}
	}
	if last == nil {
		return nil
	}
	return &shipping.TaskName{ID: last.ID, Title: last.Label()}
}

// issueText is what a task for an issue begins with.
//
//ts:export IssueText
type issueText struct {
	About  store.About `json:"about"`
	Prompt string      `json:"prompt"`
}

// GetIssueText answers with the prompt of a task for the issue at an address. It can be one of
// any repository that the connection reaches, such as the one that a project keeps for its
// issues.
func (b *Board) GetIssueText(w http.ResponseWriter, r *http.Request) {
	if b.github == nil {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	tracker := github.Tracker{Connection: b.github}
	ref, ok := tracker.At(r.URL.Query().Get("url"))
	if !ok {
		fail(w, r, failIssueAddress, nil)
		return
	}
	text, err := tracker.Read(r.Context(), ref)
	if err != nil {
		fail(w, r, issueFailure(err), err)
		return
	}
	httpjson.Write(w, http.StatusOK, issueText{About: shipping.ForIssue(text), Prompt: issues.Prompt(text)})
}
