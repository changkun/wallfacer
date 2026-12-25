// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// A Pull is a pull request.
type Pull struct {
	ID     string // what GitHub calls the pull request in its API
	Number int
	Title  string
	URL    string
	Author string
	Draft  bool
	Fork   bool // its branch is in another repository

	Branch string
	Head   string // the commit that was pushed last
	State  PullState
	Merged string // the commit it was merged as, or empty

	Checks Checks
	Review ReviewState
	// AskedBy names who asks for changes.
	AskedBy []string
	// WaitsForMe reports that a review of the connected person is wanted.
	WaitsForMe bool
	Conflict   bool // it does not fit onto the branch any more
	Ready      bool // it can be merged now
	Auto       bool // GitHub merges it when it is ready
	Queue      *Place
	UpdatedAt  time.Time
}

// PullState is whether a pull request is open.
//
//ts:export PullState
type PullState string

// The states of a pull request.
const (
	PullOpen   PullState = "open"
	PullMerged PullState = "merged"
	PullClosed PullState = "closed" // without a merge
)

// ReviewState is what the reviews say together. It is empty when no review is
// needed and none was written.
//
//ts:export ReviewState
type ReviewState string

// The states of a review.
const (
	ReviewApproved ReviewState = "approved"
	ReviewChanges  ReviewState = "changes_requested"
	ReviewNeeded   ReviewState = "needed"
)

// A Place is where a pull request is in the merge queue.
//
//ts:export MergeQueuePlace
type Place struct {
	Position int `json:"position"`
	// Seconds is how long GitHub thinks it takes until it is merged, or 0.
	Seconds int  `json:"seconds"`
	Fails   bool `json:"fails"`
}

const pullFields = `fragment pull on PullRequest {
	id number title url isDraft isCrossRepository headRefName headRefOid state updatedAt
	author { login }
	mergeCommit { oid }
	mergeable mergeStateStatus reviewDecision
	autoMergeRequest { enabledAt }
	mergeQueueEntry { position state estimatedTimeToMerge }
	latestOpinionatedReviews(first: 20) { nodes { state author { login } } }
	reviewRequests(first: 20) { nodes { requestedReviewer { ... on User { login } } } }
	` + rollupFields + `
}`

type account struct {
	Login string `json:"login"`
}

type pullNode struct {
	ID        string    `json:"id"`
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Draft     bool      `json:"isDraft"`
	Fork      bool      `json:"isCrossRepository"`
	HeadName  string    `json:"headRefName"`
	HeadOid   string    `json:"headRefOid"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updatedAt"`
	Author    *account  `json:"author"` // nil when the account was deleted
	MergedAs  *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
	Mergeable  string    `json:"mergeable"`
	MergeState string    `json:"mergeStateStatus"`
	Review     string    `json:"reviewDecision"`
	Auto       *struct{} `json:"autoMergeRequest"`
	Queue      *struct {
		Position int    `json:"position"`
		State    string `json:"state"`
		Seconds  int    `json:"estimatedTimeToMerge"`
	} `json:"mergeQueueEntry"`
	Reviews struct {
		Nodes []struct {
			State  string   `json:"state"`
			Author *account `json:"author"`
		} `json:"nodes"`
	} `json:"latestOpinionatedReviews"`
	Requests struct {
		Nodes []struct {
			Reviewer *account `json:"requestedReviewer"`
		} `json:"nodes"`
	} `json:"reviewRequests"`
	Rollup *rollup `json:"statusCheckRollup"`
}

// ghost is the name GitHub shows for an account that was deleted.
const ghost = "ghost"

func (a *account) name() string {
	if a == nil || a.Login == "" {
		return ghost
	}
	return a.Login
}

func (n pullNode) pull(me string) Pull {
	p := Pull{
		ID: n.ID, Number: n.Number, Title: n.Title, URL: n.URL, Author: n.Author.name(), Draft: n.Draft, Fork: n.Fork,
		Branch: n.HeadName, Head: n.HeadOid, State: PullState(strings.ToLower(n.State)),
		Checks: n.Rollup.checks(), Conflict: n.Mergeable == "CONFLICTING", Auto: n.Auto != nil, UpdatedAt: n.UpdatedAt,
		// Unstable is a failed check that the repository does not require.
		Ready: n.MergeState == "CLEAN" || n.MergeState == "HAS_HOOKS" || n.MergeState == "UNSTABLE",
	}
	if n.MergedAs != nil && p.State == PullMerged {
		p.Merged = n.MergedAs.Oid
	}
	if n.Queue != nil {
		p.Queue = &Place{Position: n.Queue.Position, Seconds: n.Queue.Seconds, Fails: n.Queue.State == "UNMERGEABLE"}
	}
	for _, r := range n.Reviews.Nodes {
		switch r.State {
		case "CHANGES_REQUESTED":
			p.AskedBy = append(p.AskedBy, r.Author.name())
		case "APPROVED":
			p.Review = ReviewApproved
		}
	}
	// A repository without a rule for reviews has no decision, but the reviews
	// that were written still count for the person.
	switch {
	case n.Review == "APPROVED":
		p.Review = ReviewApproved
	case n.Review == "CHANGES_REQUESTED" || len(p.AskedBy) > 0:
		p.Review = ReviewChanges
	case n.Review == "REVIEW_REQUIRED":
		p.Review = ReviewNeeded
	}
	for _, r := range n.Requests.Nodes {
		p.WaitsForMe = p.WaitsForMe || r.Reviewer != nil && r.Reviewer.Login == me
	}
	return p
}

