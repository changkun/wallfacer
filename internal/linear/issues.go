// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package linear

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/issues"
)

var _ interface {
	issues.Tracker
	issues.Closer
} = (*Connection)(nil)

// A Team is where issues are listed.
//
//ts:export LinearTeam
type Team struct {
	Key  string `json:"key"` // how the names of its issues begin, such as ENG
	Name string `json:"name"`
}

// Teams returns the teams that the person is in, by their names.
func (c *Connection) Teams(ctx context.Context) ([]Team, error) {
	var answer struct {
		Viewer struct {
			Teams struct {
				Nodes []Team `json:"nodes"`
			} `json:"teams"`
		} `json:"viewer"`
	}
	if err := c.ask(ctx, `query { viewer { teams(first: 250) { nodes { key name } } } }`, nil, &answer); err != nil {
		return nil, fmt.Errorf("read the teams: %w", err)
	}
	teams := answer.Viewer.Teams.Nodes
	slices.SortFunc(teams, func(a, b Team) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Key, b.Key)) })
	return teams, nil
}

// A team is asked for beside its issues, because a team that is not there has none and that
// is no error to Linear.
const openQuery = `query($team: String!, $filter: IssueFilter!) {
	teams(filter: {key: {eq: $team}}) { nodes { key } }
	issues(first: 100, orderBy: updatedAt, filter: $filter) {
		nodes {
			identifier previousIdentifiers title url updatedAt
			creator { displayName } externalUserCreator { displayName } botActor { name }
			assignee { isMe }
		}
	}
}`

// author is who has written something: a person of the workspace, somebody who wrote from
// another program, or a program itself.
type author struct {
	Person   *named `json:"creator"`
	User     *named `json:"user"`
	External *named `json:"externalUserCreator"`
	Outside  *named `json:"externalUser"`
	Bot      *struct {
		Name string `json:"name"`
	} `json:"botActor"`
}

type named struct {
	Name string `json:"displayName"`
}

func (a author) name() string {
	for _, who := range []*named{a.Person, a.User, a.External, a.Outside} {
		if who != nil && who.Name != "" {
			return who.Name
		}
	}
	if a.Bot != nil && a.Bot.Name != "" {
		return a.Bot.Name
	}
	return "somebody"
}

// Open returns the 100 open issues of a team that changed last, the newest change first.
func (c *Connection) Open(ctx context.Context, team string) ([]issues.Issue, error) {
	return c.list(ctx, team, nil)
}

// list returns the open issues of a team for which more conditions hold.
func (c *Connection) list(ctx context.Context, team string, more map[string]any) ([]issues.Issue, error) {
	filter := map[string]any{
		"team": map[string]any{"key": map[string]any{"eq": team}}, "state": map[string]any{"type": map[string]any{"nin": closed}},
	}
	maps.Copy(filter, more)
	var answer struct {
		Teams struct {
			Nodes []Team `json:"nodes"`
		} `json:"teams"`
		Issues struct {
			Nodes []struct {
				Identifier string    `json:"identifier"`
				Formerly   []string  `json:"previousIdentifiers"` // in other teams
				Title      string    `json:"title"`
				URL        string    `json:"url"`
				UpdatedAt  time.Time `json:"updatedAt"`
				Assignee   *struct {
					IsMe bool `json:"isMe"`
				} `json:"assignee"`
				author
			} `json:"nodes"`
		} `json:"issues"`
	}
	err := c.ask(ctx, openQuery, map[string]any{"team": team, "filter": filter}, &answer)
	if err == nil && len(answer.Teams.Nodes) == 0 {
		err = issues.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read the issues of %s: %w", team, err)
	}
	found := make([]issues.Issue, 0, len(answer.Issues.Nodes))
	for _, n := range answer.Issues.Nodes {
		found = append(found, issues.Issue{
			Source: team, ID: n.Identifier, Title: n.Title, URL: n.URL, Author: n.name(), UpdatedAt: n.UpdatedAt,
			Mine: n.Assignee != nil && n.Assignee.IsMe, Assigned: n.Assignee != nil, Formerly: namedAll(n.Formerly),
		})
	}
	return found, nil
}

func namedAll(names []string) (refs []issues.Ref) {
	for _, name := range names {
		if ref, ok := Named(name); ok {
			refs = append(refs, ref)
		}
	}
	return refs
}

const (
	// Linear says which comments are in a page only by an order that can change, so all are
	// asked for and the newest are found here.
	readQuery = `query($id: String!) {
	issue(id: $id) {
		identifier title url description team { key }
		creator { displayName } externalUserCreator { displayName } botActor { name }
		comments(first: 250) { nodes { body createdAt editedAt user { displayName } externalUser { displayName } botActor { name } } }
	}
}`
	newest = 20
)

type comment struct {
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	// EditedAt is when the author has changed it last, or nil.
	EditedAt *time.Time `json:"editedAt"`
	author
}

func (c comment) post() issues.Post {
	at := c.CreatedAt
	if c.EditedAt != nil {
		at = *c.EditedAt
	}
	return issues.Post{Author: c.name(), Text: c.Body, At: at, Outsider: c.User == nil}
}

