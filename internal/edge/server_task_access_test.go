// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/edge/edgetest"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// asker returns how a person asks the server. An empty name is nobody. A target
// that is an address or pattern in a workspace asks for the workspace of
// [workspacetest.One].
func asker(t *testing.T, h *handler.Handler) func(who, method, target, body string) *httptest.ResponseRecorder {
	mux := New(h, emptyBook(t)).Routes(metrics.NewRegistry(), IndexViewData{}, edgetest.Docs(), nil)
	return func(who, method, target, body string) *httptest.ResponseRecorder {
		// A stream that opens against the rule ends with the context.
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		org := "local"
		if who != "" {
			ctx = auth.WithIdentity(ctx, &auth.Identity{Sub: who})
			org = "personal"
		}
		target = strings.NewReplacer("{org}", org, "{workspace}", workspacetest.ID).Replace(target)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequestWithContext(ctx, method, target, strings.NewReader(body)))
		return w
	}
}

// chattingRunner has an agent of the test answer in the chats.
type chattingRunner struct {
	*runner.Runner
	agent executor.Backend
}

func (r chattingRunner) SandboxBackend() executor.Backend { return r.agent }

// busyAgent is a backend whose agent runs until done is closed.
type busyAgent struct {
	executor.Backend
	started, done chan struct{}
}

func (b busyAgent) Launch(context.Context, executor.Spec) (executor.Handle, error) {
	close(b.started)
	<-b.done
	return nil, errors.New("the agent has ended")
}

// TestRoutes_TaskOfAnotherPerson asks every route that is about one task for a
// task, a routine or a chat of somebody else. Each answers as if there were
// none. A new route under one of the prefixes has to be put into one of the two
// lists.
func TestRoutes_TaskOfAnotherPerson(t *testing.T) {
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

	r := runner.NewRunner(s, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	agent := busyAgent{started: make(chan struct{}), done: make(chan struct{})}
	h := newHandler(t, workspacetest.One(t, dir, s, dir), chattingRunner{r, agent}, dir)
	t.Cleanup(sync.OnceFunc(func() { close(agent.done) })) // before the handler closes
	ask := asker(t, h)

	var chat struct {
		ID string `json:"id"`
	}
	made := ask("alice", http.MethodPost, apicontract.InWorkspace+"/agent/sessions", `{"name":"a secret chat","focused_task":"`+theirs+`"}`)
	if err := json.Unmarshal(made.Body.Bytes(), &chat, jsonopt.Read); err != nil || chat.ID == "" {
		t.Fatalf("create a chat: %d %s", made.Code, made.Body)
	}
	// The agent answers in the chat, which gives its live output something to show.
	if w := ask("alice", http.MethodPost, apicontract.InWorkspace+"/agent/messages", `{"message":"a secret message","thread":"`+chat.ID+`"}`); w.Code != http.StatusAccepted {
		t.Fatalf("write in the chat: %d %s", w.Code, w.Body)
	}
	testwait.Closed(t, agent.started)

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
		"TakeChatMessageBack":   {want: noChat},
		"ServeChatFile":         {want: noChat},
		"GetAgentMessages":      {query: "?thread=" + chat.ID, want: "[]"},
		"SendAgentMessage":      {body: `{"message":"x","thread":"` + chat.ID + `"}`, want: noChat},
		"ClearAgentMessages":    {query: "?thread=" + chat.ID, want: noChat},
		"StreamAgentMessages":   {query: "?thread=" + chat.ID, want: ""},
		"InterruptAgentMessage": {query: "?thread=" + chat.ID, want: `"code":"chat_not_running"`},
		"UndoPlanningRound":     {query: "?thread=" + chat.ID, want: noChat},
		"UpdateTaskPromptTool":  {body: `{"task_id":"` + theirs + `","thread_id":"` + chat.ID + `","prompt":"x"}`},
	}
	// These name no task. TestRoutes_TasksOfAnotherPerson asks the lists of tasks.
	withoutTask := []string{
		"ListTasks", "StreamTasks", "SearchTasks", "ListArchivedTasks", "ListDeletedTasks", "ListTasksBehind", "ListTaskSizes", "ListTasksToLookAt", "ListSummaries", "GetWall",
		"GenerateMissingTitles", "GenerateMissingOversight",
		"ListRoutines", "ListRoutineRuns", "CreateRoutine",
		"ListAgentSessions", "GetAgentSessionStatus", "StartAgentSession", "StopAgentSession", "GetAgentCommands", "GetChatStarts",
	}

	for _, route := range apicontract.Routes {
		if !slices.ContainsFunc([]string{"/tasks", "/routines", "/agent"}, func(about string) bool {
			prefix := apicontract.InWorkspace + about
			return route.Pattern == prefix || strings.HasPrefix(route.Pattern, prefix+"/")
		}) || slices.Contains(withoutTask, route.Name) {
			continue
		}
		id := theirs
		switch {
		case strings.HasPrefix(route.Pattern, apicontract.InWorkspace+"/routines/"):
			id = routine
		case strings.HasPrefix(route.Pattern, apicontract.InWorkspace+"/agent/sessions/"):
			id = chat.ID
		}
		req, special := about[route.Name]
		if !special && !strings.HasPrefix(route.Pattern, apicontract.InWorkspace+"/tasks/{id}") {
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
		if got := ask("bob", req.method, apicontract.InWorkspace+"/tasks/"+mine+req.path, req.body).Body.String(); !strings.Contains(got, req.want) {
			t.Errorf("%s %s answers %s, want %s", req.method, req.path, got, req.want)
		}
	}
	// The lists leave them out, and their owner still has them all.
	for _, list := range []string{"/routines", "/agent/sessions", "/agent/messages?thread=" + chat.ID, "/tasks/" + theirs} {
		if got := ask("bob", http.MethodGet, apicontract.InWorkspace+list, "").Body.String(); strings.Contains(got, "secret") {
			t.Errorf("GET %s shows %s", list, got)
		}
		if got := ask("alice", http.MethodGet, apicontract.InWorkspace+list, "").Body.String(); !strings.Contains(got, "secret") {
			t.Errorf("GET %s hides from the owner what is theirs: %s", list, got)
		}
	}
}
