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

	"latere.ai/x/wallfacer/internal/issues"
)

type named struct {
	Name string `json:"name"`
}

const labelsQuery = `query($owner: String!, $name: String!, $label: String!) {
	repository(owner: $owner, name: $name) { labels(first: 100, query: $label) { nodes { name } } }
}`

// HasLabel reports whether one of the repositories has a label of this name. When none has, one
// that could not be read is an error.
func (t Tracker) HasLabel(ctx context.Context, label string, repositories ...string) (bool, error) {
	var unread error
	for _, source := range repositories {
		has, err := t.hasLabel(ctx, label, source)
		if has {
			return true, nil
		}
		unread = cmp.Or(unread, err)
	}
	return false, unread
}

// hasLabel compares the names itself: GitHub looks for a label also in the middle of the names,
// and in what is said about the labels.
func (t Tracker) hasLabel(ctx context.Context, label, source string) (bool, error) {
	var answer struct {
		Repository *struct {
			Labels struct {
				Nodes []named `json:"nodes"`
			} `json:"labels"`
		} `json:"repository"`
	}
	repo, err := repoOf(source)
	if err == nil {
		err = t.graph(ctx, labelsQuery, map[string]any{"owner": repo.Owner, "name": repo.Name, "label": label}, &answer)
	}
	if err == nil && answer.Repository == nil {
		err = ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("read the labels of %s: %w", source, asTracker(err))
	}
	return slices.ContainsFunc(answer.Repository.Labels.Nodes, func(l named) bool { return strings.EqualFold(l.Name, label) }), nil
}

// Labelled returns the open issues of a repository that have a label, like Open.
func (t Tracker) Labelled(ctx context.Context, source, label string) ([]issues.Issue, error) {
	return t.list(ctx, source, map[string]any{"labels": []string{label}})
}

// ReadLabelled returns what is written in an issue, with who has set a label on it. That is the
// author when a template has: GitHub takes it from whoever writes the issue. A program decides
// nothing, because it can have done so for everybody who wrote to it.
func (t Tracker) ReadLabelled(ctx context.Context, ref issues.Ref, label string) (issues.Asked, error) {
	repo, n, err := t.node(ctx, ref)
	if err != nil {
		return issues.Asked{}, err
	}
	asked := issues.Asked{Text: n.text(ref), ChangedAt: n.changedByOutsider()}
	for _, e := range slices.Backward(n.Timeline.Nodes) {
		if e.Kind != "LabeledEvent" || !strings.EqualFold(e.Label.Name, label) {
			continue
		}
		asked.At = e.CreatedAt
		if e.Actor != nil && e.Actor.Kind == "User" {
			asked.Decides, err = t.mayWrite(ctx, repo, e.Actor.Login)
		}
		break
	}
	if err != nil {
		return issues.Asked{}, fmt.Errorf("read who has set the label on %s: %w", ref, asTracker(err))
	}
	return asked, nil
}

// mayWrite reports whether somebody may write to a repository. GitHub answers with the nearest
// of a few permissions, so whoever may maintain it is among them, and whoever may only set
// labels is not. It tells nobody who may not write there themselves.
func (t Tracker) mayWrite(ctx context.Context, repo Repo, login string) (bool, error) {
	var answer struct {
		Permission string `json:"permission"`
	}
	err := t.rest(ctx, http.MethodGet, repo.path("/collaborators/%s/permission", url.PathEscape(login)), nil, &answer)
	if errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return answer.Permission == "admin" || answer.Permission == "write", err
}
