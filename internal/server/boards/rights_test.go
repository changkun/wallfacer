// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package boards_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// A cast has one person for each part on a board: Ada is its owner, and the others are named
// by theirs. Other sees the board and has nothing on it.
type cast struct {
	*team
	who        map[string]boards.Caller
	task, note string // of the project p1, whose lead is not Ada
}

func newCast(t *testing.T) cast {
	c := cast{team: newTeam(t, tables.NewMemory()), who: map[string]boards.Caller{}}
	c.who["holder"] = c.ada
	for _, name := range []string{"lead", "owner", "reporter", "author", "asked", "other"} {
		c.who[name] = c.joins(name)
		c.shows(c.who[name], "The app", app, secret)
	}
	_, err := c.PutProject(t.Context(), c.who["lead"], c.board, teamboard.Project{ID: "p1", Name: "Search", Goal: "Find it"})
	c.ok(err)
	c.task = c.planned()
	c.note = c.share(c.who["author"], "Said")
	_, err = c.PutNote(t.Context(), c.who["author"], c.board, c.note, teamboard.NoteChange{Text: "Said", Project: "p1", Version: 1})
	c.ok(err)
	return c
}

// planned has the reporter write a task that nobody has.
func (c cast) planned() string {
	c.Helper()
	k, err := c.Write(c.Context(), c.who["reporter"], c.board, teamboard.NewTask{Text: teamboard.Text{Text: "Index it", Project: "p1"}})
	c.ok(err)
	return k.ID
}

// begun has the owner work on the task.
func (c cast) begun() {
	c.Helper()
	c.take(c.who["owner"], c.task)
	c.ok(c.report(c.who["owner"], c.task, teamboard.InProgress))
}

func (c cast) project() teamboard.Project { return c.look(c.ada, 0).Projects[0] }

// everybody are the parts of a cast.
var everybody = []string{"asked", "author", "holder", "lead", "other", "owner", "reporter"}

// refusals are the answers to somebody who may not do something, though they see the board.
var refusals = []error{boards.ErrNotYours, boards.ErrTaken, boards.ErrAtWork, boards.ErrNotLead, boards.ErrNotOwner, boards.ErrNotShared}

