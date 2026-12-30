// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/builtin/modeltest"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// writeEnvFile writes lines to a temp .env file and returns its path.
func writeEnvFile(t *testing.T, lines string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	return path
}

// withBuiltIn returns a store and a runner that has the agent of Wallfacer and no other program.
// It is a process of its own here too: the test binary, see TestMain.
func withBuiltIn(t *testing.T, settings string, workspaces ...string) (*store.Store, *Runner) {
	t.Helper()
	s, r := setupRunnerWithCmd(t, workspaces, program("/no/such/agent"))
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r.envFile = writeEnvFile(t, "WALLFACER_HOST_CLAUDE_BINARY=/no/such/agent\n"+settings)
	r.backend = executor.NewHostBackend(executor.HostBackendConfig{
		AgentNice: -1, Sessions: t.TempDir(),
		Binaries: harness.Binaries{harness.BuiltIn(): self, harness.Claude: "/no/such/agent"},
	})
	return s, r
}

// notOnWindows leaves a test out where the built-in agent cannot work yet, see internal/builtin.
func notOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the built-in agent does not work on Windows yet")
	}
}

// asOwnProgram has the agent of Wallfacer chosen wherever nobody names a program, as on a computer
// where none is installed. No other test runs meanwhile, so t cannot be parallel.
func asOwnProgram(t *testing.T) {
	t.Helper()
	notOnWindows(t)
	t.Setenv("WALLFACER_OWN_PROGRAM", "1") // which fails in a parallel test
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	harness.IAm(self)
	t.Cleanup(func() { harness.IAm("") })
}

// pair gives a runner the workflow "pair" of two agents.
func pair(r *Runner) {
	r.agents = catalogOf(agents.NewRegistry(
		agents.Implementation,
		agents.Role{Slug: "ag-planner", Title: "Planner", PromptTmpl: "you plan", Capabilities: []string{agents.CapWorkspaceRead}},
		agents.Role{Slug: "ag-builder", Title: "Builder", PromptTmpl: "you build", Capabilities: []string{agents.CapWorkspaceWrite}},
	))
	r.flows = withFlows(flow.Flow{
		Slug: "pair", Name: "Pair",
		Steps: []flow.Step{{AgentSlug: "ag-planner"}, {AgentSlug: "ag-builder"}},
	})
}

