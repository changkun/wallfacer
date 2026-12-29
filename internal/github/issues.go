// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"fmt"
	"maps"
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

// Without labels it is about all issues.
const issuesQuery = `query($owner: String!, $name: String!, $labels: [String!]) {
	viewer { login }
	repository(owner: $owner, name: $name) {
		issues(states: OPEN, labels: $labels, first: 100, orderBy: {field: UPDATED_AT, direction: DESC}) {
			nodes { number title url updatedAt author { login } assignees(first: 20) { nodes { login } } }
		}
	}
}`

// Open returns the 100 open issues of a repository that changed last, the newest change
// first. Pull requests are none of them.
func (t Tracker) Open(ctx context.Context, source string) ([]issues.Issue, error) {
	return t.list(ctx, source, nil)
}

// list asks for the issues of a repository that Open returns, with more variables.
func (t Tracker) list(ctx context.Context, source string, with map[string]any) ([]issues.Issue, error) {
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
		vars := map[string]any{"owner": repo.Owner, "name": repo.Name}
		maps.Copy(vars, with)
		err = t.graph(ctx, issuesQuery, vars, &answer)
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
			Source: source, ID: strconv.Itoa(n.Number), Title: n.Title, URL: n.URL, Author: n.Author.name(), UpdatedAt: n.UpdatedAt,
			Mine: slices.Contains(n.Assignees.Nodes, answer.Viewer), Assigned: len(n.Assignees.Nodes) > 0,
		})
	}
	return found, nil
}

const issueQuery = `query($owner: String!, $name: String!, $number: Int!) {
	repository(owner: $owner, name: $name) {
		issue(number: $number) {
			title url body authorAssociation createdAt lastEditedAt author { login } editor { login }
			comments(last: 20) { totalCount nodes { body authorAssociation isMinimized createdAt lastEditedAt author { login } } }
			timelineItems(last: 100, itemTypes: [LABELED_EVENT, RENAMED_TITLE_EVENT]) {
				nodes {
					__typename
					... on LabeledEvent { createdAt label { name } actor { __typename login } }
					... on RenamedTitleEvent { createdAt actor { __typename login } }
				}
			}
		}
	}
}`

type postNode struct {
	Body        string     `json:"body"`
	Association string     `json:"authorAssociation"`
	Minimized   bool       `json:"isMinimized"` // somebody has hidden it, as spam or as outdated
	Author      *account   `json:"author"`
	CreatedAt   time.Time  `json:"createdAt"`
	EditedAt    *time.Time `json:"lastEditedAt"`
}

func (n postNode) post() issues.Post {
	known := n.Association == "OWNER" || n.Association == "MEMBER" || n.Association == "COLLABORATOR"
	at := n.CreatedAt
	if n.EditedAt != nil {
		at = *n.EditedAt
	}
	return issues.Post{Author: n.Author.name(), Text: n.Body, Known: known, At: at, Outsider: !known}
}

type issueNode struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	postNode
	Editor   *account `json:"editor"` // who has changed it last, or nil
	Comments struct {
		Total int        `json:"totalCount"`
		Nodes []postNode `json:"nodes"`
	} `json:"comments"`
	Timeline struct {
		Nodes []issueEvent `json:"nodes"`
	} `json:"timelineItems"`
}

// issueEvent is that a label was set or that the title was changed.
type issueEvent struct {
	Kind      string    `json:"__typename"`
	CreatedAt time.Time `json:"createdAt"`
	Label     named     `json:"label"`
	Actor     *struct {
		Kind string `json:"__typename"`
		account
	} `json:"actor"`
}

func (e issueEvent) isBy(who *account) bool {
	return e.Actor != nil && who != nil && e.Actor.account == *who
}

func (n *issueNode) text(ref issues.Ref) issues.Text {
	text := issues.Text{Ref: ref, Title: n.Title, URL: n.URL, Posts: []issues.Post{n.post()}, Earlier: n.Comments.Total - len(n.Comments.Nodes)}
	for _, comment := range n.Comments.Nodes {
		if !comment.Minimized {
			text.Posts = append(text.Posts, comment.post())
		}
	}
	return text
}

// changedByOutsider returns when the author has changed the title or the text last, if they
// may not write to the repository. Everybody else who can change them may decide about them.
func (n *issueNode) changedByOutsider() (at time.Time) {
	if !n.post().Outsider {
		return at
	}
	if n.EditedAt != nil && (n.Editor == nil || n.Author == nil || *n.Editor == *n.Author) {
		at = *n.EditedAt
	}
	for _, e := range n.Timeline.Nodes {
		if e.Kind == "RenamedTitleEvent" && (e.Actor == nil || e.isBy(n.Author)) && e.CreatedAt.After(at) {
			at = e.CreatedAt
		}
	}
	return at
}

func (t Tracker) node(ctx context.Context, ref issues.Ref) (Repo, *issueNode, error) {
	var answer struct {
		Repository *struct {
			Issue *issueNode `json:"issue"`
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
		return repo, nil, fmt.Errorf("read the issue %s: %w", ref, asTracker(err))
	}
	return repo, answer.Repository.Issue, nil
}

// Read returns what is written in an issue, which can be a closed one.
func (t Tracker) Read(ctx context.Context, ref issues.Ref) (issues.Text, error) {
	_, n, err := t.node(ctx, ref)
	if err != nil {
		return issues.Text{}, err
	}
	return n.text(ref), nil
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
