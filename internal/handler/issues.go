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
	"time"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// A task can begin with an issue of a tracker. The person chooses one, reads its text as the
// prompt of a new task, and starts it. How issues come to the Inbox is in inbox_issues.go.

var failIssueAddress = failure.New(failure.Invalid, "issue_address_invalid",
	"This is not an issue of a connected GitHub account or Linear workspace.")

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
	places := b.IssuePlaces()
	if len(places) == 0 {
		fail(w, r, failGitHubNotSetUp, nil)
		return
	}
	list, refused := listed(core.AskForIssues(r.Context(), places, everyOpen))
	if refused != nil {
		fail(w, r, refused.Failure, refused.Cause)
		return
	}
	tasks := b.Store.ListTasks(r.Context(), true)
	for i, issue := range list.Issues {
		list.Issues[i].Task = lastTaskFor(tasks, issue)
	}
	reply.JSON(w, http.StatusOK, list)
}

func everyOpen(ctx context.Context, place core.IssuePlace, source string) ([]issues.Issue, error) {
	return place.Open(ctx, source)
}

// listed makes one list of all answers. It refuses when none could be read and connecting a
// tracker would not help.
func listed(answers []core.OpenIssues) (issueList, *core.Refusal) {
	list := issueList{Issues: []issueNote{}, Unread: []unreadIssues{}, Unconnected: []store.Tracker{}}
	var refused *core.Refusal
	read := false
	for _, a := range answers {
		if a.Err == nil {
			read = true
			list.add(a)
			continue
		}
		never, ended := errors.Is(a.Err, issues.ErrNotConnected), errors.Is(a.Err, issues.ErrEnded)
		if (never || ended) && !slices.Contains(list.Unconnected, a.At.Name) {
			list.Unconnected = append(list.Unconnected, a.At.Name)
		}
		if never {
			continue
		}
		why := &core.Refusal{Failure: a.At.Failure(a.Err), Cause: a.Err}
		list.miss(a, why.Failure)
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

func (l *issueList) add(a core.OpenIssues) {
	for _, issue := range a.Issues {
		l.Issues = append(l.Issues, issueNote{
			Tracker: a.At.Name, Source: issue.Source, ID: issue.ID, Title: issue.Title, URL: issue.URL, Author: issue.Author, Mine: issue.Mine, UpdatedAt: issue.UpdatedAt,
		})
	}
}

// miss notes a source that could not be read, with those that are missing for the same
// reason.
func (l *issueList) miss(a core.OpenIssues, why failure.Failure) {
	at := slices.IndexFunc(l.Unread, func(u unreadIssues) bool { return u.Tracker == a.At.Name && u.Code == why.Code() })
	if at < 0 {
		at = len(l.Unread)
		l.Unread = append(l.Unread, unreadIssues{Tracker: a.At.Name, Sources: []string{}, Code: why.Code(), Message: why.Message()})
	}
	if a.Source != "" {
		l.Unread[at].Sources = append(l.Unread[at].Sources, a.Source)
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
	places := b.IssuePlaces()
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
		fail(w, r, place.Failure(err), err)
		return
	}
	reply.JSON(w, http.StatusOK, issueText{About: place.About(text), Prompt: issues.Prompt(text)})
}

// issueNamed returns the issue that a request is about, and the tracker that has it.
func issueNamed(places []core.IssuePlace, query url.Values) (core.IssuePlace, issues.Ref, bool) {
	name, address := query.Get("name"), query.Get("url")
	for _, place := range places {
		if name != "" && place.Name == store.TrackerLinear {
			ref, ok := linear.Named(name)
			return place, ref, ok
		}
		if ref, ok := place.At(address); ok {
			return place, ref, true
		}
	}
	return core.IssuePlace{}, issues.Ref{}, false
}