// Propose opens a pull request for a branch that was pushed, or returns the one
// that is open for it already.
func (c *Connection) Propose(ctx context.Context, repo Repo, branch, onto, title, text string) (Pull, error) {
	var made pullREST
	err := c.rest(ctx, http.MethodPost, repo.path("/pulls"), map[string]any{
		"title": title, "body": text, "head": branch, "base": onto,
	}, &made)
	if err == nil {
		return made.pull(), nil
	}
	if errors.Is(err, ErrRefused) {
		open, findErr := c.openPull(ctx, repo, branch)
		if findErr == nil && open != nil {
			return *open, nil
		}
	}
	return Pull{}, fmt.Errorf("open a pull request for %s: %w", branch, err)
}

func (c *Connection) openPull(ctx context.Context, repo Repo, branch string) (*Pull, error) {
	var found []pullREST
	if err := c.rest(ctx, http.MethodGet, repo.path("/pulls?state=open&per_page=10&head=%s", url.QueryEscape(repo.Owner+":"+branch)), nil, &found); err != nil {
		return nil, err
	}
	// GitHub lists every open pull request when it does not understand the
	// filter, so what it returns is compared.
	for _, f := range found {
		owner, name, _ := strings.Cut(f.Head.Label, ":")
		if name == branch && strings.EqualFold(owner, repo.Owner) {
			return new(f.pull()), nil
		}
	}
	return nil, nil
}

// pullREST is a pull request as the REST API has it. It has fewer facts, and the
// next question about the state has the rest.
type pullREST struct {
	NodeID string   `json:"node_id"`
	Number int      `json:"number"`
	Title  string   `json:"title"`
	URL    string   `json:"html_url"`
	User   *account `json:"user"`
	Head   struct {
		Label string `json:"label"` // "owner:branch"
		Ref   string `json:"ref"`
		SHA   string `json:"sha"`
	} `json:"head"`
}

func (p pullREST) pull() Pull {
	return Pull{ID: p.NodeID, Number: p.Number, Title: p.Title, URL: p.URL, Author: p.User.name(), Branch: p.Head.Ref, Head: p.Head.SHA, State: PullOpen}
}

// A MergeWay is how a pull request gets into its branch.
type MergeWay string

// The ways to merge.
const (
	MergeNow       MergeWay = "now"
	MergeWhenReady MergeWay = "when_ready" // GitHub does it when its rules are met
	MergeQueued    MergeWay = "queue"
)

// Merge merges the pull request in one of the ways, if its last commit is still
// head: nobody has seen what was pushed since.
func (c *Connection) Merge(ctx context.Context, id, head string, way MergeWay) error {
	var err error
	switch vars := map[string]any{"id": id, "head": head}; way {
	case MergeQueued:
		err = c.graph(ctx, `mutation($id: ID!, $head: GitObjectID!) {
			enqueuePullRequest(input: {pullRequestId: $id, expectedHeadOid: $head}) { mergeQueueEntry { position } }
		}`, vars, nil)
	case MergeWhenReady, MergeNow:
		if vars["how"], err = c.mergeMethod(ctx, id); err != nil {
			break
		}
		mutation := "mergePullRequest"
		if way == MergeWhenReady {
			mutation = "enablePullRequestAutoMerge"
		}
		err = c.graph(ctx, `mutation($id: ID!, $head: GitObjectID!, $how: PullRequestMergeMethod!) {
			`+mutation+`(input: {pullRequestId: $id, expectedHeadOid: $head, mergeMethod: $how}) { pullRequest { state } }
		}`, vars, nil)
	default:
		return fmt.Errorf("github: no such way to merge: %q", way)
	}
	if err != nil {
		return fmt.Errorf("merge the pull request: %w", err)
	}
	return nil
}