// TestRun_BuiltIn checks that the work of the agent of Wallfacer is a task like every other one: it
// waits for its person, goes on with what they say, shows its steps and what it has used, and lands
// when they accept it.
func TestRun_BuiltIn(t *testing.T) {
	asOwnProgram(t)
	for name, tc := range map[string]struct {
		opts   store.TaskCreateOptions
		agents []string
		uses   []string // what the first agent does with its tools
	}{
		"one agent": {store.TaskCreateOptions{Sandbox: harness.Topos}, []string{"impl"}, []string{"tool_start Bash echo first > one.txt", "tool_end"}},
		// One that only reads has no commands, and learns that when it asks for one.
		"two": {store.TaskCreateOptions{Sandbox: harness.Topos, FlowID: "pair"}, []string{"ag-planner", "ag-builder"}, []string{"tool_end"}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := NewRepo(t)
			model := modeltest.Serve(t)
			model.Answer = modeltest.Echo
			s, r := withBuiltIn(t, "ANTHROPIC_API_KEY=test-key\nANTHROPIC_BASE_URL="+model.URL+"\n", repo)
			pair(r)
			opts := tc.opts
			opts.Prompt = "first > one.txt"
			task, err := s.CreateTaskWithOptions(t.Context(), opts)
			if err != nil {
				t.Fatal(err)
			}
			run := func() *store.Task {
				t.Helper()
				r.Run(task.ID)
				got, err := s.GetTask(t.Context(), task.ID)
				if err != nil {
					t.Fatal(err)
				}
				return got
			}

			if err := s.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
				t.Fatal(err)
			}
			got := run()
			// The model writes a file and shows nothing for it, so the last agent is asked for that.
			worked := append(slices.Clone(tc.agents), tc.agents[len(tc.agents)-1])
			if got.Status != store.TaskStatusWaiting || got.Turns != len(worked) || got.Result == nil || *got.Result != "The command ran." {
				t.Fatalf("status %s after turn %d with result %v, want the work to wait with its answer", got.Status, got.Turns, got.Result)
			}
			if _, err := os.Stat(filepath.Join(repo, "one.txt")); err == nil {
				t.Error("the work is in the repository before anybody has accepted it")
			}
			// Every agent asks the model twice. The total can already have the summary of the task,
			// which is written in the background.
			used := got.UsageBreakdown[store.SandboxActivityImplementation]
			if each := len(worked); used.InputTokens != 20*each || used.OutputTokens != 10*each {
				t.Errorf("use = %+v, want that of %d turns", used, each)
			}
			written, err := s.TurnEvents(t.Context(), task.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			var steps []string
			for e := range harness.ReadEvents(written) {
				step := string(e.Kind)
				if e.Kind == harness.KindToolCallStart {
					command, _, _ := strings.Cut(e.Tool.On(), "\n") // the model echoes the whole prompt
					step += " " + e.Tool.Name + " " + command
				}
				steps = append(steps, step)
			}
			want := slices.Concat([]string{"system_init", "used"}, tc.uses, []string{"used", "assistant", "result"})
			if !slices.Equal(steps, want) {
				t.Errorf("steps = %q, want %q", steps, want)
			}
			var took []string
			for _, step := range got.Steps {
				took = append(took, step.Agent)
				if step.Outcome != store.StepDone || step.Ended.Before(step.Started) {
					t.Errorf("%+v has not come to its end", step)
				}
			}
			if !slices.Equal(took, worked) {
				t.Errorf("%q worked, want %q", took, worked)
			}

			if _, err := s.Post(t.Context(), task.ID, store.Message{ID: uuid.New(), Text: "Go on"}); err != nil {
				t.Fatal(err)
			}
			if got = run(); got.Status != store.TaskStatusWaiting || got.Turns != len(worked)+len(tc.agents) {
				t.Fatalf("status %s after turn %d, want it to wait again", got.Status, got.Turns)
			}
			landWork(t, s, r, task.ID, store.TaskStatusDone)
			if _, err := os.Stat(filepath.Join(repo, "one.txt")); err != nil {
				t.Errorf("the accepted work is not in the repository: %v", err)
			}
		})
	}
}

