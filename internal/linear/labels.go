// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package linear

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/issues"
)

const (
	labelsQuery = `query($label: String!) { issueLabels(first: 250, filter: {name: {eqIgnoreCase: $label}}) { nodes { team { key } } } }`

	// Linear says which changes are in a page only by an order that can change, so there has to
	// be room for all of them.
	historyQuery = `query($id: String!) {
	issue(id: $id) {
		createdAt creator { displayName app } botActor { name }
		externalUserCreator { displayName } asksExternalUserRequester { displayName }
		history(first: 250) {
			pageInfo { hasNextPage }
			nodes { createdAt updatedAt actor { displayName app } botActor { name } addedLabels { name } updatedDescription toTitle }
		}
	}
}`
)

// HasLabel reports whether one of the teams, or the whole workspace of Linear, has a label of
// this name.
func (c *Connection) HasLabel(ctx context.Context, label string, teams ...string) (bool, error) {
	type found struct {
		Team *Team `json:"team"` // nil for a label of the workspace
	}
	var answer struct {
		Labels struct {
			Nodes []found `json:"nodes"`
		} `json:"issueLabels"`
	}
	if err := c.ask(ctx, labelsQuery, map[string]any{"label": label}, &answer); err != nil {
		return false, fmt.Errorf("read the labels: %w", err)
	}
	return slices.ContainsFunc(answer.Labels.Nodes, func(l found) bool { return l.Team == nil || slices.Contains(teams, l.Team.Key) }), nil
}

// Labelled returns the open issues of a team that have a label, like Open.
func (c *Connection) Labelled(ctx context.Context, team, label string) ([]issues.Issue, error) {
	return c.list(ctx, team, map[string]any{"labels": map[string]any{"some": map[string]any{"name": map[string]any{"eqIgnoreCase": label}}}})
}

// actor is who has changed an issue. An integration can do so for somebody outside, whose name
// it then has, so it decides nothing. A program can have an account like a person.
type actor struct {
	Person *struct {
		App bool `json:"app"`
	} `json:"actor"`
	Bot *struct{} `json:"botActor"`
}

func (a actor) isPerson() bool { return a.Person != nil && !a.Person.App && a.Bot == nil }

type change struct {
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"` // later when Linear has put several changes of a text together
	actor
	Added       []struct{ Name string } `json:"addedLabels"`
	Description bool                    `json:"updatedDescription"`
	Title       string                  `json:"toTitle"`
}

// sets reports whether the change has given the issue a label.
func (c change) sets(label string) bool {
	return slices.ContainsFunc(c.Added, func(l struct{ Name string }) bool { return strings.EqualFold(l.Name, label) })
}

// ReadLabelled returns what is written in an issue, with who has set a label on it. Everybody in
// a workspace of Linear may decide what is done there. Whoever writes through an integration, for
// example an issue on GitHub that Linear keeps in step, is not in it.
func (c *Connection) ReadLabelled(ctx context.Context, ref issues.Ref, label string) (issues.Asked, error) {
	text, err := c.Read(ctx, ref)
	if err != nil {
		return issues.Asked{}, err
	}
	var answer struct {
		Issue *struct {
			CreatedAt time.Time `json:"createdAt"`
			Creator   *struct {
				App bool `json:"app"`
			} `json:"creator"`
			Bot       *struct{} `json:"botActor"`
			External  *struct{} `json:"externalUserCreator"`
			Requester *struct{} `json:"asksExternalUserRequester"`
			History   struct {
				Page struct {
					More bool `json:"hasNextPage"`
				} `json:"pageInfo"`
				Nodes []change `json:"nodes"`
			} `json:"history"`
		} `json:"issue"`
	}
	err = c.ask(ctx, historyQuery, map[string]any{"id": ref.ID}, &answer)
	if err = orNotFound(err); err == nil && answer.Issue == nil {
		err = issues.ErrNotFound
	}
	if err != nil {
		return issues.Asked{}, fmt.Errorf("read who has set the label on %s: %w", ref, err)
	}
	n := answer.Issue
	// Nothing in the history says so when the issue had the label from the beginning.
	asked := issues.Asked{Text: text, At: n.CreatedAt}
	asked.Decides = n.Creator != nil && !n.Creator.App && n.Bot == nil && n.External == nil && n.Requester == nil
	for _, change := range n.History.Nodes {
		if change.sets(label) && !change.CreatedAt.Before(asked.At) {
			asked.At, asked.Decides = change.CreatedAt, change.isPerson()
		}
		if (change.Description || change.Title != "") && !change.isPerson() && change.UpdatedAt.After(asked.ChangedAt) {
			asked.ChangedAt = change.UpdatedAt
		}
	}
	asked.Decides = asked.Decides && !n.History.Page.More
	return asked, nil
}
