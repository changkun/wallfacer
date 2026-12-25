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
	"testing"

	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// A task that fails while its person looks elsewhere reaches the page that they have
// open.
func TestNeedReachesAnOpenPage(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	bin := t.TempDir() // no agent can be found
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Skipf("the folder for commands cannot be made: %v", err)
	}
	t.Setenv("PATH", bin)

	s := newWorkspaceServer(t)
	_, task := s.add("parser", store.TaskStatusBacklog)
	s.start()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer key-1")
		s.sc.Srv.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	ask(t, http.MethodPut, srv.URL+"/api/env", map[string]any{"notify_waiting": true}, nil)
	said := listenTo(t, srv.URL+"/api/notices/stream", "notice")
	ask(t, http.MethodPatch, srv.URL+task, map[string]any{"status": "in_progress"}, nil)

	var n notice.Notice
	if err := json.Unmarshal(said(), &n, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	id, folder := filepath.Base(task), filepath.Base(s.list[0].Folders[0])
	if n.Title != "build it" || n.Text != "The task failed · "+folder || n.Path != "/board?task="+id || n.Workspace != "parser" {
		t.Errorf("the person is told %+v", n)
	}
}
