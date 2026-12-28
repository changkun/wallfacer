// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards_test

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/teamboard"
)

func TestProjectsOfABoard(t *testing.T) {
	each(t, func(b *team) {
		ctx, at := b.Context(), time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
		if got := b.look(b.bob, 0).Projects; got == nil || len(got) != 0 {
			b.Errorf("a new board has %#v", got)
		}
		specs := []teamboard.ProjectSpec{{Repository: app, Path: "specs/search.md"}}
		search, err := b.PutProject(ctx, b.ada, b.board, teamboard.Project{ID: "p1", Name: " Search ", Goal: "Find it", Specs: specs, Created: at})
		b.ok(err)
		want := teamboard.Project{ID: "p1", Name: "Search", Goal: "Find it", Lead: b.ada.Person, Specs: specs, Created: at, Version: 1}
		if !reflect.DeepEqual(search, want) {
			b.Errorf("the project is %+v", search)
		}
		// The first project has no ID, and it is there once somebody has changed it.
		first, err := b.PutProject(ctx, b.ada, b.board, teamboard.Project{Name: "The app", Goal: "Sell it"})
		b.ok(err)

		// Everybody looks at all of them, also who asks for what is new.
		seen := b.look(b.bob, 0)
		if !reflect.DeepEqual(seen.Projects, []teamboard.Project{first, search}) {
			b.Errorf("the board has %+v", seen.Projects)
		}
		search.Closed = at.Add(time.Hour)
		search, err = b.PutProject(ctx, b.ada, b.board, search)
		b.ok(err)
		if v := b.look(b.ada, seen.Revision); v.Revision == seen.Revision || !reflect.DeepEqual(v.Projects, []teamboard.Project{first, search}) || search.Version != 2 || !search.Closed.Equal(at.Add(time.Hour)) {
			b.Errorf("the board has %+v", v)
		}

		// Whoever did not see the last change does not undo it.
		search.Version = 1
		_, err = b.PutProject(ctx, b.ada, b.board, search)
		b.is(err, boards.ErrOvertaken)
		_, err = b.PutProject(ctx, b.ada, b.board, teamboard.Project{ID: "p1", Name: "Mine"})
		b.is(err, boards.ErrOvertaken)
		_, err = b.PutProject(ctx, b.ada, b.board, teamboard.Project{ID: "p2", Name: " "})
		b.is(err, boards.ErrProject)

		k, err := b.Write(ctx, b.ada, b.board, teamboard.NewTask{Text: teamboard.Text{Text: "Index it", Project: "p1"}})
		b.ok(err)
		if d := b.task(k.ID); k.Project != "p1" || d.Project != "p1" || d.Wrote.Project != "p1" {
			b.Errorf("the task is in %q, %q and %q", k.Project, d.Project, d.Wrote.Project)
		}
	})
}

func TestABoardHasSoManyProjects(t *testing.T) {
	b := newTeam(t, tables.NewMemory())
	var err error
	for n := range 201 {
		b.ok(err)
		_, err = b.PutProject(t.Context(), b.ada, b.board, teamboard.Project{ID: strconv.Itoa(n), Name: "Search"})
	}
	b.is(err, boards.ErrTooMany)
}