// mergeMethod returns the way in which the person merged last in the repository,
// or the first that the repository allows.
func (c *Connection) mergeMethod(ctx context.Context, id string) (string, error) {
	var answer struct {
		Node struct {
			Repository struct {
				Last   string `json:"viewerDefaultMergeMethod"`
				Squash bool   `json:"squashMergeAllowed"`
				Rebase bool   `json:"rebaseMergeAllowed"`
				Merge  bool   `json:"mergeCommitAllowed"`
			} `json:"repository"`
		} `json:"node"`
	}
	err := c.graph(ctx, `query($id: ID!) { node(id: $id) { ... on PullRequest { repository {
		viewerDefaultMergeMethod squashMergeAllowed rebaseMergeAllowed mergeCommitAllowed
	} } } }`, map[string]any{"id": id}, &answer)
	if err != nil {
		return "", err
	}
	r := answer.Node.Repository
	allowed := map[string]bool{"SQUASH": r.Squash, "REBASE": r.Rebase, "MERGE": r.Merge}
	for _, method := range []string{r.Last, "SQUASH", "REBASE"} {
		if allowed[method] {
			return method, nil
		}
	}
	return "MERGE", nil
}

// A Review is what one person said about a pull request at one time.
type Review struct {
	ID     string
	Author string
	// Known reports that the author may write to the repository. The text of
	// everybody else is not shown to an agent without a person.
	Known    bool
	Changes  bool // asks for changes
	Approves bool
	Text     string
	URL      string
	At       time.Time
	Comments []ReviewComment
}

// A ReviewComment is a comment on a line of the changes.
type ReviewComment struct {
	Thread   string // to answer in
	Resolved bool
	Path     string
	Line     int // 0 for a comment on the file, or on a line that is gone
	Text     string
	URL      string
}

const reviewsQuery = `query($id: ID!) { node(id: $id) { ... on PullRequest {
	reviews(last: 30) { nodes { id state body url submittedAt authorCanPushToRepository author { login } } }
	reviewThreads(last: 100) { nodes { id isResolved path line comments(first: 1) { nodes { body url pullRequestReview { id } } } } }
} } }`

// Reviews returns the reviews of a pull request that were sent, oldest first. A
// review that has neither a text nor a comment and does not decide is left out.
func (c *Connection) Reviews(ctx context.Context, id string) ([]Review, error) {
	var answer struct {
		Node struct {
			Reviews struct {
				Nodes []struct {
					ID          string    `json:"id"`
					State       string    `json:"state"`
					Body        string    `json:"body"`
					URL         string    `json:"url"`
					SubmittedAt time.Time `json:"submittedAt"`
					CanPush     bool      `json:"authorCanPushToRepository"`
					Author      *account  `json:"author"`
				} `json:"nodes"`
			} `json:"reviews"`
			Threads struct {
				Nodes []struct {
					ID       string `json:"id"`
					Resolved bool   `json:"isResolved"`
					Path     string `json:"path"`
					Line     int    `json:"line"`
					Comments struct {
						Nodes []struct {
							Body   string `json:"body"`
							URL    string `json:"url"`
							Review struct {
								ID string `json:"id"`
							} `json:"pullRequestReview"`
						} `json:"nodes"`
					} `json:"comments"`
				} `json:"nodes"`
			} `json:"reviewThreads"`
		} `json:"node"`
	}
	if err := c.graph(ctx, reviewsQuery, map[string]any{"id": id}, &answer); err != nil {
		return nil, fmt.Errorf("read the reviews: %w", err)
	}
	comments := map[string][]ReviewComment{} // by review
	for _, t := range answer.Node.Threads.Nodes {
		for _, first := range t.Comments.Nodes {
			comments[first.Review.ID] = append(comments[first.Review.ID],
				ReviewComment{Thread: t.ID, Resolved: t.Resolved, Path: t.Path, Line: t.Line, Text: first.Body, URL: first.URL})
		}
	}
	var all []Review
	for _, n := range answer.Node.Reviews.Nodes {
		r := Review{
			ID: n.ID, Author: n.Author.name(), Known: n.CanPush, Changes: n.State == "CHANGES_REQUESTED", Approves: n.State == "APPROVED",
			Text: n.Body, URL: n.URL, At: n.SubmittedAt, Comments: comments[n.ID],
		}
		sent := n.State != "PENDING" && n.State != "DISMISSED"
		if sent && (r.Changes || r.Approves || r.Text != "" || len(r.Comments) > 0) {
			all = append(all, r)
		}
	}
	return all, nil
}

// Answer writes a reply into the thread of a comment on a line.
func (c *Connection) Answer(ctx context.Context, thread, text string) error {
	err := c.graph(ctx, `mutation($thread: ID!, $text: String!) {
		addPullRequestReviewThreadReply(input: {pullRequestReviewThreadId: $thread, body: $text}) { comment { url } }
	}`, map[string]any{"thread": thread, "text": text}, nil)
	if err != nil {
		return fmt.Errorf("answer the comment: %w", err)
	}
	return nil
}

// Comment writes below the pull request.
func (c *Connection) Comment(ctx context.Context, repo Repo, number int, text string) error {
	if err := c.rest(ctx, http.MethodPost, repo.path("/issues/%d/comments", number), map[string]string{"body": text}, nil); err != nil {
		return fmt.Errorf("comment on the pull request: %w", err)
	}
	return nil
}
