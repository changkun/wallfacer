// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// An Issue is one of a repository, as a list shows it.
type Issue struct {
	Number    int
	Title     string
	URL       string
	Author    string
	Mine      bool // the person who asks is to do it
	UpdatedAt time.Time
}

const issuesQuery = `query($owner: String!, $name: String!) {
	viewer { login }
	repository(owner: $owner, name: $name) {
		issues(states: OPEN, first: 100, orderBy: {field: UPDATED_AT, direction: DESC}) {
			nodes { number title url updatedAt author { login } assignees(first: 20) { nodes { login } } }
		}
	}
}`

// Issues returns the 100 open issues of a repository that changed last, the newest
// change first. Pull requests are none of them.
func (c *Connection) Issues(ctx context.Context, repo Repo) ([]Issue, error) {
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
	err := c.graph(ctx, issuesQuery, map[string]any{"owner": repo.Owner, "name": repo.Name}, &answer)
	if err == nil && answer.Repository == nil {
		err = ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read the issues of %s: %w", repo, err)
	}
	issues := make([]Issue, 0, len(answer.Repository.Issues.Nodes))
	for _, n := range answer.Repository.Issues.Nodes {
		issues = append(issues, Issue{
			Number: n.Number, Title: n.Title, URL: n.URL, Author: n.Author.name(), UpdatedAt: n.UpdatedAt,
			Mine: slices.Contains(n.Assignees.Nodes, answer.Viewer),
		})
	}
	return issues, nil
}

// An IssueText is all that people have written in an issue.
type IssueText struct {
	Repo   Repo
	Number int
	Title  string
	URL    string
	// Posts are the text of the issue, and then the newest comments, oldest first.
	Posts []Post
	// Earlier is how many comments there are before those.
	Earlier int
}

// A Post is what one person has written.
type Post struct {
	Author string
	Text   string
	// Known reports that the author belongs to the repository. Everybody can write in the
	// issues of a public one.
	Known bool
}

const issueQuery = `query($owner: String!, $name: String!, $number: Int!) {
	repository(owner: $owner, name: $name) {
		issue(number: $number) {
			number title url body authorAssociation author { login }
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

// lineEnds leaves one sign for the end of a line, so that a text can be quoted line by line.
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func (n postNode) post() Post {
	known := n.Association == "OWNER" || n.Association == "MEMBER" || n.Association == "COLLABORATOR"
	return Post{Author: n.Author.name(), Text: lineEnds.Replace(n.Body), Known: known}
}

// Issue returns what is written in an issue, which can be a closed one.
func (c *Connection) Issue(ctx context.Context, repo Repo, number int) (IssueText, error) {
	var answer struct {
		Repository *struct {
			Issue *struct {
				Number int    `json:"number"`
				Title  string `json:"title"`
				URL    string `json:"url"`
				postNode
				Comments struct {
					Total int        `json:"totalCount"`
					Nodes []postNode `json:"nodes"`
				} `json:"comments"`
			} `json:"issue"`
		} `json:"repository"`
	}
	err := c.graph(ctx, issueQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}, &answer)
	if err == nil && (answer.Repository == nil || answer.Repository.Issue == nil) {
		err = ErrNotFound
	}
	if err != nil {
		return IssueText{}, fmt.Errorf("read the issue %s#%d: %w", repo, number, err)
	}
	n := answer.Repository.Issue
	issue := IssueText{Repo: repo, Number: n.Number, Title: n.Title, URL: n.URL, Posts: []Post{n.post()}, Earlier: n.Comments.Total - len(n.Comments.Nodes)}
	for _, comment := range n.Comments.Nodes {
		if !comment.Minimized {
			issue.Posts = append(issue.Posts, comment.post())
		}
	}
	return issue, nil
}

// IssueAt returns the issue whose page is at an address. It is false for one that is not on
// the GitHub of the connection, and for everything that is no issue.
func (c *Connection) IssueAt(address string) (repo Repo, number int, ok bool) {
	u, err := url.Parse(address)
	if err != nil {
		return Repo{}, 0, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "issues" || !strings.EqualFold(u.Scheme+"://"+u.Host, c.app().url()) {
		return Repo{}, 0, false
	}
	number, err = strconv.Atoi(parts[3])
	return Repo{Owner: parts[0], Name: parts[1]}, number, err == nil && number > 0
}
