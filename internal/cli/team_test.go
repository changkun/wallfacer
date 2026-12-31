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

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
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

// twoOfATeam returns two people who signed in at a new server, of whom the first owns the
// organization that both are in.
func twoOfATeam(t *testing.T) (ada, bo *visitor, organization string) {
	t.Helper()
	ownSignIn(t)
	web, company := startWebWithSignIn(t, lateretest.NewService(t))
	ada, bo = arrive(t, web, company, "Ada"), arrive(t, web, company, "Bo")
	var me struct{ Open string }
	ada.ask(t, http.MethodGet, "/api/me/profile", "", &me)
	var invitation struct{ Link string }
	ada.ask(t, http.MethodPost, "/api/o/"+me.Open+"/invitations", "", &invitation)
	_, secret, _ := strings.Cut(invitation.Link, "/invite/")
	bo.ask(t, http.MethodPost, "/api/invitations/"+secret, "", nil)
	return ada, bo, me.Open
}

// boardOf starts a board on a computer that somebody connects to an organization.
func boardOf(t *testing.T, who *visitor, organization string) *liveServer {
	t.Helper()
	s, dir := startRunOnASpec(t, "AUTH_URL=")
	logInAt(t, dir, who, organization)
	s.waitForServer(t, "connected")
	return s
}

func (s *liveServer) changeWorkspace(t *testing.T, change string) {
	t.Helper()
	if resp, body := s.do(t, http.MethodPut, "/api/workspaces/"+workspacetest.ID, change); resp.StatusCode != http.StatusOK {
		t.Fatalf("change the workspace: %d %s", resp.StatusCode, body)
	}
}

// TestCommand_PeopleWriteAboutATask holds that a member of an organization sees a task of
// another who shows it, and that what they write to each other about it gets there and
// back, between a server and a board that run as they do for people.
func TestCommand_PeopleWriteAboutATask(t *testing.T) {
	ada, bo, organization := twoOfATeam(t)
	s := boardOf(t, ada, organization)
	boardOf(t, bo, organization) // which has the same repository
	in := "/api/o/local/w/" + workspacetest.ID
	resp, body := s.do(t, http.MethodPost, in+"/tasks", `{"prompt":"Read tabs"}`)
	var task struct{ ID string }
	if err := json.Unmarshal([]byte(body), &task, jsonopt.Read); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create a task: %d %s, %v", resp.StatusCode, body, err)
	}
	s.changeWorkspace(t, `{"shown":true}`)

	at := bo.sees(t, organization, func(shown coordinator.SharedTask) bool { return shown.ID == task.ID })
	bo.ask(t, http.MethodPost, "/api/o/"+organization+"/board/remarks", `{"workspace":"`+at+`","task":"`+task.ID+`","text":"Also spaces?"}`, nil)
	var inbox struct{ Items []struct{ Why string } }
	s.getJSON(t, "/api/inbox", &inbox)
	if len(inbox.Items) != 1 || inbox.Items[0].Why != "Bo: Also spaces?" {
		t.Errorf("Ada is told %+v", inbox.Items)
	}
	if resp, body := s.do(t, http.MethodPost, in+"/tasks/"+task.ID+"/remarks", `{"text":"Both."}`); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("answer: %d %s", resp.StatusCode, body)
	}
	bo.sees(t, organization, func(shown coordinator.SharedTask) bool {
		return len(shown.Remarks) == 2 && shown.Remarks[0].Name == "Bo" && shown.Remarks[1].Text == "Both."
	})
}

// TestCommand_TheOrganizationSaysHowItShips holds that what an owner proposes at a server
// is offered on the computer of a member, in a workspace that is shown there.
func TestCommand_TheOrganizationSaysHowItShips(t *testing.T) {
	ada, bo, organization := twoOfATeam(t)
	s := boardOf(t, bo, organization)
	proposals := func() string {
		t.Helper()
		resp, body := s.do(t, http.MethodGet, "/api/o/local/w/"+workspacetest.ID+"/shipping/proposals", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("the proposals: %d %s", resp.StatusCode, body)
		}
		return strings.TrimSpace(body)
	}
	const way = `{"land":"pull","release":"none","command":""}`
	ada.ask(t, http.MethodPut, "/api/o/"+organization+"/shipping", `{"shipping":{"land":"pull","check":"make check","release":"none","command":""}}`, nil)
	if got := proposals(); got != `{"proposals":[],"undecided":true}` {
		t.Errorf("a workspace that nobody else sees is offered %s", got)
	}
	s.changeWorkspace(t, `{"shown":true}`)
	if got, want := proposals(), `{"proposals":[{"folder":"","name":"","shipping":`+way+`,"check":"make check","reasons":["organization"]}],"undecided":true}`; got != want {
		t.Errorf("a workspace that is shown is offered\n%s, want\n%s", got, want)
	}
	s.changeWorkspace(t, `{"shipping":`+way+`,"hooks":{"landing":[{"run":"make check"}]}}`)
	if got := proposals(); got != `{"proposals":[]}` {
		t.Errorf("a workspace that ships like this is offered %s", got)
	}
}
