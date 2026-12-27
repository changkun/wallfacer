// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// A Submission is a pull request as somebody sees it who reviews it.
type Submission struct {
	Repo   Repo
	Number int
	Title  string
	URL    string
	Author string
	Text   string // what the author has written, in Markdown
	Head   string // the last commit
	Target string // the last commit of the branch that it is for
	State  PullState
	// Mine reports that the connected person has made it. GitHub lets nobody approve
	// their own.
	Mine bool
}

const submissionQuery = `query($owner: String!, $name: String!, $number: Int!) {
	repository(owner: $owner, name: $name) {
		pullRequest(number: $number) { title url body state headRefOid baseRefOid viewerDidAuthor author { login } }
	}
}`

// Submission returns a pull request with what its author has written.
func (c *Connection) Submission(ctx context.Context, repo Repo, number int) (Submission, error) {
	var answer struct {
		Repository *struct {
			Pull *struct {
				Title  string   `json:"title"`
				URL    string   `json:"url"`
				Body   string   `json:"body"`
				State  string   `json:"state"`
				Head   string   `json:"headRefOid"`
				Target string   `json:"baseRefOid"`
				Mine   bool     `json:"viewerDidAuthor"`
				Author *account `json:"author"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	err := c.graph(ctx, submissionQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "number": number}, &answer)
	if err == nil && (answer.Repository == nil || answer.Repository.Pull == nil) {
		err = ErrNotFound
	}
	if err != nil {
		return Submission{}, fmt.Errorf("read the pull request %s#%d: %w", repo, number, err)
	}
	p := answer.Repository.Pull
	return Submission{
		Repo: repo, Number: number, Title: p.Title, URL: p.URL, Author: p.Author.name(), Text: strings.ReplaceAll(p.Body, "\r\n", "\n"),
		Head: p.Head, Target: p.Target, State: PullState(strings.ToLower(p.State)), Mine: p.Mine,
	}, nil
}

// A Verdict is what a review decides.
//
//ts:export ReviewVerdict
type Verdict string

// The verdicts of a review.
const (
	VerdictComment Verdict = "comment" // decides nothing
	VerdictApprove Verdict = "approve"
	VerdictChanges Verdict = "changes" // asks for changes
)

// events are what GitHub calls them.
var events = map[Verdict]string{VerdictComment: "COMMENT", VerdictApprove: "APPROVE", VerdictChanges: "REQUEST_CHANGES"}

// IsValid reports whether v is one of the verdicts.
func (v Verdict) IsValid() bool { return events[v] != "" }

// A LineComment is written on a line that the pull request shows. GitHub refuses a review
// with one on any other line.
//
//ts:export
type LineComment struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	// Removed reports that the line is one of the file before the change.
	Removed bool   `json:"removed"`
	Text    string `json:"text"`
}

// Post writes a review of the commit head in the name of the person.
func (c *Connection) Post(ctx context.Context, repo Repo, number int, head string, verdict Verdict, text string, comments []LineComment) error {
	lines := []map[string]any{}
	for _, l := range comments {
		side := "RIGHT"
		if l.Removed {
			side = "LEFT"
		}
		lines = append(lines, map[string]any{"path": l.Path, "line": l.Line, "side": side, "body": l.Text})
	}
	err := c.rest(ctx, http.MethodPost, repo.path("/pulls/%d/reviews", number), map[string]any{
		"commit_id": head, "event": events[verdict], "body": text, "comments": lines,
	}, nil)
	if err != nil {
		return fmt.Errorf("post the review of %s#%d: %w", repo, number, err)
	}
	return nil
}
