// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/teamboard"
)

type project struct {
	ID      string    `db:"id"`
	Board   string    `db:"board"`
	Project string    `db:"project"` // its ID on the computers
	Name    string    `db:"name"`
	Goal    string    `db:"goal"`
	Specs   string    `db:"specs"` // JSON
	Created time.Time `db:"created"`
	Closed  time.Time `db:"closed"`
	Version int64     `db:"version"`
}

func (p project) told() (teamboard.Project, error) {
	told := teamboard.Project{ID: p.Project, Name: p.Name, Goal: p.Goal, Created: p.Created.UTC(), Closed: p.Closed.UTC(), Version: p.Version}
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

// PutProject makes a project or changes one. Two can have the same name: they were made at the
// same time on two computers, and people tell them apart.
func (b *Boards) PutProject(ctx context.Context, c Caller, board string, p teamboard.Project) (put teamboard.Project, err error) {
	p, ok := p.Cleaned()
	if !ok {
		return teamboard.Project{}, ErrProject
	}
	specs, err := json.Marshal(p.Specs, jsonopt.Write)
	if err != nil {
		return teamboard.Project{}, err
	}
	err = b.onBoard(ctx, c, board, func(t tx, _ *seenBoard) error {
		all, err := projects.Find(ctx, t, "board", board)
		if err != nil {
			return err
		}
		var version int64
		if i := slices.IndexFunc(all, func(o project) bool { return o.Project == p.ID }); i >= 0 {
			version = all[i].Version
		} else if len(all) >= mostProjects {
			return ErrTooMany
		}
		if p.Version != version {
			return ErrOvertaken
		}
		now := project{
			ID: board + "/" + p.ID, Board: board, Project: p.ID, Name: p.Name, Goal: p.Goal, Specs: string(specs),
			Created: p.Created, Closed: p.Closed, Version: version + 1,
		}
		if put, err = now.told(); err != nil {
			return err
		}
		return projects.Put(ctx, t, now)
	})
	return put, err
}
