// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// firstBytes is the answer to a request that ends with the first bytes of it, so
// that a stream which opens does not keep the test waiting.
type firstBytes struct {
	*httptest.ResponseRecorder
	end context.CancelFunc
}

func (w firstBytes) Write(p []byte) (int, error) {
	defer w.end()
	return w.ResponseRecorder.Write(p)
}

func (w firstBytes) Flush() {
	defer w.end()
	w.ResponseRecorder.Flush()
}

// aboutWorkspace returns the address of a route for one workspace, and false for
// a route that is about none. There is no task, routine or chat with the id in
// it.
func aboutWorkspace(route apicontract.Route, org, id string) (string, bool) {
	if action, ok := strings.CutPrefix(route.Pattern, "/api/workspaces/{id}"); ok {
		return "/api/workspaces/" + id + action, true
	}
	fill := strings.NewReplacer("{org}", org, "{workspace}", id, "{id}", "8d2b6f0e-6c0f-4a51-9d0a-3f2f7f0f7f01", "{filename}", "turn-0001.json")
	return fill.Replace(route.Pattern), strings.HasPrefix(route.Pattern, apicontract.InWorkspace)
}

// orgInAddress is the organization in the addresses that the console of a person
// asks for.
func orgInAddress(who *auth.Identity) string {
	if who == nil {
		return "local"
	}
	return cmp.Or(who.OrgID, "personal")
}

// TestRoutes_WorkspaceOfOthers asks every route about a workspace, to read and
// to write, as the people who may see it and as people who may not. The second
// even administer the server, and get the answer for a workspace that does not
// exist, whichever organization the address names.
func TestRoutes_WorkspaceOfOthers(t *testing.T) {
	person := func(sub, org string) *auth.Identity {
		return &auth.Identity{Sub: sub, OrgID: org, Administrator: true}
	}
	dir := t.TempDir()
	m := workspacetest.Manager(t, dir)
	r := runner.NewRunner(nil, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees"), WorkspaceManager: m})
	t.Cleanup(r.Shutdown)
	h := newHandler(t, m, r, dir)
	e := New(h, calendar.NewBook(t.TempDir()))
	e.account.provider = &fakeAuthProvider{}
	mux := e.Routes(metrics.NewRegistry(), IndexViewData{}, edgetest.Docs(), nil)
	ask := func(who *auth.Identity, method, target string) (int, string) {
		ctx, end := context.WithTimeout(t.Context(), 5*time.Second)
		defer end()
		if who != nil {
			ctx = auth.WithIdentity(ctx, who)
		}
		w := firstBytes{httptest.NewRecorder(), end}
		mux.ServeHTTP(w, httptest.NewRequestWithContext(ctx, method, target, strings.NewReader("{}")))
		return w.Code, w.Body.String()
	}
	const notFound = `"code":"workspace_not_found"`

	for name, tc := range map[string]struct {
		owner   *workspace.Principal
		in, out []*auth.Identity
	}{
		"of a person": {
			owner: &workspace.Principal{Sub: "alice"},
			in:    []*auth.Identity{person("alice", "")},
			out:   []*auth.Identity{person("bob", ""), person("alice", "acme")},
		},
		"of an organization": {
			owner: &workspace.Principal{Sub: "alice", OrgID: "acme"},
			in:    []*auth.Identity{person("alice", "acme"), person("bob", "acme")},
			out:   []*auth.Identity{person("alice", ""), person("bob", "other")},
		},
		"of nobody": { // from before there were accounts
			in:  []*auth.Identity{nil, person("alice", "")},
			out: []*auth.Identity{person("alice", "acme")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ws, err := m.Create("a secret project", []string{t.TempDir()}, tc.owner)
			if err != nil {
				t.Fatal(err)
			}
			for _, route := range apicontract.Routes {
				if _, about := aboutWorkspace(route, "", ""); !about {
					continue
				}
				for _, who := range tc.out {
					for _, org := range []string{orgInAddress(who), orgInAddress(tc.in[0])} {
						target, _ := aboutWorkspace(route, org, ws.ID)
						nowhere, _ := aboutWorkspace(route, org, "none")
						code, body := ask(who, route.Method, target)
						_, want := ask(who, route.Method, nowhere)
						if code != http.StatusNotFound || !strings.Contains(body, notFound) || body != want {
							t.Errorf("%s %s answers %s of %q with %d %s, want 404 and %s", route.Method, target, who.Sub, who.OrgID, code, body, want)
						}
					}
				}
				if route.Name == "DeleteWorkspace" {
					continue // it is asked last
				}
				for _, who := range tc.in {
					target, _ := aboutWorkspace(route, orgInAddress(who), ws.ID)
					if code, body := ask(who, route.Method, target); strings.Contains(body, notFound) {
						t.Errorf("%s %s answers somebody who may see the workspace with %d %s", route.Method, target, code, body)
					}
				}
			}
			if code, body := ask(tc.in[0], http.MethodDelete, "/api/workspaces/"+ws.ID); code/100 != 2 {
				t.Errorf("the workspace cannot be deleted by who may see it: %d %s", code, body)
			}
		})
	}
}
