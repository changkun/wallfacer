// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/teamboard"

	local "latere.ai/x/wallfacer/internal/project"
)

type project struct {
	ID      string    `db:"id"`
	Board   string    `db:"board"`
	Project string    `db:"project"` // its ID on the computers
	Name    string    `db:"name"`
	Goal    string    `db:"goal"`
	Lead    string    `db:"lead"`
	Specs   string    `db:"specs"` // JSON
	Created time.Time `db:"created"`
	Closed  time.Time `db:"closed"`
	Version int64     `db:"version"`
}

func (p project) told() (teamboard.Project, error) {
	told := teamboard.Project{ID: p.Project, Name: p.Name, Goal: p.Goal, Lead: p.Lead, Created: p.Created.UTC(), Closed: p.Closed.UTC(), Version: p.Version}
	if err := json.Unmarshal([]byte(p.Specs), &told.Specs, jsonopt.Read); err != nil {
		return told, fmt.Errorf("read the specs of a project: %w", err)
	}
	return told, nil
}

func (t tx) projects(ctx context.Context, board string) ([]teamboard.Project, error) {
	all, err := projects.Find(ctx, t, "board", board)
	if err != nil {
		return nil, err
	}
	list := make([]teamboard.Project, 0, len(all))
	for _, p := range all {
		told, err := p.told()
		if err != nil {
			return nil, err
		}
		list = append(list, told)
	}
	slices.SortFunc(list, func(a, b teamboard.Project) int {
		return cmp.Or(a.Created.Compare(b.Created), strings.Compare(a.ID, b.ID))
	})
	return list, nil
}

// PutProject makes a project or changes one. Whoever makes one leads it, and everybody can say
// which specs belong to it. Two can have the same name: they were made at the same time on two
// computers, and people tell them apart.
func (b *Boards) PutProject(ctx context.Context, c Caller, board string, p teamboard.Project) (put teamboard.Project, err error) {
	p, ok := p.Cleaned()
	if !ok {
		return teamboard.Project{}, ErrProject
	}
	specs, err := json.Marshal(p.Specs, jsonopt.Write)
	if err != nil {
		return teamboard.Project{}, err
	}
	err = b.onBoard(ctx, c, board, func(t tx, at *seenBoard) error {
		all, err := projects.Find(ctx, t, "board", board)
		if err != nil {
			return err
		}
		was := project{ID: projectID(board, p.ID), Board: board, Project: p.ID, Created: p.Created}
		if p.ID == firstProject {
			was.Name = local.Untouched().Name
		}
		isNew := true
		if i := slices.IndexFunc(all, func(o project) bool { return o.Project == p.ID }); i >= 0 {
			was, isNew = all[i], false
		}
		switch {
		case p.Version != was.Version:
			return ErrOvertaken
		case isNew && len(all) >= mostProjects:
			return ErrTooMany
		case isNew && p.ID != firstProject:
			was.Lead = c.Person
		case p.Name != was.Name || p.Goal != was.Goal || !p.Closed.Equal(was.Closed):
			if !at.may(c, teamboard.ActProject, teamboard.Held{teamboard.PartLead: was.Lead}) {
				return ErrNotLead
			}
		}
		was.Name, was.Goal, was.Specs, was.Closed = p.Name, p.Goal, string(specs), p.Closed
		was.Version++
		if put, err = was.told(); err != nil {
			return err
		}
		return projects.Put(ctx, t, was)
	})
	return put, err
}

// HandOnProject makes somebody else who sees the board the lead of a project.
func (b *Boards) HandOnProject(ctx context.Context, c Caller, board, id, to string) error {
	if id == firstProject {
		return ErrInvalid
	}
	return b.onBoard(ctx, c, board, func(t tx, at *seenBoard) error {
		p, err := projects.One(ctx, t, "id", projectID(board, id))
		switch {
		case err != nil:
			return err
		case !at.may(c, teamboard.ActProject, teamboard.Held{teamboard.PartLead: p.Lead}):
			return ErrNotLead
		case !at.sees[to]:
			return ErrCannotSee
		}
		p.Lead = to
		p.Version++
		return projects.Put(ctx, t, p)
	})
}

// firstProject is the ID of the one that a board always has, and which only its owner leads.
const firstProject = local.First

func projectID(board, id string) string { return board + "/" + id }

// leadOf returns the lead of the project of something on a board, or nobody.
func (t tx) leadOf(ctx context.Context, board, id string) (string, error) {
	p, err := projects.One(ctx, t, "id", projectID(board, id))
	if errors.Is(err, ErrNotFound) {
		err = nil // nobody has changed the first one, or its computer has not told of a new one yet
	}
	return p.Lead, err
}
