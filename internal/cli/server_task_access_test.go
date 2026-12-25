// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace"
)

// asker returns how a person asks the server. An empty name is nobody.
func asker(t *testing.T, h *handler.Handler) func(who, method, target, body string) *httptest.ResponseRecorder {
	mux := BuildMux(h, metrics.NewRegistry(), IndexViewData{}, testDocsFS(), nil, false)
	return func(who, method, target, body string) *httptest.ResponseRecorder {
		// A stream that opens against the rule ends with the context.
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if who != "" {
			ctx = auth.WithIdentity(ctx, &authkit.Identity{Sub: who})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequestWithContext(ctx, method, target, strings.NewReader(body)))
		return w
	}
}

// TestBuildMux_TaskOfAnotherPerson asks every route that is about one task for a
// task, a routine or a chat of somebody else. Each answers as if there were
// none. A new route under one of the prefixes has to be put into one of the two
// lists.
func TestBuildMux_TaskOfAnotherPerson(t *testing.T) {
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	create := func(o store.TaskCreateOptions) string {
		task, err := s.CreateTaskWithOptions(t.Context(), o)
		if err != nil {
			t.Fatal(err)
		}
		return task.ID.String()
	}
	theirs := create(store.TaskCreateOptions{Prompt: "a secret plan", CreatedBy: "alice"})
	routine := create(store.TaskCreateOptions{
		Prompt: "a secret routine", CreatedBy: "alice", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600,
	})
	mine := create(store.TaskCreateOptions{Prompt: "my own plan", CreatedBy: "bob"})

	session := agentsession.New(agentsession.Config{Fingerprint: "open", ConfigDir: dir})
	chats := session.Sessions()
	chat, err := chats.Create("a secret chat", agentsession.ResumeInfo{FocusedTask: theirs})
	if err != nil {
		t.Fatal(err)
	}
	messages, err := chats.Store(chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := messages.AppendMessage(agentsession.Message{Role: "user", Content: "a secret message"}); err != nil {
		t.Fatal(err)
	}
	// The agent answers in the chat, which gives its live output something to show.
	turn, free := session.Begin(chat.ID)
	if !free {
		t.Fatal("the agent is busy")
	}
	t.Cleanup(turn.End)

	if err := workspace.SaveGroups(dir, []workspace.Workspace{{Folders: []string{dir}}}); err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	h := handler.NewHandler(s, r, dir, []string{dir}, nil)
	h.Board().SetAgentSession(session)
	ask := asker(t, h)

	// What a route is asked with, where its address does not say it all, and
	// what it answers. The answer of a route that is left out here is
	// task_not_found.
	type request struct{ query, body, want string }
	const (
		noTask    = `"code":"task_not_found"`
		noChat    = `"code":"chat_not_found"`
		noRoutine = `"code":"routine_not_found"`
	)
	about := map[string]request{
		"MoveTask":       {body: `{"after":null}`},
		"UpdateTask":     {body: `{"tags":["x"]}`},
		"SubmitFeedback": {body: `{"message":"go on"}`},
		"TaskPRComment":  {body: `{"body":"done"}`},

		"UpdateRoutine":         {body: `{"title":"x"}`, want: noRoutine},
		"UpdateRoutineSchedule": {body: `{"enabled":false}`, want: noRoutine},
		"TriggerRoutine":        {want: noRoutine},

		"CreateTask":       {body: `{"prompt":"x","depends_on":["` + theirs + `"]}`, want: `"code":"task_dependency_unknown"`},
		"BatchCreateTasks": {body: `{"tasks":[{"prompt":"x","depends_on_refs":["` + theirs + `"]}]}`, want: `"code":"task_dependency_unknown"`},
		"ArchiveAllDone":   {body: `{"ids":["` + theirs + `"]}`, want: `"archived":[]`},
		"UnarchiveTasks":   {body: `{"ids":["` + theirs + `"]}`, want: `"unarchived":[]`},

		"CreateAgentSession":    {body: `{"focused_task":"` + theirs + `"}`},
		"PatchAgentSession":     {body: `{"name":"x"}`, want: noChat},
		"DeleteAgentSession":    {want: noChat},
		"GetAgentMessages":      {query: "?thread=" + chat.ID, want: "[]"},
		"SendAgentMessage":      {body: `{"message":"x","thread":"` + chat.ID + `"}`, want: noChat},
		"ClearAgentMessages":    {query: "?thread=" + chat.ID, want: noChat},
		"StreamAgentMessages":   {query: "?thread=" + chat.ID, want: ""},
		"InterruptAgentMessage": {query: "?thread=" + chat.ID, want: `"code":"chat_not_running"`},
		"UndoPlanningRound":     {query: "?thread=" + chat.ID, want: noChat},
		"UpdateTaskPromptTool":  {body: `{"task_id":"` + theirs + `","thread_id":"` + chat.ID + `","prompt":"x"}`},
	}
	// These name no task. TestBuildMux_TasksOfAnotherPerson asks the lists of tasks.
	withoutTask := []string{
		"ListTasks", "StreamTasks", "SearchTasks", "ListDeletedTasks", "ListTasksBehind", "ListTaskPulls", "ListSummaries",
		"GenerateMissingTitles", "GenerateMissingOversight",
		"ListRoutines", "CreateRoutine",
		"ListAgentSessions", "GetAgentSessionStatus", "StartAgentSession", "StopAgentSession", "GetAgentCommands",
	}

	for _, route := range apicontract.Routes {
		if !slices.ContainsFunc([]string{"/api/tasks", "/api/routines", "/api/agent"}, func(prefix string) bool {
			return route.Pattern == prefix || strings.HasPrefix(route.Pattern, prefix+"/")
		}) || slices.Contains(withoutTask, route.Name) {
			continue
		}
		id := theirs
		switch {
		case strings.HasPrefix(route.Pattern, "/api/routines/"):
			id = routine
		case strings.HasPrefix(route.Pattern, "/api/agent/sessions/"):
			id = chat.ID
		}
		req, special := about[route.Name]
		if !special && !strings.HasPrefix(route.Pattern, "/api/tasks/{id}") {
			t.Errorf("%s is in neither list of this test", route.Name)
			continue
		}
		if req.want == "" && route.Name != "StreamAgentMessages" {
			req.want = noTask
		}
		target := strings.NewReplacer("{id}", id, "{filename}", "turn-0001.json").Replace(route.Pattern) + req.query
		w := ask("bob", route.Method, target, req.body)
		got := w.Body.String()
		if !strings.Contains(got, req.want) || strings.Contains(got, "secret") || (req.want == "" && w.Code != http.StatusNoContent) {
			t.Errorf("%s answers %d %s, want %s", route.Name, w.Code, got, req.want)
		}
	}

	// A task cannot be put behind somebody else's, or wait for it.
	for _, req := range []struct{ method, path, body, want string }{
		{http.MethodPost, "/move", `{"after":"` + theirs + `"}`, "task_move_after_gone"},
		{http.MethodPatch, "", `{"depends_on":["` + theirs + `"]}`, "task_dependency_unknown"},
	} {
		if got := ask("bob", req.method, "/api/tasks/"+mine+req.path, req.body).Body.String(); !strings.Contains(got, req.want) {
			t.Errorf("%s %s answers %s, want %s", req.method, req.path, got, req.want)
		}
	}
	// The lists leave them out, and their owner still has them all.
	for _, list := range []string{"/api/routines", "/api/agent/sessions", "/api/agent/messages?thread=" + chat.ID, "/api/tasks/" + theirs} {
		if got := ask("bob", http.MethodGet, list, "").Body.String(); strings.Contains(got, "secret") {
			t.Errorf("GET %s shows %s", list, got)
		}
		if got := ask("alice", http.MethodGet, list, "").Body.String(); !strings.Contains(got, "secret") {
			t.Errorf("GET %s hides from the owner what is theirs: %s", list, got)
		}
	}
}
