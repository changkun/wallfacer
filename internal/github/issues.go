// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/issues"
)

// Tracker is a connection as the place where people keep what there is to do. A source is a
// repository, as "owner/name", and the ID of an issue its number.
type Tracker struct{ *Connection }

// kindsOfErrors has what the errors of this package are to those who ask a tracker.
var kindsOfErrors = []struct{ of, kind error }{
	{ErrNoApp, issues.ErrNotConnected},
	{ErrNotConnected, issues.ErrNotConnected},
	{ErrUnauthorized, issues.ErrEnded},
	{ErrForbidden, issues.ErrForbidden},
	{ErrNotFound, issues.ErrNotFound},
	{ErrRateLimited, issues.ErrLimited},
}

// asTracker says of an error what it is to those who ask a tracker.
func asTracker(err error) error {
	for _, k := range kindsOfErrors {
		if errors.Is(err, k.of) {
			return fmt.Errorf("%w: %w", k.kind, err)
		}
	}
	return err
}

// repoOf returns the repository that a source names.
func repoOf(source string) (Repo, error) {
	owner, name, ok := strings.Cut(source, "/")
	if !ok {
		return Repo{}, fmt.Errorf("%q names no repository: %w", source, ErrNotFound)
	}
	return Repo{Owner: owner, Name: name}, nil
}

const issuesQuery = `query($owner: String!, $name: String!) {
	viewer { login }
	repository(owner: $owner, name: $name) {
		issues(states: OPEN, first: 100, orderBy: {field: UPDATED_AT, direction: DESC}) {
			nodes { number title url updatedAt author { login } assignees(first: 20) { nodes { login } } }
		}
	}
}`

// Open returns the 100 open issues of a repository that changed last, the newest change
// first. Pull requests are none of them.
func (t Tracker) Open(ctx context.Context, source string) ([]issues.Issue, error) {
	var answer struct {
		Viewer     account `json:"viewer"`
		Repository *struct {
			Issues struct {
				Nodes []struct {
					Number    int       `json:"number"`
					Title     string    `json:"title"`
					URL       string    `json:"url"`
					UpdatedAt time.Time `json:"updatedAt"`
					Author    *account  `json:"author"`
					Assignees struct {
						Nodes []account `json:"nodes"`
					} `json:"assignees"`
				} `json:"nodes"`
			} `json:"issues"`
		} `json:"repository"`
	}
	repo, err := repoOf(source)
	if err == nil {
		err = t.graph(ctx, issuesQuery, map[string]any{"owner": repo.Owner, "name": repo.Name}, &answer)
	}
	if err == nil && answer.Repository == nil {
		err = ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read the issues of %s: %w", source, asTracker(err))
	}
	found := make([]issues.Issue, 0, len(answer.Repository.Issues.Nodes))
	for _, n := range answer.Repository.Issues.Nodes {
		found = append(found, issues.Issue{
			Ref: issues.Ref{Source: source, ID: strconv.Itoa(n.Number)}, Title: n.Title, URL: n.URL, Author: n.Author.name(), UpdatedAt: n.UpdatedAt,
			Mine: slices.Contains(n.Assignees.Nodes, answer.Viewer),
		})
	}
	return found, nil
}

const issueQuery = `query($owner: String!, $name: String!, $number: Int!) {
	repository(owner: $owner, name: $name) {
		issue(number: $number) {
			title url body authorAssociation author { login }
			comments(last: 20) { totalCount nodes { body authorAssociation isMinimized author { login } } }
		}
	}
}`

type postNode struct {
	Body        string   `json:"body"`
	Association string   `json:"authorAssociation"`
	Minimized   bool     `json:"isMinimized"` // somebody has hidden it, as spam or as outdated
	Author      *account `json:"author"`
}

func (n postNode) post() issues.Post {
	known := n.Association == "OWNER" || n.Association == "MEMBER" || n.Association == "COLLABORATOR"
	return issues.Post{Author: n.Author.name(), Text: n.Body, Known: known}
}

// Read returns what is written in an issue, which can be a closed one.
func (t Tracker) Read(ctx context.Context, ref issues.Ref) (issues.Text, error) {
	var answer struct {
		Repository *struct {
			Issue *struct {
				Title string `json:"title"`
				URL   string `json:"url"`
				postNode
				Comments struct {
					Total int        `json:"totalCount"`
					Nodes []postNode `json:"nodes"`
				} `json:"comments"`
			} `json:"issue"`
		} `json:"repository"`
	}
	repo, err := repoOf(ref.Source)
	number, notANumber := strconv.Atoi(ref.ID)
	if err == nil && notANumber != nil {
		err = fmt.Errorf("%q is no number: %w", ref.ID, ErrNotFound)
	}
	if err == nil {
		err = t.graph(ctx, issueQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}, &answer)
	}
	if err == nil && (answer.Repository == nil || answer.Repository.Issue == nil) {
		err = ErrNotFound
	}
	if err != nil {
		return issues.Text{}, fmt.Errorf("read the issue %s: %w", ref, asTracker(err))
	}
	n := answer.Repository.Issue
	text := issues.Text{Ref: ref, Title: n.Title, URL: n.URL, Posts: []issues.Post{n.post()}, Earlier: n.Comments.Total - len(n.Comments.Nodes)}
	for _, comment := range n.Comments.Nodes {
		if !comment.Minimized {
			text.Posts = append(text.Posts, comment.post())
		}
	}
	return text, nil
}

// At returns the issue whose page is at an address. It is false for one that is not on
// the GitHub of the connection, and for everything that is no issue.
func (t Tracker) At(address string) (issues.Ref, bool) {
	u, err := url.Parse(address)
	if err != nil {
		return issues.Ref{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "issues" || !strings.EqualFold(u.Scheme+"://"+u.Host, t.app().url()) {
		return issues.Ref{}, false
	}
	number, err := strconv.Atoi(parts[3])
	return issues.Ref{Source: Repo{Owner: parts[0], Name: parts[1]}.String(), ID: strconv.Itoa(number)}, err == nil && number > 0
}
