// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// withoutAgents hides the programs of all agents from the server.
func withoutAgents(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	bin := filepath.Dir(git)
	if runtime.GOOS != "windows" { // There, git finds its own parts beside itself only.
		bin = t.TempDir()
		if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

// open starts the server and lets every request in.
func (s *workspaceServer) open() *httptest.Server {
	s.t.Helper()
	s.start()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer key-1")
		s.sc.Srv.Handler.ServeHTTP(w, r)
	}))
	s.t.Cleanup(srv.Close)
	return srv
}

// A task that fails while its person looks elsewhere reaches the page that they have
// open.
func TestNeedReachesAnOpenPage(t *testing.T) {
	withoutAgents(t)
	s := newWorkspaceServer(t)
	_, task := s.add("parser", store.TaskStatusBacklog)
	srv := s.open()
	ask(t, http.MethodPut, srv.URL+"/api/env", map[string]any{"notify_waiting": true}, nil)
	said := listenTo(t, srv.URL+"/api/notices/stream", "notice")
	ask(t, http.MethodPatch, srv.URL+task, map[string]any{"status": "in_progress"}, nil)

	var n notice.Notice
	if err := json.Unmarshal(said(), &n, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	id, folder := filepath.Base(task), filepath.Base(s.list[0].Folders[0])
	if n.Title != "build it" || n.Text != "The task failed. See why and run it again · "+folder || n.Path != "/board?task="+id || n.Workspace != "parser" {
		t.Errorf("the person is told %+v", n)
	}
}
