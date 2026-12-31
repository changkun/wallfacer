// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// TestTeamBoard_Projects checks that a project made by one is there for the other, whose page
// hears of it, and that nobody closes it while somebody has work in it.
func TestTeamBoard_Projects(t *testing.T) {
	o := newOffice(t)
	board := o.shareWithBob()
	ada, bob := o.hers, o.his
	page := bob.connect(t, "", "")
	// reaches waits until the server has a project as wanted, and lets a computer know.
	reaches := func(m *mate, is func(teamboard.Project) bool) {
		t.Helper()
		testwait.For(t, func() bool { return slices.ContainsFunc(ada.board(board).Projects, is) })
		m.news <- struct{}{}
	}

	reports := ada.project(t, "Reports", "Fast reports")
	reaches(bob, func(p teamboard.Project) bool { return p.ID == reports.ID })
	for heard := false; !heard; {
		select {
		case got := <-page.projects:
			heard = strings.Contains(got, "Fast reports")
		case <-time.After(waitLimit):
			t.Fatal("the page of Bob does not hear of the project")
		}
	}

	rec := ada.do(http.MethodPost, "/team/tasks", toJSON(t, teamboard.NewTask{Text: teamboard.Text{Text: "add totals", Project: reports.ID}}))
	wantReply(t, rec, http.StatusCreated, "")
	k := decode[teamboard.Task](t, rec)
	closing := func(m *mate, status int, text string) {
		t.Helper()
		wantReply(t, m.do(http.MethodPatch, "/projects/"+reports.ID, `{"closed":true}`), status, text)
	}
	closing(ada, http.StatusConflict, `"open":1`)
	wantReply(t, ada.do(http.MethodPost, "/projects/"+reports.ID+"/lead", body(t, map[string]any{"person": bob.ID})), http.StatusNoContent, "")
	reaches(bob, func(p teamboard.Project) bool { return p.ID == reports.ID && p.Lead == bob.ID })
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	task := bob.has("add totals", anyTask)
	if task.Project != reports.ID {
		t.Errorf("the task of Bob belongs to %q", task.Project)
	}
	closing(bob, http.StatusConflict, `"open":1`) // it is here and on the board, and counts once
	closing(ada, http.StatusConflict, `"open":1`)

	bob.owns(k.ID, `{"do":"give_back"}`, http.StatusNoContent, "")
	wantReply(t, ada.do(http.MethodDelete, "/team/tasks/"+k.ID, ""), http.StatusNoContent, "")
	closing(ada, http.StatusOK, "")
	reaches(bob, func(p teamboard.Project) bool { return p.ID == reports.ID && !p.Closed.IsZero() })
	testwait.For(t, func() bool { return bob.projects(t) == "General Reports." })
}

// TestTeamBoard_LeadOfAProject checks that a project is up to whoever leads it and to the owner
// of the board, and that the lead can be somebody else.
func TestTeamBoard_LeadOfAProject(t *testing.T) {
	o := newOffice(t)
	board := o.shareWithBob()
	ada, bob := o.hers, o.his
	led := func(id string, by *mate) {
		t.Helper()
		testwait.For(t, func() bool {
			v := ada.board(board)
			return slices.ContainsFunc(v.Projects, func(p teamboard.Project) bool { return p.ID == id }) && v.LeadOf(id) == by.ID
		})
	}
	names := func(m *mate, id, name string, status int, text string) {
		t.Helper()
		wantReply(t, m.do(http.MethodPatch, "/projects/"+id, body(t, map[string]any{"name": name})), status, text)
	}
	handsOn := func(m *mate, id string, to *mate, status int, text string) {
		t.Helper()
		wantReply(t, m.do(http.MethodPost, "/projects/"+id+"/lead", body(t, map[string]any{"person": to.ID})), status, text)
	}
	reports, search := ada.project(t, "Reports", ""), bob.project(t, "Search", "")
	led(reports.ID, ada)
	led(search.ID, bob)
	names(bob, search.ID, "Find", http.StatusOK, "")
	bob.news <- struct{}{}
	testwait.For(t, func() bool { return bob.projects(t) == "General Find Reports" })

	names(bob, reports.ID, "Mine", http.StatusForbidden, "project_not_led")
	names(bob, "first", "Mine", http.StatusForbidden, "project_not_led")
	wantReply(t, bob.do(http.MethodPatch, "/projects/"+reports.ID, `{"alone":true}`), http.StatusOK, `"alone":true`) // his own agents
	handsOn(bob, reports.ID, bob, http.StatusForbidden, "project_lead_required")
	handsOn(ada, "first", bob, http.StatusNotFound, "not_found")
	handsOn(ada, reports.ID, bob, http.StatusNoContent, "")
	led(reports.ID, bob)
	bob.news <- struct{}{}
	testwait.For(t, func() bool {
		return bob.do(http.MethodPatch, "/projects/"+reports.ID, `{"goal":"Slow ones"}`).Code == http.StatusOK
	})
	testwait.For(t, func() bool {
		return slices.ContainsFunc(ada.board(board).Projects, func(p teamboard.Project) bool { return p.ID == reports.ID && p.Goal == "Slow ones" })
	})

	// Without a team there is nobody else.
	wantReply(t, ada.do(http.MethodDelete, "/team", ""), http.StatusOK, "")
	names(ada, search.ID, "Mine", http.StatusOK, "")
	handsOn(ada, reports.ID, bob, http.StatusNotFound, "team_board_not_shown")
}
