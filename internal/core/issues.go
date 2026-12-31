// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failIssueNotFound = failure.New(failure.NotFound, "issue_not_found",
		"Issue not found, or the connection has no access to its repository.")
	failIssuesForbidden = failure.New(failure.Forbidden, "issues_forbidden",
		"The GitHub connection cannot read issues. Allow “Issues: Read-only” in the settings of its app on GitHub.")
)

const (
	// atOnce is how many questions for issues one request has at the same time.
	atOnce = 8
	// longestAsk is how long one of them can take. The issues of the other trackers wait for
	// it.
	longestAsk = 15 * time.Second
)

// IssuePlace is a tracker with what a workspace needs of it.
type IssuePlace struct {
	issues.Tracker
	Name store.Tracker
	// sources returns where the issues of the workspace are listed. For some trackers this needs
	// a connection.
	sources func(ctx context.Context) ([]string, error)
	// Failure returns the answer for a question that the tracker refused.
	Failure func(error) failure.Failure
}

// IssuePlaces returns the trackers that this server can ask.
func (b *Board) IssuePlaces() []IssuePlace {
	var all []IssuePlace
	if b.github != nil {
		all = append(all, IssuePlace{github.Tracker{Connection: b.github}, store.TrackerGitHub, b.issueRepositories, githubIssueFailure})
	}
	if b.linear != nil {
		all = append(all, IssuePlace{b.linear, store.TrackerLinear, b.issueTeams, LinearFailure})
	}
	return all
}

// hasIssues reports whether there is a tracker with issues for the workspace.
func (b *Board) hasIssues(ctx context.Context) bool {
	if b.isOnGitHub(ctx) {
		return true
	}
	if b.linear == nil {
		return false
	}
	status, err := b.linear.Status()
	if err != nil {
		logger.Core.WarnContext(ctx, "it is not known whether Linear is connected", "error", err)
	}
	return status.Connected
}

// About returns what a task for an issue is about.
func (p IssuePlace) About(text issues.Text) store.About {
	return store.About{Kind: store.AboutIssue, Tracker: p.Name, Source: text.Source, ID: text.ID, Title: text.Title, URL: text.URL}
}

// issueRepositories returns the repositories of the workspace on GitHub.
func (b *Board) issueRepositories(context.Context) ([]string, error) {
	var names []string
	for _, remote := range b.reposOnGitHub() {
		names = append(names, remote.Repo.String())
	}
	return names, nil
}

// issueTeams returns the keys of the teams in Linear whose issues the workspace shows: those
// that were chosen for it, or all that the person is in.
func (b *Board) issueTeams(ctx context.Context) ([]string, error) {
	status, err := b.linear.Status()
	if err != nil {
		return nil, err
	}
	if !status.Connected {
		return nil, issues.ErrNotConnected
	}
	if chosen := b.Record().LinearTeams; len(chosen) > 0 {
		return chosen, nil
	}
	teams, err := b.linear.Teams(ctx)
	var keys []string
	for _, team := range teams {
		keys = append(keys, team.Key)
	}
	return keys, err
}

// githubIssueFailure is GitHubFailure for a question about issues, which an app can be
// forbidden to read.
func githubIssueFailure(err error) failure.Failure {
	switch {
	case errors.Is(err, issues.ErrForbidden):
		return failIssuesForbidden
	case errors.Is(err, issues.ErrNotFound):
		return failIssueNotFound
	}
	return GitHubFailure(err)
}

// reposOnGitHub returns the repositories that the folders of the workspace come from, each
// once.
func (b *Board) reposOnGitHub() []shipping.Remote {
	var remotes []shipping.Remote
	for _, folder := range b.Folders() {
		if remote := b.RemoteOf(folder); remote != nil && !slices.Contains(remotes, *remote) {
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

// OpenIssues is what a tracker says of one source. The source is empty when the tracker did
// not say which there are.
type OpenIssues struct {
	At     IssuePlace
	Source string
	Issues []issues.Issue
	Err    error
}

// AskForIssues asks each place for the issues of its sources that list returns, several at once.
func AskForIssues(ctx context.Context, places []IssuePlace, list func(ctx context.Context, place IssuePlace, source string) ([]issues.Issue, error)) []OpenIssues {
	of := make([][]OpenIssues, len(places))
	free := make(chan struct{}, atOnce)
	ask := func(question func(ctx context.Context)) {
		free <- struct{}{}
		defer func() { <-free }()
		ctx, done := context.WithTimeout(ctx, longestAsk)
		defer done()
		question(ctx)
	}
	var asking sync.WaitGroup
	for i, place := range places {
		asking.Go(func() {
			var sources []string
			var err error
			ask(func(ctx context.Context) { sources, err = place.sources(ctx) })
			if err != nil {
				of[i] = []OpenIssues{{At: place, Err: err}}
				return
			}
			of[i] = make([]OpenIssues, len(sources))
			for j, source := range sources {
				asking.Go(func() {
					ask(func(ctx context.Context) {
						found, err := list(ctx, place, source)
						of[i][j] = OpenIssues{place, source, found, err}
					})
				})
			}
		})
	}
	asking.Wait()
	return slices.Concat(of...)
}
