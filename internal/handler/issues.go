// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// A task can begin with an issue of a tracker. The person chooses one, reads its text as the
// prompt of a new task, and starts it. How issues become tasks without that is in
// automation_labels.go.

var (
	failIssueAddress = newFailure(http.StatusBadRequest, "issue_address_invalid",
		"This is not an issue of a connected GitHub account or Linear workspace.")
	failIssueNotFound = newFailure(http.StatusNotFound, "issue_not_found",
		"Issue not found, or the connection has no access to its repository.")
	failIssuesForbidden = newFailure(http.StatusForbidden, "issues_forbidden",
		"The GitHub connection cannot read issues. Allow “Issues: Read-only” in the settings of its app on GitHub.")
)

const (
	// atOnce is how many questions for issues one request has at the same time.
	atOnce = 8
	// longestAsk is how long one of them can take. The issues of the other trackers wait for
	// it.
	longestAsk = 15 * time.Second
)

// issuePlace is a tracker with what a workspace needs of it.
type issuePlace struct {
	issues.Tracker
	name store.Tracker
	// sources returns where the issues of the workspace are listed. For some trackers this needs
	// a connection.
	sources func(ctx context.Context) ([]string, error)
	// failure returns the answer for a question that the tracker refused.
	failure func(error) failure
}

// issuePlaces returns the trackers that this server can ask.
func (b *Board) issuePlaces() []issuePlace {
	var all []issuePlace
	if b.github != nil {
		all = append(all, issuePlace{github.Tracker{Connection: b.github}, store.TrackerGitHub, b.issueRepositories, githubIssueFailure})
	}
	if b.linear != nil {
		all = append(all, issuePlace{b.linear, store.TrackerLinear, b.issueTeams, linearFailure})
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
		logger.Handler.WarnContext(ctx, "it is not known whether Linear is connected", "error", err)
	}
	return status.Connected
}

// about returns what a task for an issue is about.
func (p issuePlace) about(text issues.Text) store.About {
	return store.About{Kind: store.AboutIssue, Tracker: p.name, Source: text.Source, ID: text.ID, Title: text.Title, URL: text.URL}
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
	if chosen := b.record().LinearTeams; len(chosen) > 0 {
		return chosen, nil
	}
	teams, err := b.linear.Teams(ctx)
	var keys []string
	for _, team := range teams {
		keys = append(keys, team.Key)
	}
	return keys, err
}

// githubIssueFailure is githubFailure for a question about issues, which an app can be
// forbidden to read.
func githubIssueFailure(err error) failure {
	switch {
	case errors.Is(err, issues.ErrForbidden):
		return failIssuesForbidden
	case errors.Is(err, issues.ErrNotFound):
		return failIssueNotFound
	}
	return githubFailure(err)
}

// issueList has what there is to do for a workspace in all trackers. Issues of the person
// come first, then the last changed.
//
//ts:export IssueList
type issueList struct {
	Issues []issueNote `json:"issues"`
	// Unread has those that could not be read.
	Unread []unreadIssues `json:"unread"`
	// Unconnected are the trackers that could have more for the workspace once the person
	// connects them, or connects them again.
	Unconnected []store.Tracker `json:"unconnected"`
}

// issueNote is an issue as the list shows it.
//
//ts:export IssueNote
type issueNote struct {
	Tracker   store.Tracker `json:"tracker"`
	Source    string        `json:"source"` // as in the task that is about it
	ID        string        `json:"id"`     // the same
	Title     string        `json:"title"`
	URL       string        `json:"url"`
	Author    string        `json:"author"`
	Mine      bool          `json:"mine"` // the person is to do it
	UpdatedAt time.Time     `json:"updated_at"`
	// Task is the last one that was made for it, or null.
	Task *shipping.TaskName `json:"task"`
}

// unreadIssues are those of one tracker that are missing in a list for the same reason.
//
//ts:export UnreadIssues
type unreadIssues struct {
	Tracker store.Tracker `json:"tracker"`
	// Sources are the repositories or the teams, and empty when it is not known which there
	// are.
	Sources []string `json:"sources"`
	// Code and Message are what a request says that fails for this reason.
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ListIssues answers with the open issues for the workspace.
func (b *Board) ListIssues(w http.ResponseWriter, r *http.Request) {
	places := b.issuePlaces()
	if len(places) == 0 {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	list, refused := listed(askForIssues(r.Context(), places, everyOpen))
	if refused != nil {
		fail(w, r, refused.failure, refused.cause)
		return
	}
	tasks := b.store.TasksForPrincipal(r.Context(), principalFromRequest(r), true)
	for i, issue := range list.Issues {
		list.Issues[i].Task = lastTaskFor(tasks, issue)
	}
	reply.JSON(w, http.StatusOK, list)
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

// openIssues is what a tracker says of one source. The source is empty when the tracker did
// not say which there are.
type openIssues struct {
	at     issuePlace
	source string
	issues []issues.Issue
	err    error
}

func everyOpen(ctx context.Context, place issuePlace, source string) ([]issues.Issue, error) {
	return place.Open(ctx, source)
}

// askForIssues asks each place for the issues of its sources that list returns, several at once.
func askForIssues(ctx context.Context, places []issuePlace, list func(ctx context.Context, place issuePlace, source string) ([]issues.Issue, error)) []openIssues {
	of := make([][]openIssues, len(places))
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
				of[i] = []openIssues{{at: place, err: err}}
				return
			}
			of[i] = make([]openIssues, len(sources))
			for j, source := range sources {
				asking.Go(func() {
					ask(func(ctx context.Context) {
						found, err := list(ctx, place, source)
						of[i][j] = openIssues{place, source, found, err}
					})
				})
			}
		})
	}
	asking.Wait()
	return slices.Concat(of...)
}

