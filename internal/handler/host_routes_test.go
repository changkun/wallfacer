// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"latere.ai/x/pkg/authkit/oidc"
)

// TestHostRoute_PickFolder runs a stand-in for the platform's folder dialog. A
// chosen folder is returned, and a dialog closed without a choice is reported
// as cancelled. Without a dialog program the request is not supported.
func TestHostRoute_PickFolder(t *testing.T) {
	program, ok := map[string]string{"darwin": "osascript", "linux": "zenity"}[runtime.GOOS]
	h := newTestHandler(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin) // only the stand-in can be found
	pick := func() *httptest.ResponseRecorder {
		return callRoute(t, h.PickFolder, http.MethodPost, "/api/workspaces/pick-folder", "")
	}
	wantResponse(t, pick(), http.StatusNotImplemented, "native folder picker not")
	if !ok {
		t.Skip("no folder dialog on this platform")
	}
	for _, tc := range []struct{ name, script, want string }{
		{"a folder is chosen", "echo '/work/my repo'", `"path":"/work/my repo"`},
		{"the dialog is closed", "exit 1", `"cancelled":true`},
		{"nothing is chosen", "echo", `"cancelled":true`},
	} {
		if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\n"+tc.script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Run(tc.name, func(t *testing.T) { wantResponse(t, pick(), http.StatusOK, tc.want) })
	}
}

// TestHostRoute_SwitchOrgFailures keeps the person signed in when the switch
// cannot be made.
func TestHostRoute_SwitchOrgFailures(t *testing.T) {
	const target, body = "/api/me/switch-org", `{"org_id":"org-a"}`
	signedIn := &fakeAuthClientWithSession{sess: &oidc.Session{AccessToken: "tok"}}
	switchOrg := func(h *Handler, body string) *httptest.ResponseRecorder {
		return callRoute(t, h.SwitchOrg, http.MethodPost, target, body)
	}

	h := newTestHandler(t)
	wantResponse(t, switchOrg(h, body), http.StatusServiceUnavailable, "auth not configured")
	h.SetAuth(fakeAuthProvider{}) // signs in and keeps no session to read
	wantResponse(t, switchOrg(h, body), http.StatusServiceUnavailable, "auth not configured")
	h.SetAuth(signedIn)
	wantResponse(t, switchOrg(h, "{"), http.StatusBadRequest, "invalid JSON")

	for name, upstream := range map[string]struct {
		status int
		body   string
		text   string
	}{
		"the auth service fails":       {http.StatusInternalServerError, "down", "returned 500"},
		"the auth service sends junk":  {http.StatusOK, "<html>", "decode /me/orgs"},
		"the organization is not ours": {http.StatusOK, `[{"id":"org-b"}]`, "not a member"},
	} {
		t.Run(name, func(t *testing.T) {
			stubOrgsHTTPCapture(t, upstream.status, upstream.body)
			rec := switchOrg(h, body)
			want := http.StatusBadGateway
			if name == "the organization is not ours" {
				want = http.StatusForbidden
			}
			wantResponse(t, rec, want, upstream.text)
			if cookies := rec.Result().Cookies(); len(cookies) != 0 {
				t.Errorf("the failed switch set cookies %v", cookies)
			}
		})
	}
	t.Run("the auth service is unreachable", func(t *testing.T) {
		original := httpGet
		httpGet = func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") }
		t.Cleanup(func() { httpGet = original })
		wantResponse(t, switchOrg(h, body), http.StatusBadGateway, "connection refused")
	})
}

// TestHostRoute_WhiteboardFailures reports a whiteboard that cannot be read or
// saved and a request body that cannot be read.
func TestHostRoute_WhiteboardFailures(t *testing.T) {
	h, dir := newWhiteboardHandler(t)
	put := func(body string) *httptest.ResponseRecorder {
		return callRoute(t, h.PutWhiteboard, http.MethodPut, "/api/whiteboard", body)
	}
	wantResponse(t, put(`{"elements":[]}`), http.StatusOK, "ok")
	wantResponse(t, callWithBrokenBody(h.PutWhiteboard, http.MethodPut, "/api/whiteboard", errors.New("connection reset")), http.StatusBadRequest, "connection reset")
	wantResponse(t, callWithBrokenBody(h.PutWhiteboard, http.MethodPut, "/api/whiteboard", &http.MaxBytesError{Limit: 1}), http.StatusRequestEntityTooLarge, "request body too large")
	get := callRoute(t, h.GetWhiteboard, http.MethodGet, "/api/whiteboard", "")
	wantResponse(t, get, http.StatusOK, `{"elements":[]}`)

	replaceWithDir(t, filepath.Join(dir, "whiteboard.json"))
	if rec := callRoute(t, h.GetWhiteboard, http.MethodGet, "/api/whiteboard", ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("read status = %d, want 500", rec.Code)
	}
	if rec := put(`{}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("save status = %d, want 500", rec.Code)
	}
	replaceWithFile(t, dir)
	if rec := put(`{}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("save status without a folder = %d, want 500", rec.Code)
	}
}

// TestHostRoute_SystemPromptFailures refuses a broken body and reports an
// override that cannot be removed.
func TestHostRoute_SystemPromptFailures(t *testing.T) {
	h, _ := newTestHandlerWithPrompts(t)
	names := decodeResponse[[]systemPromptResponse](t, callRoute(t, h.ListSystemPrompts, http.MethodGet, "/api/system-prompts", ""))
	name := names[0].Name
	wantResponse(t, callRoute(t, h.UpdateSystemPrompt, http.MethodPut, "/", "{", "name", name), http.StatusBadRequest, "invalid JSON")

	replaceWithDir(t, filepath.Join(h.configDir, "prompts", name+".tmpl"))
	if rec := callRoute(t, h.DeleteSystemPrompt, http.MethodDelete, "/", "", "name", name); rec.Code != http.StatusInternalServerError {
		t.Errorf("delete status = %d, want 500: %s", rec.Code, rec.Body.String())
	}
}

// TestHostRoute_ArtifactFolders lists no artifact below hidden and dependency
// folders, and serves neither a folder nor a request without a path.
func TestHostRoute_ArtifactFolders(t *testing.T) {
	ws := t.TempDir()
	for _, path := range []string{"artifacts/a.html", "artifacts/.cache/b.html", "artifacts/node_modules/c.html", "artifacts/dir.html/d.html"} {
		writeTestSpec(t, ws, path, "<p>page</p>")
	}
	h := newStaticWorkspaceHandler(t, []string{ws})
	list := decodeResponse[struct {
		Artifacts []ArtifactInfo `json:"artifacts"`
	}](t, callRoute(t, h.ListArtifacts, http.MethodGet, "/api/artifacts", ""))
	got := map[string]bool{}
	for _, a := range list.Artifacts {
		got[a.Path] = true
	}
	if len(got) != 2 || !got["a.html"] || !got["dir.html/d.html"] {
		t.Errorf("listed %v, want a.html and dir.html/d.html", got)
	}
	for _, path := range []string{"", "dir.html"} {
		wantResponse(t, serveArtifact(t, h, path), http.StatusNotFound, "")
	}
}
