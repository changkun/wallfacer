// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// A Repo is a repository on GitHub.
type Repo struct {
	Owner string
	Name  string
}

func (r Repo) String() string { return r.Owner + "/" + r.Name }

// Repo returns the repository that a git remote names, given as host/owner/name.
// It is false for one that is not on the GitHub of the connection.
func (c *Connection) Repo(remote string) (Repo, bool) {
	host, rest, _ := strings.Cut(remote, "/")
	owner, name, ok := strings.Cut(rest, "/")
	if !ok || strings.Contains(name, "/") {
		return Repo{}, false
	}
	// Where a firewall blocks the port of SSH, people use this name.
	host = strings.TrimPrefix(host, "ssh.")
	return Repo{Owner: owner, Name: name}, strings.EqualFold(host, c.app().host())
}

// Page returns the address at which a person sees repo.
func (c *Connection) Page(repo Repo) string { return c.app().page(repo) }

// path returns an address below that of the repository in the REST API.
func (r Repo) path(format string, args ...any) string {
	return "/repos/" + url.PathEscape(r.Owner) + "/" + url.PathEscape(r.Name) + fmt.Sprintf(format, args...)
}

// State is what GitHub knows about one branch of a repository, and about what is
// on its way there.
type State struct {
	// Commits are the newest ones of the branch, newest first.
	Commits []Commit
	// Pulls are the open pull requests into the branch, the last changed first,
	// followed by those that were asked for and are open no more.
	Pulls []Pull
	// PullsTotal is how many are open. Pulls has at most 50 of them.
	PullsTotal  int
	Rules       Rules
	Deployments []Deployment
	// Release is the page of the tag that was asked for, or nil.
	Release *Release
	// Missing names the parts that GitHub did not give, such as "deployments",
	// because the app has no permission for them.
	Missing []string
	// Login is who asked.
	Login string
}

// A Commit is one commit with its checks.
type Commit struct {
	Hash   string
	Checks Checks
}

// Rules are what a repository asks of work that goes into the branch.
type Rules struct {
	// Pull reports that the branch takes pull requests only.
	Pull bool
	// Queue reports that it has a merge queue.
	Queue bool
	// Auto reports that a pull request can be merged by GitHub when it is ready.
	Auto bool
}

// A Deployment is a commit that runs somewhere, or was meant to.
type Deployment struct {
	Commit      string
	Environment string
	// Waits reports that somebody has to approve it on GitHub.
	Waits  bool
	Active bool
	Failed bool
	URL    string // the log, or the page of the environment
	At     time.Time
}

// A Release is the page of a release on GitHub.
type Release struct {
	URL   string
	Draft bool
}

const stateQuery = `query($owner: String!, $name: String!, $branch: String!, $ref: String!, $tag: String!, $ofTag: Boolean!, $asked: [ID!]!) {
	viewer { login }
	repository(owner: $owner, name: $name) {
		autoMergeAllowed
		mergeQueue(branch: $branch) { id }
		ref(qualifiedName: $ref) {
			` + branchRules + `
			target { ... on Commit { history(first: 20) { nodes { oid ` + rollupFields + ` } } } }
		}
		pullRequests(baseRefName: $branch, states: OPEN, first: 50, orderBy: {field: UPDATED_AT, direction: DESC}) {
			totalCount
			nodes { ...pull }
		}
		deployments(first: 20, orderBy: {field: CREATED_AT, direction: DESC}) {
			nodes { commitOid environment latestEnvironment state createdAt latestStatus { environmentUrl logUrl } }
		}
		release(tagName: $tag) @include(if: $ofTag) { url isDraft }
	}
	asked: nodes(ids: $asked) { ...pull ...asked }
}
` + pullFields + "\n" + askedFields

type stateAnswer struct {
	Viewer struct {
		Login string `json:"login"`
	} `json:"viewer"`
	Repository *struct {
		AutoMergeAllowed bool        `json:"autoMergeAllowed"`
		MergeQueue       *struct{}   `json:"mergeQueue"`
		Ref              *branchNode `json:"ref"`
		PullRequests     struct {
			Total int        `json:"totalCount"`
			Nodes []pullNode `json:"nodes"`
		} `json:"pullRequests"`
		Deployments struct {
			Nodes []deploymentNode `json:"nodes"`
		} `json:"deployments"`
		Release *struct {
			URL   string `json:"url"`
			Draft bool   `json:"isDraft"`
		} `json:"release"`
	} `json:"repository"`
	Asked []*pullNode `json:"asked"`
}

type branchNode struct {
	UpdateRule *struct {
		Reviews *int `json:"requiredApprovingReviewCount"`
	} `json:"refUpdateRule"`
	Rules struct {
		Nodes []struct {
			Type       string `json:"type"`
			Parameters struct {
				Reviews int `json:"requiredApprovingReviewCount"`
			} `json:"parameters"`
		} `json:"nodes"`
	} `json:"rules"`
	Target struct {
		History struct {
			Nodes []struct {
				Hash   string  `json:"oid"`
				Rollup *rollup `json:"statusCheckRollup"`
			} `json:"nodes"`
		} `json:"history"`
	} `json:"target"`
}

// takesPullsOnly reports whether a branch protection or a ruleset asks for a
// pull request. A protection says so by a number of reviews, which can be 0.
func (b *branchNode) takesPullsOnly() bool {
	if b.UpdateRule != nil && b.UpdateRule.Reviews != nil {
		return true
	}
	for _, rule := range b.Rules.Nodes {
		if rule.Type == "PULL_REQUEST" || rule.Type == "MERGE_QUEUE" {
			return true
		}
	}
	return false
}