// Read returns what is written in an issue, which can be a closed one. An issue that is in
// another team by now has another name, which the answer has.
func (c *Connection) Read(ctx context.Context, ref issues.Ref) (issues.Text, error) {
	var answer struct {
		Issue *struct {
			Identifier  string `json:"identifier"`
			Title       string `json:"title"`
			URL         string `json:"url"`
			Description string `json:"description"`
			Team        Team   `json:"team"`
			author
			Comments struct {
				Nodes []comment `json:"nodes"`
			} `json:"comments"`
		} `json:"issue"`
	}
	err := c.ask(ctx, readQuery, map[string]any{"id": ref.ID}, &answer)
	if err = orNotFound(err); err == nil && answer.Issue == nil {
		err = issues.ErrNotFound
	}
	if err != nil {
		return issues.Text{}, fmt.Errorf("read the issue %s: %w", ref, err)
	}
	n := answer.Issue
	comments := n.Comments.Nodes
	slices.SortStableFunc(comments, func(a, b comment) int { return a.CreatedAt.Compare(b.CreatedAt) })
	earlier := max(len(comments)-newest, 0)
	text := issues.Text{
		Source: n.Team.Key, ID: n.Identifier, Title: n.Title, URL: n.URL,
		Posts: []issues.Post{{Author: n.name(), Text: n.Description}}, Earlier: earlier,
	}
	for _, said := range comments[earlier:] {
		text.Posts = append(text.Posts, said.post())
	}
	return text, nil
}

// orNotFound is err when a question names one issue: Linear answers that the question is
// wrong when there is no such issue.
func orNotFound(err error) error {
	if errors.Is(err, issues.ErrRefused) {
		return fmt.Errorf("%w: %w", issues.ErrNotFound, err)
	}
	return err
}

// The key of a team has a letter, which tells such a name from two numbers. Linear writes it
// in capitals.
var issueName = regexp.MustCompile(`^([A-Z0-9_]*[A-Z][A-Z0-9_]*)-[1-9][0-9]*$`)

// Named returns the issue that people call by a name such as ENG-123, in letters of any
// size. It is false for everything that is no such name.
func Named(name string) (issues.Ref, bool) {
	name = strings.ToUpper(name)
	found := issueName.FindStringSubmatch(name)
	if found == nil {
		return issues.Ref{}, false
	}
	return issues.Ref{Source: found[1], ID: name}, true
}

// At returns the issue whose page is at an address. It is false for one of a workspace of
// Linear that the key is not for, because an issue here can have the same name.
func (c *Connection) At(address string) (issues.Ref, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "linear.app") {
		return issues.Ref{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 3 || parts[1] != "issue" {
		return issues.Ref{}, false
	}
	// Without a connection nothing can be read, which is what the question for the text says.
	if who, err := c.load(); err == nil && who != nil && !strings.EqualFold(who.Workspace, parts[0]) {
		return issues.Ref{}, false
	}
	return Named(parts[2])
}

const (
	stateQuery = `query($id: String!) {
	issue(id: $id) {
		id state { type }
		team { states(first: 250, filter: {type: {eq: "completed"}}) { nodes { id position } } }
	}
}`
	closeQuery = `mutation($id: String!, $state: String!) { issueUpdate(id: $id, input: {stateId: $state}) { success } }`
)

type state struct {
	ID       string  `json:"id"`
	Position float64 `json:"position"`
}

// closed has the types of the states in which there is nothing more to do.
var closed = []string{"completed", "canceled", "duplicate"}

// Close sets an issue to the first state of its team that means that it is done.
func (c *Connection) Close(ctx context.Context, ref issues.Ref) error {
	var answer struct {
		Issue *struct {
			ID    string `json:"id"`
			State struct {
				Type string `json:"type"`
			} `json:"state"`
			Team struct {
				States struct {
					Nodes []state `json:"nodes"`
				} `json:"states"`
			} `json:"team"`
		} `json:"issue"`
	}
	err := c.ask(ctx, stateQuery, map[string]any{"id": ref.ID}, &answer)
	if err = orNotFound(err); err == nil && answer.Issue == nil {
		err = issues.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read the state of %s: %w", ref, err)
	}
	if slices.Contains(closed, answer.Issue.State.Type) {
		return nil
	}
	states := answer.Issue.Team.States.Nodes
	if len(states) == 0 {
		return fmt.Errorf("close %s: its team has no state for what is done: %w", ref, issues.ErrRefused)
	}
	done := slices.MinFunc(states, func(a, b state) int { return cmp.Compare(a.Position, b.Position) })
	var changed struct {
		IssueUpdate struct {
			Success bool `json:"success"`
		} `json:"issueUpdate"`
	}
	err = c.ask(ctx, closeQuery, map[string]any{"id": answer.Issue.ID, "state": done.ID}, &changed)
	if err == nil && !changed.IssueUpdate.Success {
		err = issues.ErrRefused
	}
	if err != nil {
		return fmt.Errorf("close %s: %w", ref, err)
	}
	return nil
}
