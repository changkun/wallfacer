// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/workspace"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// memberOf are the organizations that a computer has joined.
type memberOf struct {
	mu    sync.Mutex
	teams []*handler.Team
}

func (m *memberOf) Joined() []*handler.Team {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.teams)
}

func (m *memberOf) Of(organization string) *handler.Team {
	for _, t := range m.Joined() {
		if t.ID == organization {
			return t
		}
	}
	return nil
}

func (m *memberOf) Has(organization string) bool { return m.Of(organization) != nil }

// becomes has the computer be in these organizations and in no other one. The workspaces of
// which nobody has said it belong to the first.
func (a *api) becomes(t *testing.T, m *memberOf, teams ...*handler.Team) {
	t.Helper()
	m.mu.Lock()
	m.teams = teams
	m.mu.Unlock()
	switch len(teams) {
	case 0:
		must(t, a.m.Settle("", ""))
	case 1:
		must(t, a.m.Settle(teams[0].ID, teams[0].ID))
	default:
		must(t, a.m.Settle(teams[0].ID, workspace.Personal))
	}
	a.h.TeamsChanged()
}

// elsewhere has the member be in another organization as well, which a server of its own has.
func (m *mate) elsewhere(id string, at func() (joining.Server, string, bool)) {
	m.t.Helper()
	other := &handler.Team{ID: id, Name: id, Server: at, Proven: time.Now, SharesComments: func() bool { return false }}
	m.becomes(m.t, &m.of, m.of.Of("acme"), other)
}

func bodyOf(t *testing.T, v any) string {
	t.Helper()
	text, err := json.Marshal(v, jsonopt.Write)
	must(t, err)
	return string(text)
}

// Of a workspace that is made, somebody says to which of two organizations it belongs. It can be
// given to another one, which sees nothing of it before its person says so again.
func TestTeams_WhoseWorkspace(t *testing.T) {
	a := newManagedAPI(t, t.TempDir())
	of, acme := new(memberOf), &handler.Team{ID: "acme", SharesComments: func() bool { return false }}
	a.h.SetTeams(of)
	makes := func(more map[string]any, status int, text string) {
		t.Helper()
		body := map[string]any{"name": "parser", "folders": []string{t.TempDir()}}
		maps.Copy(body, more)
		wantReply(t, a.do(http.MethodPost, "/api/workspaces", bodyOf(t, body)), status, text)
	}
	changes := func(change string, status int, text string) {
		t.Helper()
		wantReply(t, a.do(http.MethodPut, "/api/workspaces/"+a.ws, change), status, text)
	}
	makes(nil, http.StatusCreated, `"organization":""`)
	a.becomes(t, of, acme)
	makes(nil, http.StatusCreated, `"organization":"acme"`)
	makes(map[string]any{"organization": ""}, http.StatusCreated, `"organization":""`)

	a.becomes(t, of, acme, chessClub)
	makes(nil, http.StatusConflict, `"workspace_organization_needed"`)
	makes(map[string]any{"organization": "chess"}, http.StatusCreated, `"organization":"chess"`)
	makes(map[string]any{"organization": "golf"}, http.StatusUnprocessableEntity, `"organization_not_joined"`)

	changes(`{"shown":true}`, http.StatusOK, `"organization":"acme","shown":true`)
	changes(`{"organization":"golf"}`, http.StatusUnprocessableEntity, `"organization_not_joined"`)
	changes(`{"organization":"acme"}`, http.StatusOK, `"organization":"acme","shown":true`)
	changes(`{"organization":"chess"}`, http.StatusOK, `"organization":"chess","shown":false`)
	changes(`{"organization":"acme","shown":true}`, http.StatusOK, `"organization":"acme","shown":true`)
	changes(`{"organization":""}`, http.StatusOK, `"organization":"","shown":false`)
	changes(`{"shown":true}`, http.StatusConflict, `"server_not_joined"`)
}

// The boards of both organizations can be opened, and a workspace that shows one belongs to its
// organization for as long as it does.
func TestTeams_BoardsOfBoth(t *testing.T) {
	o := newOffice(t)
	board := o.share()
	_, there := o.his.Founds("Chess club")
	token := there.Computer().Token
	bob := o.his
	bob.elsewhere("chess", func() (joining.Server, string, bool) { return joining.Server(o.URL), token, true })
	bob.proves()

	wantReply(t, bob.do(http.MethodPut, "/api/workspaces/"+bob.ws, `{"organization":"chess"}`), http.StatusOK, `"organization":"chess"`)
	wantReply(t, bob.do(http.MethodPost, "/team", `{"name":"Openings"}`), http.StatusOK, `"organization":"chess"`)
	wantReply(t, bob.do(http.MethodPut, "/api/workspaces/"+bob.ws, `{"organization":""}`), http.StatusConflict, `"workspace_organization_fixed"`)
	wantReply(t, bob.do(http.MethodPut, "/api/workspaces/"+bob.ws, `{"organization":"chess","name":"Openings"}`), http.StatusOK, `"organization":"chess"`)
	here := decode[struct {
		Boards []struct{ ID, Name, Organization string }
	}](t, bob.do(http.MethodGet, "/api/team/boards", "")).Boards
	if len(here) != 2 || here[0].ID != board || here[0].Organization != "acme" || here[1].Name != "Openings" || here[1].Organization != "chess" {
		t.Errorf("Bob sees the boards %+v", here)
	}
	wantReply(t, bob.do(http.MethodPost, "/api/team/boards/"+board+"/open", ""), http.StatusCreated, `"organization":"acme"`)
	if there.Ask(http.MethodGet, "/boards/"+board, nil, nil) != http.StatusNotFound {
		t.Error("the board of the first organization is one of the second")
	}
}

// A server that does not answer keeps the boards of another one from nobody.
func TestTeams_OneIsAway(t *testing.T) {
	o := newOffice(t)
	board := o.share()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	bob := o.his
	bob.elsewhere("chess", func() (joining.Server, string, bool) { return joining.Server(gone.URL), "t", true })
	bob.proves()
	wantReply(t, bob.do(http.MethodGet, "/api/team/boards", ""), http.StatusOK, `"id":"`+board+`"`)
	o.Down(true)
	wantReply(t, bob.do(http.MethodGet, "/api/team/boards", ""), http.StatusServiceUnavailable, `"team_server_unavailable"`)
}
