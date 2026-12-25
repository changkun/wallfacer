// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/pkg/authkit"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/workspace"
)

// TestHiddenWorkspaceRoute sends every workspace-scoped request as a person who
// cannot see the active workspace, which belongs to an organization. Requests
// that change something are refused with 403 before they are checked further; the
// two lists answer empty, as if there were no workspace.
func TestHiddenWorkspaceRoute(t *testing.T) {
	t.Parallel()
	h, _, ws := newTestHandlerWithRealWorkspaceManager(t)
	if err := workspace.SaveGroups(h.configDir, []workspace.Workspace{
		{Folders: []string{ws}, CreatedBy: "owner", OrgID: "org-a"},
	}); err != nil {
		t.Fatal(err)
	}
	session := newAgentSessionWithStore(t)
	h.SetAgentSession(session)
	cs := activeThreadStore(t, session)
	if err := cs.AppendMessage(agentsession.Message{Role: "user", Content: "private"}); err != nil {
		t.Fatal(err)
	}

	call := func(fn http.HandlerFunc, id *authkit.Identity, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req = req.WithContext(auth.WithIdentity(req.Context(), id))
		rec := httptest.NewRecorder()
		fn(rec, req)
		return rec
	}
	outsider := &authkit.Identity{Sub: "u"}
	member := &authkit.Identity{Sub: "owner", OrgID: "org-a"}

	type route struct {
		name string
		fn   http.HandlerFunc
		body string
	}
	routes := []route{
		{"send an agent message", h.SendAgentMessage, "{"},
		{"clear the agent messages", h.ClearAgentMessages, ""},
		{"interrupt the agent", h.InterruptAgentMessage, ""},
		{"create a thread", h.CreateAgentSession, "{"},
		{"change a thread", h.PatchAgentSession, "{"},
		{"delete a thread", h.DeleteAgentSession, ""},
		{"undo a planning round", h.UndoPlanningRound, ""},
		{"dismiss all stale candidates", h.DismissAllStaleCandidates, ""},
	}
	for _, action := range []string{
		"dispatch", "undispatch", "archive", "unarchive", "validate", "stale",
		"unstale", "dismiss-stale", "force-complete", "migrate",
	} {
		routes = append(routes, route{action + " a spec", h.SpecTransition, `{"action":"` + action + `"}`})
	}
	for _, r := range routes {
		t.Run(r.name, func(t *testing.T) {
			wantResponse(t, call(r.fn, outsider, r.body), http.StatusForbidden, `"code":"workspace_hidden"`)
			if rec := call(r.fn, member, r.body); rec.Code == http.StatusForbidden {
				t.Errorf("a member of the organization is refused too: %s", rec.Body.String())
			}
		})
	}

	if err := cs.AppendMessage(agentsession.Message{Role: "user", Content: "private"}); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, call(h.GetAgentMessages, member, ""), http.StatusOK, "private")
	if got := strings.TrimSpace(call(h.GetAgentMessages, outsider, "").Body.String()); got != "[]" {
		t.Errorf("messages for an outsider = %s, want none", got)
	}
	threads := decodeResponse[map[string]any](t, call(h.ListAgentSessions, outsider, ""))
	if list, ok := threads["threads"].([]any); !ok || len(list) != 0 || threads["active_id"] != "" {
		t.Errorf("threads for an outsider = %v, want none", threads)
	}
}
