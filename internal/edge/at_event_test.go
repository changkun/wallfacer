// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// What was planned for an event happens in its workspace, while no page shows that, and
// the person hears of it. There is no agent here, so the brief cannot be written.
func TestWhatWasPlannedHappens(t *testing.T) {
	withoutAgents(t)
	s := newWorkspaceServer(t)
	s.add("parser", store.TaskStatusDone)
	srv := s.open()
	said := listenTo(t, srv.URL+"/api/notices/stream?shows=true", "notice")
	hears := func() (n notice.Notice) {
		t.Helper()
		if err := json.Unmarshal(said(), &n, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		return n
	}

	start := time.Now().Add(10 * time.Minute)
	made := map[string]calendar.Entry{}
	for _, workspace := range []string{"parser", "gone"} {
		var e calendar.Entry
		ask(t, http.MethodPost, srv.URL+"/api/schedule/events", map[string]any{"title": "Review for " + workspace, "start": start, "end": start.Add(time.Hour)}, &e)
		if status, code := ask(t, http.MethodPut, srv.URL+"/api/schedule/plan", map[string]any{"calendar": "own", "uid": e.ID, "workspace": workspace, "prepare": true}, nil); status != http.StatusNoContent {
			t.Fatalf("the plan is answered with %d %s", status, code)
		}
		made[workspace] = e
		n := hears()
		want := "Brief failed"
		if workspace == "gone" {
			want = "Brief failed. See the server log."
		}
		if n.Title != "Review for "+workspace || !strings.HasSuffix(n.Text, want) {
			t.Errorf("the person is told %+v, want %q", n, want)
		}
	}

	// It is still there when the pop-up has gone.
	var told noticeList
	if status, code := ask(t, http.MethodGet, srv.URL+"/api/notices", nil, &told); status != http.StatusOK || len(told.Notices) != 2 || told.Notices[0].Title != "Review for gone" {
		t.Errorf("GET /api/notices = %d %s %+v", status, code, told)
	}

	// The note that was made for it is the one that a page opens.
	open := func(e calendar.Entry, start time.Time) (n notes.Note, status int, code string) {
		t.Helper()
		status, code = ask(t, http.MethodPost, srv.URL+"/api/o/local/w/parser/notes/event", map[string]any{"calendar": "own", "uid": e.ID, "start": start}, &n)
		return n, status, code
	}
	n, status, _ := open(made["parser"], start)
	if status != http.StatusOK || n.Title != "Review for parser" || n.Brief.State != notes.Failed || n.Brief.Problem != "no_agent" {
		t.Errorf("the note is %+v, %d", n, status)
	}
	if again, _, _ := open(made["parser"], start); again.ID != n.ID {
		t.Errorf("the event has a second note, %s", again.ID)
	}
	if other, status, _ := open(made["gone"], start); status != http.StatusOK || other.ID == n.ID {
		t.Errorf("the other event has the note %s, %d", other.ID, status)
	}
	if _, status, code := open(made["parser"], start.Add(time.Hour)); status != http.StatusNotFound || code != "event_not_found" {
		t.Errorf("an event at another time is answered with %d %s", status, code)
	}

	// What was said about a workspace goes with it.
	if status, code := ask(t, http.MethodDelete, srv.URL+"/api/workspaces/parser", nil, nil); status != http.StatusOK {
		t.Fatalf("the workspace is deleted with %d %s", status, code)
	}
	if status, code := ask(t, http.MethodGet, srv.URL+"/api/notices", nil, &told); status != http.StatusOK || slices.ContainsFunc(told.Notices, func(n notice.Notice) bool { return n.Workspace == "parser" }) {
		t.Errorf("after that GET /api/notices = %d %s %+v", status, code, told)
	}
}
