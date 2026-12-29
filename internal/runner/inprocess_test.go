// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/inprocess"
	"latere.ai/x/wallfacer/internal/inprocess/modeltest"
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

// TestInProcessModel covers the runner-side derivation of a ModelConfig from
// wallfacer's .env credential settings: a bare key selects Direct, a key plus a
// base URL routes through Lux (passing the URL/key/model through), and the
// absence of an env file or an Anthropic key is refused with
// ErrNoModelCredential. No model is
// called.
func TestInProcessModel(t *testing.T) {
	t.Parallel()
	noCredential := map[string]func(t *testing.T) *Runner{
		"no env file": func(*testing.T) *Runner { return &Runner{} },
		"env without anthropic key": func(t *testing.T) *Runner {
			return &Runner{envFile: writeEnvFile(t, "WALLFACER_MAX_AGENTS=2\n")}
		},
		"env file missing on disk": func(t *testing.T) *Runner {
			return &Runner{envFile: filepath.Join(t.TempDir(), "absent.env")}
		},
	}
	for name, newRunner := range noCredential {
		t.Run(name+" is refused", func(t *testing.T) {
			cfg, err := newRunner(t).inProcessModel("claude-sonnet-4-6")
			if !errors.Is(err, inprocess.ErrNoModelCredential) {
				t.Fatalf("err = %v, want ErrNoModelCredential", err)
			}
			if cfg != (inprocess.ModelConfig{}) {
				t.Errorf("config = %+v, want zero alongside the refusal", cfg)
			}
		})
	}

	t.Run("bare key selects direct", func(t *testing.T) {
		r := &Runner{envFile: writeEnvFile(t, "ANTHROPIC_API_KEY=sk-test\n")}
		cfg := mustModelConfig(t, r)
		want := inprocess.ModelConfig{
			Mode:     inprocess.ModelModeDirect,
			Provider: "anthropic",
			Model:    "claude-sonnet-4-6",
			APIKey:   "sk-test",
		}
		if cfg != want {
			t.Errorf("config = %+v, want %+v", cfg, want)
		}
	})

	t.Run("key plus base url routes through lux at the gateway root", func(t *testing.T) {
		// The .env carries the anthropic-wire URL the CLI
		// dials; the model leg must reduce it to the gateway root the
		// lux-native dialect lives under.
		r := &Runner{envFile: writeEnvFile(t,
			"ANTHROPIC_API_KEY=lux_test\nANTHROPIC_BASE_URL=https://lux.example.com/anthropic\n")}
		cfg := mustModelConfig(t, r)
		want := inprocess.ModelConfig{
			Mode:     inprocess.ModelModeLux,
			Provider: "anthropic",
			Model:    "claude-sonnet-4-6",
			BaseURL:  "https://lux.example.com",
			APIKey:   "lux_test",
		}
		if cfg != want {
			t.Errorf("config = %+v, want %+v", cfg, want)
		}
	})

	t.Run("origin-shaped base url passes through unchanged", func(t *testing.T) {
		r := &Runner{envFile: writeEnvFile(t,
			"ANTHROPIC_API_KEY=lux_test\nANTHROPIC_BASE_URL=https://lux.example.com\n")}
		if got := mustModelConfig(t, r).BaseURL; got != "https://lux.example.com" {
			t.Errorf("BaseURL = %q, want origin unchanged", got)
		}
	})

	// A gateway served under a base path, as Latere's Lux core is under
	// /v1/models, keeps that path: only the /anthropic door is dropped, so the
	// lux-native dialect is dialed at <root>/lux/v1/generate and not at the
	// host's root, where nothing answers it.
	t.Run("base path survives and only the anthropic door is dropped", func(t *testing.T) {
		for in, want := range map[string]string{
			"https://api.example.com/v1/models/anthropic":  "https://api.example.com/v1/models",
			"https://api.example.com/v1/models/anthropic/": "https://api.example.com/v1/models",
			"https://api.example.com/v1/models":            "https://api.example.com/v1/models",
			"https://api.example.com/v1/models/":           "https://api.example.com/v1/models",
		} {
			r := &Runner{envFile: writeEnvFile(t, "ANTHROPIC_API_KEY=lux_test\nANTHROPIC_BASE_URL="+in+"\n")}
			if got := mustModelConfig(t, r).BaseURL; got != want {
				t.Errorf("ANTHROPIC_BASE_URL=%s: BaseURL = %q, want %q", in, got, want)
			}
		}
	})
}

// inProcess returns a store and a runner for tasks whose agents run in this process, with the
// workflow "pair" of two. For the agents that do not, there is the program that cmd stands for.
func inProcess(t *testing.T, cmd agentCmd, repo string) (*store.Store, *Runner) {
	t.Helper()
	s, r := setupRunnerWithCmd(t, []string{repo}, cmd)
	r.envFile = writeEnvFile(t, "ANTHROPIC_API_KEY=test-key\nANTHROPIC_BASE_URL="+modeltest.ServeModel(t)+"\n")
	r.agents = catalogOf(agents.NewRegistry(
		agents.Implementation,
		agents.Role{Slug: "ag-planner", Title: "Planner", PromptTmpl: "you plan", Capabilities: []string{agents.CapWorkspaceRead}},
		agents.Role{Slug: "ag-builder", Title: "Builder", PromptTmpl: "you build", Capabilities: []string{agents.CapWorkspaceWrite}},
	))
	r.flows = withFlows(flow.Flow{
		Slug: "pair", Name: "Pair",
		Steps: []flow.Step{{AgentSlug: "ag-planner"}, {AgentSlug: "ag-builder"}},
	})
	return s, r
}

