// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// sees waits until the page of an organization shows a task as it should be, and returns
// the ID of its workspace there.
func (v *visitor) sees(t *testing.T, organization string, like func(coordinator.SharedTask) bool) (workspace string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.web.URL+"/api/o/"+organization+"/board", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := v.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var last string
	for lines := bufio.NewScanner(resp.Body); lines.Scan(); {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		var w struct {
			ID    string
			Tasks []coordinator.SharedTask
		}
		if !ok || !strings.HasPrefix(data, "{") || json.Unmarshal([]byte(data), &w, jsonopt.Read) != nil {
			continue
		}
		last = data
		if slices.ContainsFunc(w.Tasks, like) {
			return w.ID
		}
	}
	t.Fatalf("the page of %s = %d shows no such task, only %s", organization, resp.StatusCode, last)
	return ""
}

// TestCommand_PeopleWriteAboutATask holds that a member of an organization sees a task of
// another who shows it, and that what they write to each other about it gets there and
// back, between a server and a board that run as they do for people.
func TestCommand_PeopleWriteAboutATask(t *testing.T) {
	ownSignIn(t)
	web, company := startWebWithSignIn(t, newIdentityService(t))
	ada, bo := arrive(t, web, company, "Ada"), arrive(t, web, company, "Bo")
	var me struct{ Open string }
	ada.ask(t, http.MethodGet, "/api/me", "", &me)
	var invitation struct{ Link string }
	ada.ask(t, http.MethodPost, "/api/o/"+me.Open+"/invitations", "", &invitation)
	_, secret, _ := strings.Cut(invitation.Link, "/invite/")
	bo.ask(t, http.MethodPost, "/api/invitations/"+secret, "", nil)

	s, dir := startRunOnASpec(t, "AUTH_URL=")
	logInAt(t, dir, ada, me.Open)
	s.waitForCoordination(t, coordination{State: "connected", OptedIn: true, SignedIn: true})
	in := "/api/o/local/w/" + workspacetest.ID
	resp, body := s.do(t, http.MethodPost, in+"/tasks", `{"prompt":"Read tabs"}`)
	var task struct{ ID string }
	if err := json.Unmarshal([]byte(body), &task, jsonopt.Read); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create a task: %d %s, %v", resp.StatusCode, body, err)
	}
	if resp, body := s.do(t, http.MethodPut, "/api/workspaces/"+workspacetest.ID, `{"shown":true}`); resp.StatusCode != http.StatusOK {
		t.Fatalf("show the workspace: %d %s", resp.StatusCode, body)
	}

	at := bo.sees(t, me.Open, func(shown coordinator.SharedTask) bool { return shown.ID == task.ID })
	bo.ask(t, http.MethodPost, "/api/o/"+me.Open+"/board/remarks", `{"workspace":"`+at+`","task":"`+task.ID+`","text":"Also spaces?"}`, nil)
	var day struct{ Waiting []struct{ Text string } }
	s.getJSON(t, "/api/day", &day)
	if len(day.Waiting) != 1 || day.Waiting[0].Text != "Bo: Also spaces?" {
		t.Errorf("Ada is told %+v", day.Waiting)
	}
	if resp, body := s.do(t, http.MethodPost, in+"/tasks/"+task.ID+"/remarks", `{"text":"Both."}`); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("answer: %d %s", resp.StatusCode, body)
	}
	bo.sees(t, me.Open, func(shown coordinator.SharedTask) bool {
		return len(shown.Remarks) == 2 && shown.Remarks[0].Name == "Bo" && shown.Remarks[1].Text == "Both."
	})
}
