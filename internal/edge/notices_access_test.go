// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// TestNotices_AboutTasksOfAnotherPerson has one person told of a task of their own while somebody
// else is signed in, who gets neither the notice nor its place in the list.
func TestNotices_AboutTasksOfAnotherPerson(t *testing.T) {
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	create := func(who string) uuid.UUID {
		task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "a plan", CreatedBy: who})
		if err != nil {
			t.Fatal(err)
		}
		return task.ID
	}
	ofAlice, ofBob := create("alice"), create("bob")
	r := runner.NewRunner(s, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	e := New(newHandler(t, workspacetest.One(t, dir, s), r, dir), emptyBook(t))
	e.agenda.crier = notice.NewCrier(nil)
	e.agenda.crier.Keep(notice.NewRecord(filepath.Join(dir, "notices.json")))

	// Each asks as themselves; nobody is signed in with an empty name.
	mux := routes(e)
	servers := map[string]*httptest.Server{}
	for _, who := range []string{"", "alice", "bob"} {
		servers[who] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if who != "" {
				r = r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: who}))
			}
			mux.ServeHTTP(w, r)
		}))
		t.Cleanup(servers[who].Close)
	}
	streams := map[string]func() []byte{}
	for who, srv := range servers {
		streams[who] = listenTo(t, srv.URL+"/api/notices/stream", "notice")
	}

	for _, n := range []notice.Notice{
		{Title: "of alice", Workspace: workspacetest.ID, Tasks: []uuid.UUID{ofAlice}},
		{Title: "of both", Workspace: workspacetest.ID, Tasks: []uuid.UUID{ofBob, ofAlice}},
		{Title: "of a deleted task", Workspace: workspacetest.ID, Tasks: []uuid.UUID{uuid.New()}},
		{Title: "of a workspace that is gone", Workspace: "gone"},
		{Title: "of the workspace", Workspace: workspacetest.ID},
		{Title: "of bob", Workspace: workspacetest.ID, Tasks: []uuid.UUID{ofBob}},
		{Title: "of none"},
	} {
		e.agenda.crier.Say(t.Context(), n)
	}

	for who, want := range map[string][]string{
		"":      {"of alice", "of both", "of a deleted task", "of a workspace that is gone", "of the workspace", "of bob", "of none"},
		"alice": {"of alice", "of the workspace", "of none"},
		"bob":   {"of the workspace", "of bob", "of none"},
	} {
		var told noticeList
		if status, code := ask(t, http.MethodGet, servers[who].URL+"/api/notices", nil, &told); status != http.StatusOK {
			t.Fatalf("GET /api/notices answers %q with %d %s", who, status, code)
		}
		var listed, heard []string
		for _, n := range slices.Backward(told.Notices) {
			listed = append(listed, n.Title)
		}
		for range want {
			var n notice.Notice
			if err := json.Unmarshal(streams[who](), &n, jsonopt.Read); err != nil {
				t.Fatal(err)
			}
			heard = append(heard, n.Title)
		}
		if !slices.Equal(listed, want) || !slices.Equal(heard, want) {
			t.Errorf("%q finds %q and hears %q, want %q", who, listed, heard, want)
		}
	}
}
