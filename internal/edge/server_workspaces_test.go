// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	boards "latere.ai/x/wallfacer/internal/teamboard/client"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
)

// A server serves many workspaces at once, and opens each when it is needed. The
// tests below hold the one opened last to the same treatment as the first.

const workspaceTestSpec = "specs/local/feature.md"

const workspaceTestSpecBody = `---
title: Feature
status: validated
depends_on: []
affects: []
effort: small
created: 2026-01-01
updated: 2026-01-01
author: test
dispatched_task_id: null
---

# Feature

Body.
`

// workspaceServer is a server whose config folder a test fills before it starts.
type workspaceServer struct {
	t         *testing.T
	configDir string
	list      []workspace.Workspace
	env       string // more lines of the env file
	sc        *ServerComponents
}

func newWorkspaceServer(t *testing.T) *workspaceServer {
	return &workspaceServer{t: t, configDir: t.TempDir()}
}

// add adds a workspace whose folder holds one validated spec, with a task in this
// status that was dispatched from the spec, and returns its folder and
// the address of the task.
func (s *workspaceServer) add(id string, status store.TaskStatus) (folder, task string) {
	s.t.Helper()
	folder = s.t.TempDir()
	writeFile(s.t, filepath.Join(folder, workspaceTestSpec), workspaceTestSpecBody)
	s.list = append(s.list, workspace.Workspace{ID: id, Folders: []string{folder}, DataKey: "tasks-" + id})
	st, err := storetest.NewFileStore(s.t, filepath.Join(s.configDir, "data", "tasks-"+id))
	if err != nil {
		s.t.Fatal(err)
	}
	defer st.Close()
	made, err := st.CreateTaskWithOptions(s.t.Context(), store.TaskCreateOptions{Prompt: "build it", SpecSourcePath: workspaceTestSpec})
	if err != nil {
		s.t.Fatal(err)
	}
	if err := st.ForceUpdateTaskStatus(s.t.Context(), made.ID, status); err != nil {
		s.t.Fatal(err)
	}
	return folder, "/api/o/local/w/" + id + "/tasks/" + made.ID.String()
}

func (s *workspaceServer) start() {
	s.t.Helper()
	sc, err := s.tryStart()
	if err != nil {
		s.t.Fatalf("start the server: %v", err)
	}
	s.sc = sc
	s.t.Cleanup(sc.Shutdown)
}

func (s *workspaceServer) tryStart() (*ServerComponents, error) {
	s.t.Helper()
	if err := workspace.SaveGroups(s.configDir, s.list); err != nil {
		s.t.Fatal(err)
	}
	envFile := filepath.Join(s.configDir, ".env")
	if err := os.WriteFile(envFile, []byte("WALLFACER_SERVER_API_KEY=key-1\n"+s.env+"\n"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	return Start(s.configDir, ServerConfig{
		LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(s.configDir, "data"), EnvFile: envFile,
	}, testFS(s.t), testFS(s.t))
}

// kept is where this wallfacer has the server that it has joined.
func (s *workspaceServer) kept() joining.Kept { return joining.In(filepath.Join(s.configDir, ".env")) }

func (s *workspaceServer) workspaces() ([]workspace.Workspace, error) {
	return s.list, nil
}

func (s *workspaceServer) boards() *boards.Client {
	return boards.New(func() (joining.Server, string, bool) {
		all, err := s.kept().Memberships()
		if err != nil || len(all) == 0 {
			s.t.Errorf("joined %v, %v", all, err)
			return "", "", false
		}
		token, err := s.kept().Token(all[0])
		if err != nil {
			s.t.Error(err)
		}
		return all[0].Server, token, true
	}, computer.New())
}

func (s *workspaceServer) ask(method, target string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.send(method, target, "")
}

func (s *workspaceServer) send(method, target, body string) *httptest.ResponseRecorder {
	s.t.Helper()
	req := httptest.NewRequestWithContext(s.t.Context(), method, target, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer key-1")
	w := httptest.NewRecorder()
	s.sc.Srv.Handler.ServeHTTP(w, req)
	return w
}

func (s *workspaceServer) waitForSpecStatus(folder string, want spec.Status) {
	s.t.Helper()
	testwait.For(s.t, func() bool {
		parsed, err := spectest.At(folder, spec.Usual).Parse(workspaceTestSpec) // it fails while the file is written
		return err == nil && parsed.Status == want
	})
}

func TestServer_SpecCompletesInTheWorkspaceOfTheTask(t *testing.T) {
	s := newWorkspaceServer(t)
	first, firstTask := s.add("first", store.TaskStatusWaiting)
	second, secondTask := s.add("second", store.TaskStatusWaiting)
	s.start()

	if w := s.ask(http.MethodPost, secondTask+"/done"); w.Code != http.StatusOK {
		t.Fatalf("complete a task: %d %s", w.Code, w.Body)
	}
	s.waitForSpecStatus(second, spec.StatusComplete)
	s.waitForSpecStatus(first, spec.StatusValidated)
	if w := s.ask(http.MethodPost, firstTask+"/done"); w.Code != http.StatusOK {
		t.Fatalf("complete a task: %d %s", w.Code, w.Body)
	}
	s.waitForSpecStatus(first, spec.StatusComplete)
}

// A crash leaves a running task marked in_progress in whichever workspace it
// belongs to, and nothing but recovery moves it on.
func TestServer_RecoversInterruptedTasksInEveryWorkspace(t *testing.T) {
	s := newWorkspaceServer(t)
	_, first := s.add("first", store.TaskStatusInProgress)
	_, second := s.add("second", store.TaskStatusInProgress)
	s.start()
	for _, task := range []string{first, second} {
		if w := s.ask(http.MethodGet, task); !strings.Contains(w.Body.String(), `"status":"waiting"`) {
			t.Errorf("after the restart the task is %s, want it waiting", w.Body)
		}
	}
}