// The table of the rights, as in specs/shared/organizations-and-projects.md: what can be done
// on a board, and which parts may do it.
func TestWhoMayDoWhat(t *testing.T) {
	text := teamboard.TextChange{Text: teamboard.Text{Text: "Index all", Project: "p1"}, Version: 1}
	edit := func(c cast, who boards.Caller) error {
		_, err := c.Edit(c.Context(), who, c.board, c.task, text)
		return err
	}
	change := func(to func(*teamboard.Project)) func(cast, boards.Caller) error {
		return func(c cast, who boards.Caller) error {
			p := c.project()
			to(&p)
			_, err := c.PutProject(c.Context(), who, c.board, p)
			return err
		}
	}
	first := func(p teamboard.Project) func(cast, boards.Caller) error {
		return func(c cast, who boards.Caller) error {
			_, err := c.PutProject(c.Context(), who, c.board, p)
			return err
		}
	}
	for what, row := range map[string]struct {
		may []string
		do  func(cast, boards.Caller) error
	}{
		"make a project": {everybody, func(c cast, who boards.Caller) error {
			_, err := c.PutProject(c.Context(), who, c.board, teamboard.Project{ID: "p2", Name: "New"})
			return err
		}},
		"give a project a spec": {everybody, change(func(p *teamboard.Project) {
			p.Specs = []teamboard.ProjectSpec{{Repository: app, Path: "specs/a.md"}}
		})},
		"rename a project":          {[]string{"holder", "lead"}, change(func(p *teamboard.Project) { p.Name = "Find" })},
		"change the goal":           {[]string{"holder", "lead"}, change(func(p *teamboard.Project) { p.Goal = "Find all" })},
		"close a project":           {[]string{"holder", "lead"}, change(func(p *teamboard.Project) { p.Closed = time.Now() })},
		"rename the first project":  {[]string{"holder"}, first(teamboard.Project{Name: "The rest"})},
		"give the first one a goal": {[]string{"holder"}, first(teamboard.Project{Name: "General", Goal: "All"})},
		"give the first one a spec": {everybody, first(teamboard.Project{Name: "General", Specs: []teamboard.ProjectSpec{{Repository: app, Path: "specs/a.md"}}})},
		"give a project to another": {[]string{"holder", "lead"}, func(c cast, who boards.Caller) error {
			return c.HandOnProject(c.Context(), who, c.board, "p1", c.who["other"].Person)
		}},

		"change a planned task": {everybody, edit},
		"change a begun task":   {[]string{"owner"}, func(c cast, who boards.Caller) error { c.begun(); return edit(c, who) }},
		"take a free task": {everybody, func(c cast, who boards.Caller) error {
			return c.own(who, c.task, teamboard.OwnerChange{Do: teamboard.Take})
		}},
		"take a task from its owner": {[]string{"holder", "lead", "owner"}, func(c cast, who boards.Caller) error {
			c.begun()
			return c.own(who, c.task, teamboard.OwnerChange{Do: teamboard.Take, From: c.who["owner"].Person})
		}},
		"withdraw a task": {[]string{"holder", "lead", "reporter"}, func(c cast, who boards.Caller) error { return c.Withdraw(c.Context(), who, c.board, c.task) }},
		"give a task back": {[]string{"owner"}, func(c cast, who boards.Caller) error {
			c.take(c.who["owner"], c.task)
			return c.own(who, c.task, teamboard.OwnerChange{Do: teamboard.GiveBack})
		}},
		"say how a task stands": {[]string{"owner"}, func(c cast, who boards.Caller) error { c.begun(); return c.report(who, c.task, teamboard.Done) }},
		"decline a task": {[]string{"asked", "holder"}, func(c cast, who boards.Caller) error { // whom the holder has asked
			c.ok(c.own(c.ada, c.task, teamboard.OwnerChange{Do: teamboard.Ask, To: c.who["asked"].Person}))
			return c.own(who, c.task, teamboard.OwnerChange{Do: teamboard.Decline})
		}},

		"stop sharing a note": {[]string{"author", "holder", "lead"}, func(c cast, who boards.Caller) error { return c.TakeNoteBack(c.Context(), who, c.board, c.note) }},
		"rename the board":    {[]string{"holder"}, func(c cast, who boards.Caller) error { return c.Rename(c.Context(), who, c.board, "Ours") }},
		"give the board to another": {[]string{"holder"}, func(c cast, who boards.Caller) error {
			return c.HandOn(c.Context(), who, c.board, c.who["other"].Person)
		}},
		"take the board":      {[]string{"holder"}, func(c cast, who boards.Caller) error { return c.HandOn(c.Context(), who, c.board, who.Person) }},
		"take the board down": {[]string{"holder"}, func(c cast, who boards.Caller) error { return c.TakeDown(c.Context(), who, c.board) }},
		"renew the keys":      {[]string{"holder"}, func(c cast, who boards.Caller) error { return c.Renew(c.Context(), who, c.board, keys) }},
	} {
		t.Run(what, func(t *testing.T) {
			for _, part := range everybody {
				c := newCast(t)
				err := row.do(c, c.who[part])
				if may := slices.Contains(row.may, part); may && err != nil {
					t.Errorf("%s: %v", part, err)
				} else if !may && !slices.ContainsFunc(refusals, func(refusal error) bool { return errors.Is(err, refusal) }) {
					t.Errorf("%s may: %v", part, err)
				}
			}
		})
	}
}

