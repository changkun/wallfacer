// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/teamboard"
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
		waittest.For(t, waitLimit, func() bool { return slices.ContainsFunc(ada.board(board).Projects, is) })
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
	waittest.For(t, waitLimit, func() bool { return bob.projects(t) == "General Reports." })
}
