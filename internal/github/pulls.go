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
	Merged string // the commit it was merged as; empty before

	Checks Checks
	Review ReviewState
	// AskedBy names who asks for changes.
	AskedBy []string
	// WaitsForMe reports that a review of the connected person is wanted.
	WaitsForMe bool
	Conflict   bool // it does not fit onto the branch any more
	Behind     bool // the branch wants its newest commit in it first
	Ready      bool // it can be merged now
	Auto       bool // GitHub merges it when it is ready
	Queue      *Place
	UpdatedAt  time.Time
	// Reviews are the newest reviews that say something about the code, oldest
	// first. They are only known of a pull request that was asked for.
	Reviews []ReviewMark
	// Comments is how many were written below it, on no line. They are only counted
	// for a pull request that was asked for.
	Comments int
}

// A ReviewMark names a review without what it says.
type ReviewMark struct {
	ID string
	// Known reports that its author may write to the repository.
	Known bool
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

// askedFields are what is only read of the pull requests of tasks: 50 others with
// their reviews would make the query cost four times as much.
const askedFields = `fragment asked on PullRequest {
	reviews(last: 20) { nodes { id state body authorCanPushToRepository comments(first: 1) { nodes { replyTo { id } } } } }
	comments { totalCount }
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
	Rollup   *rollup      `json:"statusCheckRollup"`
	Said     *reviewMarks `json:"reviews"`
	Comments struct {
		Total int `json:"totalCount"`
	} `json:"comments"`
}

type reviewMarks struct {
	Nodes []struct {
		ID       string `json:"id"`
		State    string `json:"state"`
		Body     string `json:"body"`
		CanPush  bool   `json:"authorCanPushToRepository"`
		Comments struct {
			Nodes []struct {
				ReplyTo *struct{} `json:"replyTo"`
			} `json:"nodes"`
		} `json:"comments"`
	} `json:"nodes"`
}

// marks returns the reviews that have to be answered with a change. GitHub also
// makes a review of each reply in a thread, which only goes on talking.
func (r *reviewMarks) marks() []ReviewMark {
	var marks []ReviewMark
	for _, n := range r.Nodes {
		comments := len(n.Comments.Nodes) > 0 && n.Comments.Nodes[0].ReplyTo == nil
		if wants(n.State, n.Body, comments) {
			marks = append(marks, ReviewMark{ID: n.ID, Known: n.CanPush})
		}
	}
	return marks
}

// wants reports whether a review says something about the code. An approval with
// a friendly word does not.
func wants(state, body string, comments bool) bool {
	switch state {
	case "CHANGES_REQUESTED":
		return true
	case "APPROVED":
		return comments
	case "COMMENTED":
		return comments || strings.TrimSpace(body) != ""
	}
	return false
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
		Checks: n.Rollup.checks(), Conflict: n.Mergeable == "CONFLICTING", Behind: n.MergeState == "BEHIND", Auto: n.Auto != nil, UpdatedAt: n.UpdatedAt,
		// Unstable is a failed check that the repository does not require.
		Ready: n.MergeState == "CLEAN" || n.MergeState == "HAS_HOOKS" || n.MergeState == "UNSTABLE",
	}
	if p.State == PullMerged {
		p.Merged = p.Head // when somebody has pushed its commits onto the branch, there is no other
		if n.MergedAs != nil {
			p.Merged = n.MergedAs.Oid
		}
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
	if n.Said != nil {
		p.Reviews = n.Said.marks()
	}
	p.Comments = n.Comments.Total
	for _, r := range n.Requests.Nodes {
		p.WaitsForMe = p.WaitsForMe || r.Reviewer != nil && r.Reviewer.Login == me
	}
	return p
}

// A Proposal is a pull request that is to be opened.
type Proposal struct {
	Branch string // was pushed already
	Onto   string
	Title  string
	Text   string
	Draft  bool
}

// Propose opens a pull request, or returns the one that is open for the branch
// already.
func (c *Connection) Propose(ctx context.Context, repo Repo, p Proposal) (Pull, error) {
	var made pullREST
	err := c.rest(ctx, http.MethodPost, repo.path("/pulls"), map[string]any{
		"title": p.Title, "body": p.Text, "head": p.Branch, "base": p.Onto, "draft": p.Draft,
	}, &made)
	if err == nil {
		return made.pull(), nil
	}
	if errors.Is(err, ErrRefused) {
		open, findErr := c.PullOf(ctx, repo, p.Branch)
		if findErr == nil && open != nil {
			return *open, nil
		}
	}
	return Pull{}, fmt.Errorf("open a pull request for %s: %w", p.Branch, err)
}

// PullOf returns the open pull request of a branch, or nil when it has none. The
// branch is one of the repository, or "owner:branch" for one of a fork.
func (c *Connection) PullOf(ctx context.Context, repo Repo, branch string) (*Pull, error) {
	head := branch
	if !strings.Contains(branch, ":") {
		head = repo.Owner + ":" + branch
	}
	var found []pullREST
	if err := c.rest(ctx, http.MethodGet, repo.path("/pulls?state=open&per_page=10&head=%s", url.QueryEscape(head)), nil, &found); err != nil {
		return nil, err
	}
	// GitHub lists every open pull request when it does not understand the
	// filter, so what it returns is compared.
	_, name, _ := strings.Cut(head, ":")
	for _, f := range found {
		if strings.EqualFold(f.Head.Label, head) && strings.HasSuffix(f.Head.Label, ":"+name) {
			return new(f.pull()), nil
		}
	}
	return nil, nil
}

// Pull returns what became of a pull request, without its checks and reviews.
func (c *Connection) Pull(ctx context.Context, id string) (Pull, error) {
	var answer struct {
		Node *pullNode `json:"node"`
	}
	err := c.graph(ctx, `query($id: ID!) { node(id: $id) { ... on PullRequest {
		id number title url headRefName headRefOid state mergeCommit { oid }
	} } }`, map[string]any{"id": id}, &answer)
	if err == nil && (answer.Node == nil || answer.Node.ID == "") {
		err = ErrNotFound
	}
	if err != nil {
		return Pull{}, fmt.Errorf("read the pull request: %w", err)
	}
	return answer.Node.pull(""), nil
}

// Ref returns the name under which git can fetch the last commit of a pull
// request, also after its branch was deleted.
func (p Pull) Ref() string { return fmt.Sprintf("refs/pull/%d/head", p.Number) }

// pullREST is a pull request as the REST API has it. It has fewer facts, and the
// next question about the state has the rest.
type pullREST struct {
	NodeID string   `json:"node_id"`
	Number int      `json:"number"`
	Title  string   `json:"title"`
	URL    string   `json:"html_url"`
	Draft  bool     `json:"draft"`
	User   *account `json:"user"`
	Head   struct {
		Label string `json:"label"` // "owner:branch"
		Ref   string `json:"ref"`
		SHA   string `json:"sha"`
	} `json:"head"`
}

func (p pullREST) pull() Pull {
	return Pull{ID: p.NodeID, Number: p.Number, Title: p.Title, URL: p.URL, Draft: p.Draft, Author: p.User.name(), Branch: p.Head.Ref, Head: p.Head.SHA, State: PullOpen}
}

// A MergeWay is how a pull request gets into its branch.
//
//ts:export MergeWay
type MergeWay string

// The ways to merge.
const (
	MergeNow       MergeWay = "now"
	MergeWhenReady MergeWay = "when_ready" // GitHub does it when its rules are met
	MergeQueued    MergeWay = "queue"
)

// WayToMerge returns what a press on "Merge" does to p by the rules of its branch,
// or "" when p is on its way already or cannot be merged as it is.
func (r Rules) WayToMerge(p Pull) MergeWay {
	switch {
	case p.State != PullOpen, p.Draft, p.Conflict, p.Queue != nil, p.Auto:
		return ""
	case p.Ready && !r.Queue:
		return MergeNow
	case r.Auto && !p.Ready:
		return MergeWhenReady
	case r.Queue:
		return MergeQueued
	}
	return ""
}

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
//
//ts:export PullReview
type Review struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	// Known reports that the author may write to the repository. The text of
	// everybody else is not shown to an agent without a person.
	Known    bool            `json:"known"`
	Changes  bool            `json:"changes"` // asks for changes
	Approves bool            `json:"approves"`
	Text     string          `json:"text"`
	URL      string          `json:"url"`
	At       time.Time       `json:"at"`
	Comments []ReviewComment `json:"comments"`
}

// A ReviewComment is a comment on a line of the changes.
//
//ts:export
type ReviewComment struct {
	Thread   string `json:"thread"` // to answer in
	Resolved bool   `json:"resolved"`
	Path     string `json:"path"`
	Line     int    `json:"line"`    // 0 for a comment on the file, or on a line that is gone
	Removed  bool   `json:"removed"` // the line is one that the changes take out
	// Code is what the line said when the comment was written.
	Code string `json:"code"`
	Text string `json:"text"`
	URL  string `json:"url"`
	// Replies are what was answered, by anybody, oldest first.
	Replies []PullComment `json:"replies"`
}

// A PullComment is what one person wrote: a reply to a comment on a line, or a comment below the
// pull request.
//
//ts:export
type PullComment struct {
	Author string    `json:"author"`
	Text   string    `json:"text"`
	URL    string    `json:"url"`
	At     time.Time `json:"at"`
}

// A Discussion is all that was written about a pull request.
type Discussion struct {
	// Reviews are those that were sent, oldest first. One that was dismissed decides nothing any
	// more, and its words stay. One that has neither a text nor a comment and does not decide is
	// left out.
	Reviews []Review
	// Comments are below the pull request and on no line, oldest first.
	Comments []PullComment
}

const discussionQuery = `query($id: ID!) { node(id: $id) { ... on PullRequest {
	reviews(last: 30) { nodes { id state body url submittedAt authorCanPushToRepository author { login } } }
	reviewThreads(last: 100) { nodes { id isResolved path line diffSide comments(first: 50) { nodes {
		body url createdAt author { login } diffHunk pullRequestReview { id state }
	} } } }
	comments(last: 50) { nodes { body url createdAt isMinimized author { login } } }
} } }`

// commentNode is a comment as GitHub has it, on a line or below the pull request.
type commentNode struct {
	Body   string    `json:"body"`
	URL    string    `json:"url"`
	At     time.Time `json:"createdAt"`
	Author *account  `json:"author"`
	// Hidden is for one that somebody has hidden, as spam or as outdated.
	Hidden bool `json:"isMinimized"`
	// Hunk is the part of the changes that ends with the line.
	Hunk   string `json:"diffHunk"`
	Review struct {
		ID    string `json:"id"`
		State string `json:"state"`
	} `json:"pullRequestReview"`
}

func (n commentNode) comment() PullComment {
	return PullComment{Author: n.Author.name(), Text: n.Body, URL: n.URL, At: n.At}
}

// code returns the line that the comment is on, without the sign before it.
func (n commentNode) code() string {
	last := n.Hunk[strings.LastIndexByte(n.Hunk, '\n')+1:]
	if last == "" || strings.HasPrefix(last, "@@") {
		return ""
	}
	return last[1:]
}

// Reviews returns the reviews of the [Discussion] of a pull request.
func (c *Connection) Reviews(ctx context.Context, id string) ([]Review, error) {
	d, err := c.Discussion(ctx, id)
	return d.Reviews, err
}

// Discussion returns what was written about a pull request.
func (c *Connection) Discussion(ctx context.Context, id string) (Discussion, error) {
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
					Side     string `json:"diffSide"`
					Comments struct {
						Nodes []commentNode `json:"nodes"`
					} `json:"comments"`
				} `json:"nodes"`
			} `json:"reviewThreads"`
			Comments struct {
				Nodes []commentNode `json:"nodes"`
			} `json:"comments"`
		} `json:"node"`
	}
	if err := c.graph(ctx, discussionQuery, map[string]any{"id": id}, &answer); err != nil {
		return Discussion{}, fmt.Errorf("read the reviews: %w", err)
	}
	comments := map[string][]ReviewComment{} // by review
	for _, t := range answer.Node.Threads.Nodes {
		if len(t.Comments.Nodes) == 0 {
			continue
		}
		first := t.Comments.Nodes[0]
		said := ReviewComment{
			Thread: t.ID, Resolved: t.Resolved, Path: t.Path, Line: t.Line, Removed: t.Side == "LEFT", Code: first.code(),
			Text: first.Body, URL: first.URL, Replies: []PullComment{},
		}
		for _, n := range t.Comments.Nodes[1:] {
			// One that the person has begun on GitHub is not sent yet.
			if n.Review.State != "PENDING" {
				said.Replies = append(said.Replies, n.comment())
			}
		}
		comments[first.Review.ID] = append(comments[first.Review.ID], said)
	}
	all := Discussion{Reviews: []Review{}, Comments: []PullComment{}}
	for _, n := range answer.Node.Comments.Nodes {
		if !n.Hidden {
			all.Comments = append(all.Comments, n.comment())
		}
	}
	for _, n := range answer.Node.Reviews.Nodes {
		r := Review{
			ID: n.ID, Author: n.Author.name(), Known: n.CanPush, Changes: n.State == "CHANGES_REQUESTED", Approves: n.State == "APPROVED",
			Text: n.Body, URL: n.URL, At: n.SubmittedAt, Comments: append([]ReviewComment{}, comments[n.ID]...),
		}
		if n.State != "PENDING" && (r.Changes || r.Approves || r.Text != "" || len(r.Comments) > 0) {
			all.Reviews = append(all.Reviews, r)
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

// Comment writes below a pull request, or an issue, and returns the address of
// what it wrote.
func (c *Connection) Comment(ctx context.Context, repo Repo, number int, text string) (address string, err error) {
	var made struct {
		URL string `json:"html_url"`
	}
	if err := c.rest(ctx, http.MethodPost, repo.path("/issues/%d/comments", number), map[string]string{"body": text}, &made); err != nil {
		return "", fmt.Errorf("comment on %s#%d: %w", repo, number, err)
	}
	return made.URL, nil
}