// TestRun_NothingToRunOn covers tasks whose agent cannot start: the agent of Wallfacer without a
// key, for one agent and for two, and one whose program is not on this computer. No agent runs: the task fails with a sentence that says what to do, the error
// event keeps the cause in its own field, and the workspace repository is untouched.
func TestRun_NothingToRunOn(t *testing.T) {
	t.Parallel()
	const noKey = "The agent of Wallfacer needs an API key: add one in Settings › Models."

	cases := []struct {
		name     string
		opts     store.TaskCreateOptions
		category store.FailureCategory
		sentence string
		detail   string
	}{
		{"the agent of Wallfacer", store.TaskCreateOptions{Prompt: "a change > refused-marker.txt", Sandbox: harness.Topos},
			store.FailureCategoryModelCredential, noKey, ""},
		{"two agents", store.TaskCreateOptions{Prompt: "a change > refused-marker.txt", FlowID: "pair", Sandbox: harness.Topos},
			store.FailureCategoryModelCredential, noKey, ""},
		{"program not on this computer", store.TaskCreateOptions{Prompt: "change > refused-marker.txt", Sandbox: harness.Claude},
			store.FailureCategoryUnknown, "Claude Code is not at /no/such/agent, which WALLFACER_HOST_CLAUDE_BINARY names.", "there is no program at /no/such/agent"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := NewRepo(t)
			s, r := withBuiltIn(t, "WALLFACER_MAX_PARALLEL=1\n", repo)
			r.agents = catalogOf(agents.NewRegistry(
				agents.Implementation,
				agents.Role{Slug: "ag-planner", Title: "Planner", PromptTmpl: "you plan"},
				agents.Role{Slug: "ag-builder", Title: "Builder", PromptTmpl: "you build"},
			))
			r.flows = withFlows(flow.Flow{
				Slug:    "pair",
				Name:    "Pair",
				Dynamic: true,
				Steps:   []flow.Step{{AgentSlug: "ag-planner"}, {AgentSlug: "ag-builder"}},
			})
			initialHash := testrepo.Tip(t, repo, "HEAD")

			ctx := context.Background()
			task, err := s.CreateTaskWithOptions(ctx, tc.opts)
			if err != nil {
				t.Fatalf("CreateTask: %v", err)
			}
			if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
				t.Fatalf("UpdateTaskStatus: %v", err)
			}

			r.Run(task.ID)
			r.backgroundWg.Wait()
			s.WaitCompaction()

			updated, err := s.GetTask(ctx, task.ID)
			if err != nil {
				t.Fatalf("GetTask: %v", err)
			}
			if updated.Status != store.TaskStatusFailed {
				t.Errorf("status = %q, want failed", updated.Status)
			}
			if updated.FailureCategory != tc.category {
				t.Errorf("failure category = %q, want %q", updated.FailureCategory, tc.category)
			}
			if updated.Result == nil || *updated.Result != tc.sentence {
				t.Errorf("result = %q, want the fixed sentence %q", *cmp.Or(updated.Result, new("")), tc.sentence)
			}
			events, err := s.GetEvents(ctx, task.ID)
			if err != nil {
				t.Fatalf("GetEvents: %v", err)
			}
			var errEvents []map[string]string
			for _, ev := range events {
				if ev.EventType != store.EventTypeError {
					continue
				}
				var data map[string]string
				if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
					t.Fatalf("unmarshal error event: %v", err)
				}
				errEvents = append(errEvents, data)
			}
			if len(errEvents) != 1 {
				t.Fatalf("error events = %v, want exactly one", errEvents)
			}
			if errEvents[0]["error"] != tc.sentence {
				t.Errorf("error event message = %q, want %q", errEvents[0]["error"], tc.sentence)
			}
			if !strings.Contains(errEvents[0]["detail"], tc.detail) {
				t.Errorf("error event detail = %q, want %q", errEvents[0]["detail"], tc.detail)
			}
			if finalHash := testrepo.Tip(t, repo, "HEAD"); finalHash != initialHash {
				t.Errorf("default branch moved from %s to %s; a refused run must not commit", initialHash, finalHash)
			}
			if _, statErr := os.Stat(filepath.Join(repo, "refused-marker.txt")); statErr == nil {
				t.Error("refused-marker.txt exists in the workspace; a refused run must not run anything")
			}
		})
	}
}

// TestRun_StopBuiltIn checks that the agent of Wallfacer ends with its task, also in the middle
// of a question to the model.
func TestRun_StopBuiltIn(t *testing.T) {
	notOnWindows(t)
	t.Parallel()
	asked, gaveUp := make(chan struct{}, 8), make(chan struct{})
	over := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodGet { // whether the address has several makers
			return
		}
		_, _ = io.Copy(io.Discard, req.Body) // the server sees a client leave once it has read the request
		asked <- struct{}{}
		select {
		case <-req.Context().Done():
			once.Do(func() { close(gaveUp) })
		case <-over:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(over) })

	repo := NewRepo(t)
	s, r := withBuiltIn(t, "ANTHROPIC_API_KEY=test-key\nANTHROPIC_BASE_URL="+srv.URL+"\n", repo)
	task := newToposPinnedTask(t, s, "go")
	if err := s.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.RunBackground(task.ID)
	select {
	case <-asked:
	case <-time.After(20 * time.Second):
		t.Fatal("the model was not asked")
	}
	if err := s.CancelTask(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	r.StopAgents(task.ID)
	select {
	case <-gaveUp:
	case <-time.After(20 * time.Second):
		t.Fatal("the agents went on after the task was cancelled")
	}
	r.backgroundWg.Wait()
	if got, err := s.GetTask(t.Context(), task.ID); err != nil || got.Status != store.TaskStatusCancelled {
		t.Errorf("status = %v, %v, want cancelled", got.Status, err)
	}
}