// TestRun_InProcess checks that the work of agents in this process is a task like every other
// one: it waits for its person, goes on with what they say, shows its steps and what it has
// used, and lands when they accept it.
func TestRun_InProcess(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		opts   store.TaskCreateOptions
		agents []string
		starts string // the first line that an agent is told, which the model echoes
	}{
		"one agent": {store.TaskCreateOptions{Sandbox: harness.Topos}, []string{"impl"}, "first > one.txt"},
		"two":       {store.TaskCreateOptions{Sandbox: harness.Topos, FlowID: "pair"}, []string{"ag-planner", "ag-builder"}, "you plan"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := NewRepo(t)
			s, r := inProcess(t, fakeCmdScript(t, "", 1), repo) // a program would fail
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
			// Every agent asks the model twice: 10 and 20 tokens in, 5 and 3 out. The total can
			// already have the summary of the task, which is written in the background.
			used := got.UsageBreakdown[store.SandboxActivityImplementation]
			if each := len(worked); used.InputTokens != 30*each || used.OutputTokens != 8*each {
				t.Errorf("use = %+v, want that of %d turns", used, each)
			}
			written, err := s.TurnEvents(t.Context(), task.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			var steps []string
			for e := range harness.ReadEvents(written) {
				step := string(e.Kind)
				if e.Tool != nil {
					command, _, _ := strings.Cut(e.Tool.On(), "\n") // the model echoes the whole prompt
					step += " " + e.Tool.Name + " " + command
					if !strings.Contains(e.Tool.On(), "WALLFACER_TASK_DIR="+string(r.folderOf(task.ID))) {
						t.Errorf("the agent is not told where its folder is: %s", e.Tool.On())
					}
				}
				steps = append(steps, step)
			}
			command := "Bash echo " + tc.starts
			want := []string{"system_init", "assistant", "tool_start " + command, "tool_end " + command, "assistant", "result"}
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

// TestTest_OfTwo checks that the work of two agents is tested by the agent for tests. They do
// not do their work once more.
func TestTest_OfTwo(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, r := inProcess(t, fakeCmdScript(t, `{"type":"result","result":"All checks passed. **PASS**","session_id":"test"}`, 0), repo)
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "first > one.txt", FlowID: "pair"})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(
		s.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress),
		s.UpdateTaskTestRun(t.Context(), task.ID, true, ""),
	); err != nil {
		t.Fatal(err)
	}
	r.Test(task.ID, "Check the work.")
	got, err := s.GetTask(t.Context(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.TaskStatusWaiting || got.LastTestResult != "pass" || len(got.Steps) != 1 || got.Steps[0].Agent != "test" || got.Steps[0].Outcome != store.StepPassed {
		t.Errorf("status %s, test %q, steps %+v, want a test of its own that passed", got.Status, got.LastTestResult, got.Steps)
	}
}

// TestRun_NothingToRunOn covers tasks whose agent cannot start: one in the server without a
// model credential, for one agent and for two, and one whose program is not on this
// computer. No agent runs: the task fails with a sentence that says what to do, the error
// event keeps the cause in its own field, and the workspace repository is untouched.
func TestRun_NothingToRunOn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		opts     store.TaskCreateOptions
		category store.FailureCategory
		sentence string
		detail   string
	}{
		{"native run", store.TaskCreateOptions{Prompt: "native change > refused-marker.txt", Sandbox: harness.Topos},
			store.FailureCategoryModelCredential, harness.ToposCredentialRequired, inprocess.ErrNoModelCredential.Error()},
		{"two agents", store.TaskCreateOptions{Prompt: "a change > refused-marker.txt", FlowID: "pair", Sandbox: harness.Topos},
			store.FailureCategoryModelCredential, harness.ToposCredentialRequired, inprocess.ErrNoModelCredential.Error()},
		{"program not on this computer", store.TaskCreateOptions{Prompt: "change > refused-marker.txt", Sandbox: harness.Claude},
			store.FailureCategoryUnknown, "Claude Code is not at /no/such/agent, which WALLFACER_HOST_CLAUDE_BINARY names.", "there is no program at /no/such/agent"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := NewRepo(t)
			s, r := setupRunnerWithCmd(t, []string{repo}, program("/no/such/agent"))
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

func mustModelConfig(t *testing.T, r *Runner) inprocess.ModelConfig {
	t.Helper()
	cfg, err := r.inProcessModel("claude-sonnet-4-6")
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestInProcessModelRejectsUnavailableSecret(t *testing.T) {
	t.Parallel()
	path := writeEnvFile(t, "WALLFACER_SECRET_STORE=keyring\nWALLFACER_SECRET_BUNDLE=invalid\n")
	r := &Runner{envFile: path}
	if _, err := r.inProcessModel("claude-sonnet-4-6"); !errors.Is(err, envconfig.ErrSecretStore) {
		t.Fatalf("err = %v, want ErrSecretStore", err)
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

// TestRun_StopAgentsInProcess checks that agents that run in this process end
// with their task: the call to the model is given up when the task is
// cancelled, and nothing is committed.
func TestRun_StopAgentsInProcess(t *testing.T) {
	t.Parallel()
	asked, gaveUp := make(chan struct{}, 8), make(chan struct{})
	over := make(chan struct{})
	var once sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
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
	s, r := setupRunnerWithCmd(t, []string{repo}, program("echo"))
	r.envFile = writeEnvFile(t, "ANTHROPIC_API_KEY=test-key\nANTHROPIC_BASE_URL="+srv.URL+"\n")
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
	if !r.AgentsWork() {
		t.Error("an agent runs in this process, and none is said to work")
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
	if r.AgentsWork() {
		t.Error("an agent is said to work after the last one has ended")
	}
}