// approvals returns how many people have to approve a pull request.
func (b *branchNode) approvals() int {
	n := 0
	if b.UpdateRule != nil && b.UpdateRule.Reviews != nil {
		n = *b.UpdateRule.Reviews
	}
	for _, rule := range b.Rules.Nodes {
		n = max(n, rule.Parameters.Reviews)
	}
	return n
}

type deploymentNode struct {
	Commit      string    `json:"commitOid"`
	Environment string    `json:"environment"`
	Latest      string    `json:"latestEnvironment"`
	State       string    `json:"state"`
	CreatedAt   time.Time `json:"createdAt"`
	Status      *struct {
		EnvironmentURL string `json:"environmentUrl"`
		LogURL         string `json:"logUrl"`
	} `json:"latestStatus"`
}

func (n deploymentNode) deployment() Deployment {
	d := Deployment{
		Commit: n.Commit, Environment: cmp.Or(n.Latest, n.Environment), At: n.CreatedAt,
		Active: n.State == "ACTIVE" || n.State == "SUCCESS",
		Waits:  n.State == "WAITING",
		Failed: n.State == "FAILURE" || n.State == "ERROR",
	}
	if n.Status != nil {
		if d.URL = n.Status.LogURL; d.Active {
			d.URL = cmp.Or(n.Status.EnvironmentURL, n.Status.LogURL)
		}
	}
	return d
}

// State asks for everything at once, so that a page needs one request however
// much is going on. tag is the newest release, or empty. asked are the IDs of
// pull requests that are wanted also when they are open no more.
func (c *Connection) State(ctx context.Context, repo Repo, branch, tag string, asked []string) (State, error) {
	var answer stateAnswer
	err := c.graph(ctx, stateQuery, map[string]any{
		"owner": repo.Owner, "name": repo.Name, "branch": branch, "ref": "refs/heads/" + branch,
		"tag": tag, "ofTag": tag != "", "asked": append([]string{}, asked...),
	}, &answer)
	r := answer.Repository
	if r == nil {
		if err == nil {
			err = ErrNotFound
		}
		return State{}, fmt.Errorf("read the state of %s: %w", repo, err)
	}
	s := State{Login: answer.Viewer.Login, PullsTotal: r.PullRequests.Total}
	if err != nil {
		partial, ok := errors.AsType[*Partial](err)
		if !ok {
			return State{}, fmt.Errorf("read the state of %s: %w", repo, err)
		}
		s.Missing = partial.missing()
	}
	s.Rules = Rules{Queue: r.MergeQueue != nil, Auto: r.AutoMergeAllowed}
	if r.Ref != nil {
		s.Rules.Pull = r.Ref.takesPullsOnly() || s.Rules.Queue
		for _, n := range r.Ref.Target.History.Nodes {
			s.Commits = append(s.Commits, Commit{Hash: n.Hash, Checks: n.Rollup.checks()})
		}
	}
	for _, n := range r.PullRequests.Nodes {
		s.Pulls = append(s.Pulls, n.pull(s.Login))
	}
	for _, n := range answer.Asked {
		if n == nil || n.ID == "" {
			continue
		}
		asked := n.pull(s.Login)
		if i := slices.IndexFunc(s.Pulls, func(p Pull) bool { return p.ID == n.ID }); i >= 0 {
			s.Pulls[i].Reviews = asked.Reviews
		} else {
			s.Pulls = append(s.Pulls, asked)
		}
	}
	for _, n := range r.Deployments.Nodes {
		s.Deployments = append(s.Deployments, n.deployment())
	}
	if r.Release != nil {
		s.Release = &Release{URL: r.Release.URL, Draft: r.Release.Draft}
	}
	return s, nil
}

// missing names the parts of the repository that were not given.
func (p *Partial) missing() []string {
	var parts []string
	for _, f := range p.fails {
		if len(f.Path) > 1 && f.Path[0] == "repository" {
			if part, ok := f.Path[1].(string); ok && !slices.Contains(parts, part) {
				parts = append(parts, part)
			}
		}
	}
	return parts
}

// A Run is one run of a workflow in Actions.
//
//ts:export WorkflowRun
type Run struct {
	Name  string     `json:"name"`
	State CheckState `json:"state"`
	URL   string     `json:"url"`
	At    time.Time  `json:"at"`
}

// RunsOf returns what the push of tag started.
func (c *Connection) RunsOf(ctx context.Context, repo Repo, tag string) ([]Run, error) {
	var answer struct {
		Runs []struct {
			Name       string    `json:"name"`
			Status     string    `json:"status"`
			Conclusion string    `json:"conclusion"`
			URL        string    `json:"html_url"`
			CreatedAt  time.Time `json:"created_at"`
		} `json:"workflow_runs"`
	}
	// For the push of a tag, GitHub has the name of the tag in place of a branch.
	if err := c.rest(ctx, http.MethodGet, repo.path("/actions/runs?event=push&per_page=50&branch=%s", url.QueryEscape(tag)), nil, &answer); err != nil {
		return nil, fmt.Errorf("read what the tag %s started: %w", tag, err)
	}
	var runs []Run
	for _, r := range answer.Runs {
		run := Run{Name: r.Name, State: CheckRunning, URL: r.URL, At: r.CreatedAt}
		if r.Status == "completed" {
			run.State = checkState(strings.ToUpper(r.Conclusion))
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// HasBranch reports whether the repository has the branch.
func (c *Connection) HasBranch(ctx context.Context, repo Repo, branch string) (bool, error) {
	err := c.rest(ctx, http.MethodGet, repo.path("/branches/%s", url.PathEscape(branch)), nil, nil)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
