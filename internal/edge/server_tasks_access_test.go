// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// workingRunner has an agent and a job in the background that work on a task.
type workingRunner struct {
	*runner.Runner
	task string
}

func (r workingRunner) ListProcesses() ([]executor.Process, error) {
	return []executor.Process{{TaskID: r.task, Name: "wallfacer-secret", State: "running"}}, nil
}

func (r workingRunner) PendingGoroutines() []string { return []string{"run:" + r.task[:8]} }

// TestRoutes_TasksOfAnotherPerson asks every route that answers about many
// tasks at once. The owner of the tasks and a caller who is not signed in find
// them in the answer, and somebody else does not. A new route that is read has
// to be put into one of the two lists.
func TestRoutes_TasksOfAnotherPerson(t *testing.T) {
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	create := func(o store.TaskCreateOptions) uuid.UUID {
		t.Helper()
		task, err := s.CreateTaskWithOptions(t.Context(), o)
		must(err)
		return task.ID
	}
	secret := func(status store.TaskStatus) uuid.UUID {
		t.Helper()
		id := create(store.TaskCreateOptions{Prompt: "a secret plan", CreatedBy: "alice"})
		must(s.ForceUpdateTaskStatus(t.Context(), id, status))
		return id
	}
	waiting, done, deleted := secret(store.TaskStatusWaiting), secret(store.TaskStatusDone), secret(store.TaskStatusDone)
	archived := secret(store.TaskStatusDone)
	must(s.SetTaskArchived(t.Context(), archived, true))
	must(s.SaveSummary(done, store.TaskSummary{TaskID: done, Title: "a secret title"}))
	must(s.SaveSummary(deleted, store.TaskSummary{TaskID: deleted, Title: "a secret title"}))
	must(s.AccumulateSubAgentUsage(t.Context(), done, store.SandboxActivityImplementation, store.TaskUsage{InputTokens: 4711, CostUSD: 1}))
	must(s.InsertEvent(t.Context(), done, store.EventTypeSpanStart, store.SpanData{Phase: "secret_phase", Label: "x"}))
	must(s.InsertEvent(t.Context(), done, store.EventTypeSpanEnd, store.SpanData{Phase: "secret_phase", Label: "x"}))
	must(s.DeleteTask(t.Context(), deleted, "not needed"))
	routine := create(store.TaskCreateOptions{
		Prompt: "a secret routine", CreatedBy: "alice", Kind: store.TaskKindRoutine, RoutineIntervalSeconds: 3600, RoutineEnabled: true,
	})
	mine := create(store.TaskCreateOptions{Prompt: "my own plan", CreatedBy: "bob"})

	must(os.MkdirAll(filepath.Join(dir, "worktrees", waiting.String()), 0o755))
	r := runner.NewRunner(s, runner.RunnerConfig{EnvFile: filepath.Join(dir, ".env"), WorktreesDir: filepath.Join(dir, "worktrees")})
	h := newHandler(t, workspacetest.One(t, dir, s), workingRunner{r, waiting.String()}, dir)
	ask := asker(t, h)
	ask("alice", http.MethodGet, apicontract.InWorkspace, "") // what is about all open workspaces has this one from now on

	today := url.Values{"from": {time.Now().Format(time.RFC3339)}, "to": {time.Now().AddDate(0, 0, 1).Format(time.RFC3339)}}
	// What a route is asked with, and what of the tasks its answer holds.
	type request struct{ query, holds string }
	aboutTasks := map[string]request{
		"ListTasks":           {holds: waiting.String()},
		"ListArchivedTasks":   {holds: archived.String()},
		"ListDeletedTasks":    {holds: deleted.String()},
		"SearchTasks":         {query: "?q=secret", holds: waiting.String()},
		"ListSummaries":       {holds: deleted.String()},
		"ListRoutines":        {holds: routine.String()},
		"ListRoutineRuns":     {query: "?" + today.Encode(), holds: routine.String()},
		"GetGraph":            {holds: waiting.String()},
		"GetUsageStats":       {query: "?days=0", holds: "4711"},
		"GetStats":            {query: "?days=0", holds: done.String()},
		"Health":              {holds: waiting.String()},
		"GetSpanStats":        {holds: "secret_phase"},
		"GetRuntimeStatus":    {holds: "run:" + waiting.String()[:8]},
		"BoardManifest":       {holds: waiting.String()},
		"GetStorage":          {holds: waiting.String()},
		"ExplorerTaskPrompts": {holds: routine.String()},
	}
	// These answer about tasks too and have a test of their own.
	elsewhere := map[string]string{
		"StreamTasks":         "TestTaskStream_OfAnotherPersonIsHidden",
		"OpenLive":            "TestLive_AsksAsTheOneWhoOpenedTheConnection",
		"ListTasksBehind":     "TestTasksBehind",
		"ListTaskSizes":       "TestTaskSizes",
		"ListTasksToLookAt":   "TestLook_ListsTheTasksThatThePersonSees",
		"GetDay":              "TestDay_OfAnotherPersonIsHidden",
		"GetWall":             "TestWall_OfAnotherPersonIsHidden",
		"PreviewOutput":       "TestPreviewsOfTasksThatTheViewerSees",
		"GetShipping":         "TestShippingPage_TasksOfAnotherPersonAreHidden",
		"GetShippingChanges":  "TestShippingPage_TasksOfAnotherPersonAreHidden",
		"GetCommit":           "TestCommit_NamesTheTasksThatThePersonSees",
		"ListIssues":          "TestIssues_NameTheTaskThatIsForThem",
		"ListComments":        "TestComments_OfAHiddenTask",
		"GetProduction":       "TestProduction_TasksOfAnotherPersonAreHidden",
		"GetProductionError":  "TestProduction_TasksOfAnotherPersonAreHidden",
		"ListAgentSessions":   "TestRoutes_TaskOfAnotherPerson",
		"GetAgentMessages":    "TestRoutes_TaskOfAnotherPerson",
		"StreamAgentMessages": "TestRoutes_TaskOfAnotherPerson",
		"ServeChatFile":       "TestRoutes_TaskOfAnotherPerson",
	}
	withoutTasks := []string{
		"GetFiles", "GetConfig", "ListWorkspaces", "GetWorkspace",
		"ListAgents", "GetAgent", "ListFlows", "GetFlow", "ListDefinitionProblems",
		"GetSpecTree", "SpecTreeStream", "StaleCandidates", "StreamComments", "ListOrganizations",
		"ListProjects", "ListNotes", "GetNote", "GetNoteTranscript", "PlayNoteSound", "ListPages", "ServePage", "ListDocs", "GetDoc", "SearchDocs", "ServeDocAsset",
		"HandleTerminalWS", "GetAgentSessionStatus", "GetAgentCommands", "GetChatStarts",
		"GetRecord", // which has what git says to whoever has the repository
		"FindPrograms", "GetIssueText", "GetShippingProposals", "GetRuleHolders", "ReleaseRuns", "ShippingChecks", "ShippingCheckLog", "ShippingReviews", "PullToReview", "PullReading",
		"GetEnvConfig", "ListSystemPrompts", "GetSystemPrompt", "ListDrawings", "GetDrawing",
		"GitStatus", "GitStatusStream", "GitBranches", "GetLineQuestions",
		"ExplorerTree", "ExplorerStream", "ExplorerReadFile", "ExplorerFileStream", "ServeWaitingFile",
		"ListTeamBoards", "GetTeamTask", "ServeTeamFile", // which are at the server of the team
		"GetSchedule", "SearchSchedule", "StreamSchedule", "GetEvent", "StreamNotices",
		"SignInStatus", "Login", "Callback", "Logout", "LogoutNotify", "AuthMe", "AuthOrgs", "AuthDevicePoll", "GitHubConnection", "LinearConnection", "ListLinearTeams", "GetCalendars", "GetSpeech", "GetBackup", "SlackConnection", "ListDevices",
	}

	for _, route := range apicontract.Routes {
		if route.Method != http.MethodGet || strings.HasPrefix(route.Pattern, apicontract.InWorkspace+"/tasks/{id}") ||
			slices.Contains(withoutTasks, route.Name) || elsewhere[route.Name] != "" {
			continue
		}
		req, ok := aboutTasks[route.Name]
		if !ok {
			t.Errorf("%s is in no list of this test", route.Name)
			continue
		}
		// The owner asks first, so that an answer that is kept is theirs.
		for _, who := range []string{"alice", "", "bob"} {
			w := ask(who, route.Method, route.Pattern+req.query, "")
			got := w.Body.String()
			if w.Code != http.StatusOK {
				t.Errorf("%s answers %q with %d %s", route.Name, who, w.Code, got)
			}
			if who != "bob" {
				if !strings.Contains(got, req.holds) {
					t.Errorf("%s hides %s from %q: %s", route.Name, req.holds, who, got)
				}
				continue
			}
			for _, hidden := range []string{req.holds, "secret", waiting.String()[:8], done.String()[:8], deleted.String()[:8], routine.String()[:8]} {
				if strings.Contains(got, hidden) {
					t.Errorf("%s shows %s to somebody else: %s", route.Name, hidden, got)
				}
			}
		}
	}

	// The board of a task holds what its caller may see.
	if got := ask("bob", http.MethodGet, apicontract.InWorkspace+"/tasks/"+mine.String()+"/board", "").Body.String(); strings.Contains(got, "secret") || !strings.Contains(got, mine.String()) {
		t.Errorf("the board of the own task is %s", got)
	}

	// Whoever is not signed in uses this computer, and the health hides nothing
	// from them.
	if got := ask("", http.MethodGet, "/api/debug/health", "").Body.String(); !strings.Contains(got, waiting.String()) || !strings.Contains(got, `"count":1`) {
		t.Errorf("the health of the own computer is %s", got)
	}
}
