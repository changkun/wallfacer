// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// adds puts a file into the form of a task, which waits here then.
func (m *mate) adds(name, content string) teamboard.File {
	m.t.Helper()
	rec := m.do(http.MethodPost, "/attachments?name="+name, content)
	wantReply(m.t, rec, http.StatusCreated, "")
	return teamboard.File{File: decode[attachment.File](m.t, rec)}
}

func TestTeamBoard_FilesOfATask(t *testing.T) {
	o := newOffice(t)
	o.shareWithBob()
	ada, bob := o.hers, o.his

	plan := ada.adds("plan.txt", "First the tabs")
	rec := ada.do(http.MethodPost, "/team/tasks", toJSON(t, teamboard.NewTask{Text: teamboard.Text{Text: "add a parser", Files: []teamboard.File{plan}}}))
	wantReply(t, rec, http.StatusCreated, "")
	k := decode[teamboard.Task](t, rec)
	wantReply(t, bob.do(http.MethodGet, "/team/files/"+plan.ID.String(), ""), http.StatusOK, "First the tabs")

	// Bob adds one, and keeps that of Ada, which his page has shown him.
	mine := bob.adds("tabs.txt", "Then the spaces")
	change := teamboard.TextChange{Text: teamboard.Text{Text: "add a parser", Files: []teamboard.File{plan, mine}}, Version: k.Version}
	wantReply(t, bob.do(http.MethodPatch, "/team/tasks/"+k.ID, toJSON(t, change)), http.StatusOK, "")
	wantReply(t, ada.do(http.MethodGet, "/team/files/"+mine.ID.String(), ""), http.StatusOK, "Then the spaces")
	bob.owns(k.ID, `{"do":"take"}`, http.StatusOK, "")
	task := bob.has("add a parser", func(t *store.Task) bool { return len(t.Files) == 2 })
	wantReply(t, bob.do(http.MethodGet, taskPath(task.ID)+"/files/plan.txt", ""), http.StatusOK, "First the tabs")

	wantReply(t, bob.do(http.MethodGet, "/team/files/"+uuid.NewString(), ""), http.StatusNotFound, "attached_file_not_found")
	wantReply(t, bob.do(http.MethodGet, "/team/files/x", ""), http.StatusBadRequest, "invalid_id")
	wantReply(t, bob.do(http.MethodPatch, "/team/tasks/"+uuid.NewString(), toJSON(t, change)), http.StatusNotFound, "not_found")
	o.Down(true)
	wantReply(t, bob.do(http.MethodGet, "/team/files/"+uuid.NewString(), ""), http.StatusServiceUnavailable, "team_server_unavailable")
	wantReply(t, bob.do(http.MethodPatch, "/team/tasks/"+k.ID, toJSON(t, change)), http.StatusServiceUnavailable, "team_server_unavailable")
}

func TestTeamBoard_FilesWithoutABoard(t *testing.T) {
	o := newOffice(t)
	wantReply(t, o.hers.do(http.MethodGet, "/team/files/"+uuid.NewString(), ""), http.StatusNotFound, "team_board_not_shown")
	wantReply(t, o.hers.do(http.MethodPatch, "/team/tasks/"+uuid.NewString(), `{}`), http.StatusNotFound, "team_board_not_shown")
}