// newToposPinnedTask creates a task for the agent of Wallfacer.
func newToposPinnedTask(t *testing.T, s *store.Store, prompt string) *store.Task {
	t.Helper()
	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{
		Prompt:  prompt,
		Sandbox: harness.Topos,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	return task
}

// saveTurn gives a summary one turn of agent activity to summarize.
func saveTurn(t *testing.T, s *store.Store, task *store.Task) {
	t.Helper()
	did := store.TurnOutput{Events: []byte(`{"kind":"assistant","text":"Starting work"}` + "\n")}
	if err := s.SaveTurnOutput(task.ID, 1, did); err != nil {
		t.Fatal(err)
	}
}

// TestGenerateTitle_ToposPinnedTask checks that a task for the agent of Wallfacer gets its title
// from there too, by the model for little work.
func TestGenerateTitle_ToposPinnedTask(t *testing.T) {
	asOwnProgram(t)
	model := modeltest.Serve(t, `"Health Endpoint"`)
	s, r := withBuiltIn(t, "ANTHROPIC_API_KEY=k\nWALLFACER_SMALL_MODEL=title-model\nANTHROPIC_BASE_URL="+model.URL+"\n")
	task := newToposPinnedTask(t, s, "add a health endpoint")

	r.GenerateTitle(task.ID, task.Prompt)

	updated, err := s.GetTask(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if updated.Title != "Health Endpoint" {
		t.Fatalf("title = %q, want the reply of the model, %q", updated.Title, "Health Endpoint")
	}
	if got := model.Asked(); len(got) != 1 || got[0].Body["model"] != "title-model" {
		t.Errorf("the models were asked %v, want one question to the model for titles", got)
	}
}

// TestAnswer_BuiltIn checks that an agent that only answers a prompt is offered no tool.
func TestAnswer_BuiltIn(t *testing.T) {
	asOwnProgram(t)
	model := modeltest.Serve(t, "fine")
	_, r := withBuiltIn(t, "WALLFACER_MODEL=topos:opus\nANTHROPIC_API_KEY=k\nANTHROPIC_BASE_URL="+model.URL+"\n")
	if got, err := r.Answer(t.Context(), AnswerTurn{Book: func(store.TurnUsageRecord) {}, Activity: store.SandboxActivityNote, Prompt: "what they said"}); err != nil || got != "fine" {
		t.Fatalf("answer = %q, %v", got, err)
	}
	got := model.Asked()
	if len(got) != 1 || !strings.Contains(got[0].Text(), "what they said") {
		t.Fatalf("the model was asked %v", got)
	}
	if tools, offered := got[0].Body["tools"]; offered {
		t.Errorf("the agent is offered %v", tools)
	}
}

// TestGenerateOversight_ToposPinnedTask checks the same of the summary of its work.
func TestGenerateOversight_ToposPinnedTask(t *testing.T) {
	asOwnProgram(t)
	model := modeltest.Serve(t, `{"phases":[{"timestamp":"2024-01-15T10:00:00Z","title":"Explored codebase","summary":"Read key files"}]}`)
	s, r := withBuiltIn(t, "ANTHROPIC_API_KEY=k\nANTHROPIC_BASE_URL="+model.URL+"\n")
	task := newToposPinnedTask(t, s, "add a health endpoint")
	saveTurn(t, s, task)

	r.GenerateOversight(task.ID)
	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("GetOversight: %v", err)
	}
	if oversight.Status != store.OversightStatusReady {
		t.Fatalf("oversight status = %q (error: %s), want ready", oversight.Status, oversight.Error)
	}
	if len(oversight.Phases) != 1 || oversight.Phases[0].Title != "Explored codebase" {
		t.Errorf("oversight phases = %+v, want the one that the model has named", oversight.Phases)
	}
}

// catalogOf holds a registry a test assembled; it has no folder to reload.
func catalogOf[T any](reg *T) *catalog[T] {
	c := &catalog[T]{}
	c.current.Store(reg)
	return c
}

// withFlows returns the flows that ship with the program and f.
func withFlows(f flow.Flow) *catalog[flow.Registry] {
	return catalogOf(flow.NewRegistry(append(flow.NewBuiltinRegistry().List(), f)...))
}