// Somebody has gone when they left the organization, and when the host does not let them read
// the code any more. A computer that was off for two days says nothing.
func TestWhoHasGoneHoldsNothing(t *testing.T) {
	for how, goes := range map[string]struct {
		gone bool
		away func(cast, boards.Caller)
	}{
		"left the organization": {true, func(c cast, who boards.Caller) {
			by := c.who["other"].Person // whoever leads the organization can be somebody else
			c.ok(c.dir.SetRole(c.Context(), c.ada.Person, c.slug, by, directory.Owner))
			c.ok(c.dir.RemoveMember(c.Context(), by, c.slug, who.Person))
		}},
		"cannot read the code": {true, func(c cast, who boards.Caller) {
			c.found(who, "", teamboard.Found{Refused: []string{secret}})
		}},
		"has a computer that is off": {false, func(c cast, _ boards.Caller) {
			time.Sleep(48 * time.Hour)
			for _, name := range []string{"holder", "other"} {
				c.shows(c.who[name], "The app", app, secret)
			}
		}},
	} {
		t.Run(how, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				c := newCast(t)
				c.begun()
				other, owner, lead := c.who["other"], c.who["owner"], c.who["lead"]
				goes.away(c, owner)
				goes.away(c, lead)
				v := c.look(other, 0)
				if v.HasGone(owner.Person) != goes.gone || v.HasGone(other.Person) || slices.ContainsFunc(v.People, func(p teamboard.Person) bool { return p.ID == owner.Person && p.Sees }) {
					t.Errorf("the board says %+v", v.People)
				}
				want := map[bool]string{true: c.ada.Person, false: lead.Person}[goes.gone]
				if got := v.LeadOf("p1"); got != want {
					t.Errorf("the lead is %s", got)
				}
				from := teamboard.OwnerChange{Do: teamboard.Take, From: owner.Person}
				if err := c.own(other, c.task, from); goes.gone != (err == nil) || err != nil && !errors.Is(err, boards.ErrTaken) {
					t.Errorf("take the task: %v", err)
				}
				goes.away(c, c.ada)
				err := c.HandOn(t.Context(), other, c.board, other.Person)
				if goes.gone != (err == nil) || err != nil && !errors.Is(err, boards.ErrNotOwner) {
					t.Errorf("take the board: %v", err)
				}
			})
		})
	}
}

func TestTheLeadOfAProject(t *testing.T) {
	each(t, func(b *team) {
		ctx := b.Context()
		_, err := b.PutProject(ctx, b.bob, b.board, teamboard.Project{ID: "p1", Name: "Search", Lead: b.eve.Person})
		b.ok(err)
		is := func(want boards.Caller, version int64) {
			b.Helper()
			v := b.look(b.ada, 0)
			if p := v.Projects[0]; p.Lead != want.Person || v.LeadOf("p1") != want.Person || p.Version != version {
				b.Errorf("the project is %+v", p)
			}
		}
		is(b.bob, 1) // whoever has made it, whatever their computer says
		b.is(b.HandOnProject(ctx, b.bob, b.board, "p1", b.eve.Person), boards.ErrCannotSee)
		b.is(b.HandOnProject(ctx, b.bob, b.board, "p2", b.ada.Person), boards.ErrNotFound)
		b.is(b.HandOnProject(ctx, b.ada, b.board, "", b.bob.Person), boards.ErrInvalid)
		b.is(b.HandOnProject(ctx, b.eve, b.board, "p1", b.eve.Person), boards.ErrNotFound)
		b.ok(b.HandOnProject(ctx, b.bob, b.board, "p1", b.ada.Person))
		is(b.ada, 2)

		// Nobody loses it by a change that somebody else makes.
		p := b.look(b.bob, 0).Projects[0]
		p.Lead, p.Specs = b.bob.Person, []teamboard.ProjectSpec{{Repository: app, Path: "specs/a.md"}}
		_, err = b.PutProject(ctx, b.bob, b.board, p)
		b.ok(err)
		is(b.ada, 3)
	})
}

// A table that lets nobody do something, or that forgets an act, would only be seen by whoever
// needs it.
func TestTheTableHasEachAct(t *testing.T) {
	for act, parts := range teamboard.Rights {
		if len(parts) == 0 {
			t.Errorf("nobody may %s", act)
		}
		for _, p := range parts {
			who := uuid.NewString()
			if !teamboard.May(who, act, teamboard.Held{p: who}) || teamboard.May(who, act, teamboard.Held{p: strings.ToUpper(who)}) {
				t.Errorf("%s: the %s", act, p)
			}
		}
	}
	if teamboard.May("", teamboard.ActWork, teamboard.Held{}) || teamboard.May("ada", "fly", teamboard.Held{teamboard.PartOwner: "ada"}) {
		t.Error("somebody may do something without a reason")
	}
}
