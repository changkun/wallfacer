// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// The write surface (spec: github-integration component 4): create a pull
// request and post conversation comments, via the GitHub API using the brokered
// token. PR merge/close stay out of scope.

// CreatePullParams is the input for opening a pull request.
type CreatePullParams struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Head  string `json:"head"` // source branch
	Base  string `json:"base"` // target branch
	Draft bool   `json:"draft"`
}

// CreatePull opens a pull request on owner/repo. If a PR already exists for the
// head branch, GitHub rejects the create with 422; CreatePull detects this and
// returns the existing open PR instead of an error (idempotent "create or
// return"), so the caller can surface "View PR".
func CreatePull(ctx context.Context, c *Client, token *Token, owner, repo string, p CreatePullParams) (*PullRequest, error) {
	body, err := json.Marshal(map[string]any{
		"title": p.Title,
		"body":  p.Body,
		"head":  p.Head,
		"base":  p.Base,
		"draft": p.Draft,
	}, jsonopt.Write)
	if err != nil {
		return nil, fmt.Errorf("github: encode pull: %w", err)
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls", url.PathEscape(owner), url.PathEscape(repo))
	data, err := c.Do(ctx, token, http.MethodPost, path, bytes.NewReader(body))
	if err != nil {
		if errors.Is(err, ErrRefused) {
			if existing, lookupErr := PullForBranch(ctx, c, token, owner, repo, p.Head); lookupErr == nil && existing != nil {
				return existing, nil
			}
		}
		return nil, fmt.Errorf("github: create pull: %w", err)
	}
	var pr prPayload
	if err := json.Unmarshal(data, &pr, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("github: decode created pull: %w", err)
	}
	out := pr.toPullRequest()
	return &out, nil
}

// PullForBranch returns the open pull request of the branch head in owner/repo,
// or (nil, nil) if it has none. head is a branch of the repository itself, or
// "user:branch" for one in a fork, as GitHub names it when a pull is created.
func PullForBranch(ctx context.Context, c *Client, token *Token, owner, repo, head string) (*PullRequest, error) {
	headOwner, branch, inFork := strings.Cut(head, ":")
	if !inFork {
		headOwner, branch = owner, head
	}
	path := fmt.Sprintf("/repos/%s/%s/pulls?state=open&head=%s&per_page=10",
		url.PathEscape(owner), url.PathEscape(repo), url.QueryEscape(headOwner+":"+branch))
	data, err := c.Do(ctx, token, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var raw []prPayload
	if err := json.Unmarshal(data, &raw, jsonopt.Read); err != nil {
		return nil, err
	}
	// GitHub lists every open pull request when it does not understand the
	// filter, so what it returns is compared. A label is "user:branch".
	for _, p := range raw {
		gotOwner, gotBranch, _ := strings.Cut(p.Head.Label, ":")
		if gotBranch == branch && strings.EqualFold(gotOwner, headOwner) {
			out := p.toPullRequest()
			return &out, nil
		}
	}
	return nil, nil
}

// HasBranch reports whether owner/repo, which the token must be able to read,
// has the branch.
func HasBranch(ctx context.Context, c *Client, token *Token, owner, repo, branch string) (bool, error) {
	path := fmt.Sprintf("/repos/%s/%s/branches/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(branch))
	_, err := c.Do(ctx, token, http.MethodGet, path, nil)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// How much of a repository's list of open pull requests is read.
const (
	maxPullPages = 10
	pullsPerPage = 100 // the most that GitHub allows
)

// PullsForBranches returns the open pull requests of the given branches of
// owner/repo, by branch. It reads the repository's list, the last changed first,
// until each branch has its pull request, and so asks GitHub once however many
// branches there are.
func PullsForBranches(ctx context.Context, c *Client, token *Token, owner, repo string, branches []string) (map[string]PullRequest, error) {
	found := map[string]PullRequest{}
	for page := 1; page <= maxPullPages && len(found) < len(branches); page++ {
		body, err := c.Do(ctx, token, http.MethodGet, fmt.Sprintf(
			"/repos/%s/%s/pulls?state=open&sort=updated&direction=desc&per_page=%d&page=%d",
			url.PathEscape(owner), url.PathEscape(repo), pullsPerPage, page), nil)
		if err != nil {
			return nil, err
		}
		var raw []prPayload
		if err := json.Unmarshal(body, &raw, jsonopt.Read); err != nil {
			return nil, err
		}
		for _, p := range raw {
			gotOwner, branch, _ := strings.Cut(p.Head.Label, ":")
			if _, known := found[branch]; !known && strings.EqualFold(gotOwner, owner) && slices.Contains(branches, branch) {
				found[branch] = p.toPullRequest()
			}
		}
		if len(raw) < pullsPerPage {
			break
		}
	}
	return found, nil
}

// CreateComment posts a conversation comment to a PR or issue (both share the
// issues/{number}/comments endpoint) and returns the created comment.
func CreateComment(ctx context.Context, c *Client, token *Token, owner, repo string, number int, commentBody string) (*Comment, error) {
	body, err := json.Marshal(map[string]string{"body": commentBody}, jsonopt.Write)
	if err != nil {
		return nil, fmt.Errorf("github: encode comment: %w", err)
	}
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/comments",
		url.PathEscape(owner), url.PathEscape(repo), number)
	data, err := c.Do(ctx, token, http.MethodPost, path, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("github: create comment: %w", err)
	}
	var cm commentPayload
	if err := json.Unmarshal(data, &cm, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("github: decode comment: %w", err)
	}
	return &Comment{
		Author:    cm.User.Login,
		Body:      cm.Body,
		CreatedAt: parseGitHubTime(cm.CreatedAt),
		HTMLURL:   cm.HTMLURL,
	}, nil
}