// listed makes one list of all answers. It refuses when none could be read and connecting a
// tracker would not help.
func listed(answers []openIssues) (issueList, *refusal) {
	list := issueList{Issues: []issueNote{}, Unread: []unreadIssues{}, Unconnected: []store.Tracker{}}
	var refused *refusal
	read := false
	for _, a := range answers {
		if a.err == nil {
			read = true
			list.add(a)
			continue
		}
		never, ended := errors.Is(a.err, issues.ErrNotConnected), errors.Is(a.err, issues.ErrEnded)
		if (never || ended) && !slices.Contains(list.Unconnected, a.at.name) {
			list.Unconnected = append(list.Unconnected, a.at.name)
		}
		if never {
			continue
		}
		why := &refusal{failure: a.at.failure(a.err), cause: a.err}
		list.miss(a, why.failure)
		if !ended {
			refused = cmp.Or(refused, why)
		}
	}
	if refused != nil && !read {
		return issueList{}, refused
	}
	slices.SortStableFunc(list.Issues, func(x, y issueNote) int {
		switch {
		case x.Mine == y.Mine:
			return y.UpdatedAt.Compare(x.UpdatedAt)
		case x.Mine:
			return -1
		}
		return 1
	})
	return list, nil
}

func (l *issueList) add(a openIssues) {
	for _, issue := range a.issues {
		l.Issues = append(l.Issues, issueNote{
			Tracker: a.at.name, Source: issue.Source, ID: issue.ID, Title: issue.Title, URL: issue.URL, Author: issue.Author, Mine: issue.Mine, UpdatedAt: issue.UpdatedAt,
		})
	}
}

// miss notes a source that could not be read, with those that are missing for the same
// reason.
func (l *issueList) miss(a openIssues, why failure) {
	at := slices.IndexFunc(l.Unread, func(u unreadIssues) bool { return u.Tracker == a.at.name && u.Code == why.Code() })
	if at < 0 {
		at = len(l.Unread)
		l.Unread = append(l.Unread, unreadIssues{Tracker: a.at.name, Sources: []string{}, Code: why.Code(), Message: why.Message()})
	}
	if a.source != "" {
		l.Unread[at].Sources = append(l.Unread[at].Sources, a.source)
	}
}

// lastTaskFor returns the newest of the tasks for an issue that was not cancelled, or nil.
func lastTaskFor(tasks []store.Task, issue issueNote) *shipping.TaskName {
	var last *store.Task
	for i, t := range tasks {
		if t.About.KeptIn() != issue.Tracker || t.About.ID != issue.ID || !strings.EqualFold(t.About.Source, issue.Source) || t.Status == store.TaskStatusCancelled {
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

// GetIssueText answers with the prompt of a task for one issue, which is given by its address
// or by a name that has its source in it, such as ENG-123. It can be any that the connection
// reaches, such as one of the repository that a project keeps for its issues.
func (b *Board) GetIssueText(w http.ResponseWriter, r *http.Request) {
	places := b.issuePlaces()
	if len(places) == 0 {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	place, ref, ok := issueNamed(places, r.URL.Query())
	if !ok {
		fail(w, r, failIssueAddress, nil)
		return
	}
	text, err := place.Read(r.Context(), ref)
	if err != nil {
		fail(w, r, place.failure(err), err)
		return
	}
	reply.JSON(w, http.StatusOK, issueText{About: place.about(text), Prompt: issues.Prompt(text)})
}

// issueNamed returns the issue that a request is about, and the tracker that has it.
func issueNamed(places []issuePlace, query url.Values) (issuePlace, issues.Ref, bool) {
	name, address := query.Get("name"), query.Get("url")
	for _, place := range places {
		if name != "" && place.name == store.TrackerLinear {
			ref, ok := linear.Named(name)
			return place, ref, ok
		}
		if ref, ok := place.At(address); ok {
			return place, ref, true
		}
	}
	return issuePlace{}, issues.Ref{}, false
}
