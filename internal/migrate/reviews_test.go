// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate_test

import (
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/migrate"
	"latere.ai/x/wallfacer/internal/store"
)

// debate is what the reviews of before are now. They were none on Windows.
func debate(like hooks.Hook) hooks.Hook {
	if runtime.GOOS == "windows" {
		return hooks.Hook{Review: hooks.OneReviewer}
	}
	like.Review = hooks.Debate
	return like
}

func TestSwitchesForTestsAndReviewsBecomeAReview(t *testing.T) {
	one := hooks.Hook{Review: hooks.OneReviewer}
	for name, c := range map[string]struct {
		has, env string
		want     []hooks.Hook
	}{
		"neither":             {`"autotest":false,"review":false`, "", nil},
		"tests":               {`"autotest":true`, "", []hooks.Hook{one}},
		"reviews":             {`"review":true`, "", []hooks.Hook{debate(hooks.Hook{})}},
		"both":                {`"autotest":true,"review":true`, "", []hooks.Hook{debate(hooks.Hook{})}},
		"a workflow that did": {`"workflow":"implement-and-check"`, "", []hooks.Hook{one}},
		"a check before it":   {`"autotest":true,"hooks":{"landing":[{"run":"make check"}]}`, "", []hooks.Hook{{Run: "make check"}, one}},
		"what is usual": {
			`"review":true`, "WALLFACER_REVIEW_FORKS=1\nWALLFACER_REVIEW_ROUNDS=3\nWALLFACER_REVIEW_COST_CAP=50000\n",
			[]hooks.Hook{debate(hooks.Hook{})},
		},
		"another length": {
			`"review":true`, "WALLFACER_REVIEW_FORKS=2\nWALLFACER_REVIEW_ROUNDS=5\nWALLFACER_REVIEW_COST_CAP=90000\n",
			[]hooks.Hook{debate(hooks.Hook{Reviewers: []string{"", ""}, Rounds: 2, Tokens: 90000})},
		},
		"more than there can be": {
			`"review":true`, "WALLFACER_REVIEW_FORKS=30\nWALLFACER_REVIEW_ROUNDS=90\nWALLFACER_REVIEW_COST_CAP=many\n",
			[]hooks.Hook{debate(hooks.Hook{Reviewers: make([]string, 7), Rounds: 20})},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := homeWith(t, map[string]string{
				"format.json": `{"format":3}`, ".env": c.env, "workspaces.json": `[{"id":"w1","folders":["/a"],"data_key":"k1",` + c.has + `}]`,
			}).migrated()
			ws := h.workspaces()[0]
			if is := ws.Hooks[hooks.Landing]; !reflect.DeepEqual(is, c.want) {
				t.Errorf("before the merge runs %+v, want %+v", is, c.want)
			}
			if tidy, err := ws.Hooks.Tidy(); err != nil || len(tidy) != len(ws.Hooks) || !reflect.DeepEqual(tidy[hooks.Landing], c.want) {
				t.Errorf("the hooks are not as a person can set them: %v, %+v", err, tidy)
			}
			if ws.Workflow != "" && ws.Workflow != "implement" {
				t.Errorf("a new task runs %q", ws.Workflow)
			}
			is := h.read("workspaces.json")
			for _, name := range []string{"autotest", `"review":true`, "implement-and-check"} {
				if strings.Contains(is, name) {
					t.Errorf("the workspace still has %s:\n%s", name, is)
				}
			}
			h.write(map[string]string{"format.json": `{"format":3}`}) // a start that was cut short
			if h.migrated(); h.read("workspaces.json") != is {
				t.Errorf("a second time has made\n%s", h.read("workspaces.json"))
			}
		})
	}
}

// All work was reviewed, so a folder with a list of its own is no exception.
func TestAReviewIsForEachFolder(t *testing.T) {
	h := homeWith(t, map[string]string{"format.json": `{"format":3}`, "workspaces.json": `[{"id":"w1","folders":["/a","/b","/c"],"data_key":"k1",
		"autotest":true,"max_test_parallel":4,"hooks_of":{"/b":{"landing":[]},"/c":{"done":[{"run":"make"}]}}}]`}).migrated()
	ws := h.workspaces()[0]
	for _, folder := range ws.Folders {
		if is := hooksAt(ws, folder, hooks.Landing); len(is) != 1 || is[0].Review != hooks.OneReviewer {
			t.Errorf("before work is merged in %s runs %+v, want a review", folder, is)
		}
	}
	if is := ws.HooksOf["/c"]; len(is) != 1 || is[hooks.Done][0].Run != "make" {
		t.Errorf("the hooks of /c = %+v, want its command alone", is)
	}
	if ws.MaxChecks == nil || *ws.MaxChecks != 4 {
		t.Errorf("checks at the same time = %v, want 4", ws.MaxChecks)
	}
}

func TestTheNumberOfTestsIsThatOfChecks(t *testing.T) {
	for env, want := range map[string]int{
		"WALLFACER_MAX_TEST_PARALLEL=4\n":                         4,
		"WALLFACER_MAX_TEST_PARALLEL=4\nWALLFACER_MAX_CHECKS=3\n": 3,
	} {
		h := homeWith(t, map[string]string{".env": env}).migrated()
		if is, err := envconfig.Parse(h.EnvFile); err != nil || is.MaxChecks != want {
			t.Errorf("%q: checks = %d, %v, want %d", env, is.MaxChecks, err, want)
		}
	}
}

const aFlowThatTests = "slug: mine\nname: Mine\nsteps:\n  - agent_slug: impl\n  - agent_slug: test\n    back_to: impl\n"

func TestAWorkflowKeepsTheAgentThatTests(t *testing.T) {
	const ours, theirs = "Judge whether the work", "Look at the pictures."
	for name, c := range map[string]struct {
		files map[string]string
		says  string // what the agent is told, or nothing when nobody needs it
	}{
		"no workflow":          {map[string]string{"prompts/test_verification.tmpl": theirs}, ""},
		"another one":          {map[string]string{"flows/mine.yaml": strings.ReplaceAll(aFlowThatTests, "test", "docs")}, ""},
		"one with it":          {map[string]string{"flows/mine.yaml": aFlowThatTests}, ours},
		"the usual one":        {map[string]string{"workspaces.json": `[{"id":"w1","folders":["/a"],"workflow":"agent/test"}]`}, ours},
		"a task":               {map[string]string{taskPath + "task.json": `{"id":"` + aTask + `","prompt":"Try it","flow_id":"agent/test"}`}, ours},
		"what a routine makes": {map[string]string{taskPath + "task.json": `{"id":"` + aTask + `","prompt":"Try it","kind":"routine","routine_spawn_flow":"agent/test"}`}, ours},
		"words of their own": {map[string]string{
			"flows/mine.yaml":                aFlowThatTests,
			"prompts/test_verification.tmpl": theirs + "\n\n{{.OriginalPrompt}}{{if .Diff}}\n```diff\n{{.Diff}}\n```{{end}}\n",
		}, theirs + "\n\nThe task is given below."},
		"words that are broken":                 {map[string]string{"flows/mine.yaml": aFlowThatTests, "prompts/test_verification.tmpl": "{{.Task"}, ours},
		"words of a function that is not there": {map[string]string{"flows/mine.yaml": aFlowThatTests, "prompts/test_verification.tmpl": "{{index .Diff 3}}"}, ours},
	} {
		t.Run(name, func(t *testing.T) {
			h := homeWith(t, c.files)
			h.write(map[string]string{"format.json": `{"format":3}`, "data/format.json": `{"format":3}`})
			own, problems, err := agents.LoadUserAgents(filepath.Join(h.migrated().Config, "agents"))
			if err != nil || len(problems) > 0 {
				t.Fatalf("agents = %v, %v", problems, err)
			}
			if c.says == "" {
				if len(own) > 0 {
					t.Errorf("agents = %+v, want none that nobody needs", own)
				}
				return
			}
			if len(own) != 1 || own[0].Slug != "test" || own[0].Title != "Testing" || !strings.HasPrefix(own[0].PromptTmpl, c.says) {
				t.Fatalf("agents = %+v, want one that is told %q", own, c.says)
			}
			if slices.Contains(own[0].Capabilities, agents.CapWorkspaceWrite) {
				t.Error("the agent can change files")
			}
		})
	}
}

// Another agent can have the name by now, or the file.
func TestAnAgentThatTestsIsNotReplaced(t *testing.T) {
	for file, mine := range map[string]string{
		"agents/checker.yaml": "slug: test\ntitle: Mine\n",
		"agents/test.yaml":    "slug: other\ntitle: Mine\n",
	} {
		h := homeWith(t, map[string]string{"format.json": `{"format":3}`, "flows/mine.yaml": aFlowThatTests, file: mine}).migrated()
		if own, _, err := agents.LoadUserAgents(filepath.Join(h.Config, "agents")); err != nil || len(own) != 1 || own[0].Title != "Mine" {
			t.Errorf("%s: agents = %+v, %v, want the one that was there", file, own, err)
		}
	}
}

func TestTestsAndReviewsOfTasksAreChecks(t *testing.T) {
	const inHistory = "The report of the agent is in the history of the task."
	type check struct {
		name     string
		outcome  hooks.Outcome
		problems int
		says     string
	}
	for name, c := range map[string]struct {
		has  string
		want []check
	}{
		"nothing":            {`,"status":"waiting"`, nil},
		"a test that passed": {`,"status":"waiting","last_test_result":"pass"`, []check{{"Test", hooks.Passed, 0, inHistory}}},
		"one that failed":    {`,"status":"waiting","last_test_result":"fail"`, []check{{"Test", hooks.Failed, 0, inHistory}}},
		"one without answer": {`,"status":"done","last_test_result":"unknown"`, []check{{"Test", hooks.Stopped, 0, inHistory}}},
		"one that runs":      {`,"status":"in_progress","is_test_run":true`, []check{{"Test", hooks.Stopped, 0, inHistory}}},
		"a clean review":     {`,"status":"waiting","review_outcome":"clean","review_unresolved":0`, []check{{"Review", hooks.Passed, 0, "No problem is open."}}},
		"one problem": {
			`,"status":"waiting","review_outcome":"attacks","review_unresolved":1,"review_headline":"A page is lost."`,
			[]check{{"Review", hooks.Failed, 1, "1 problem is open. A page is lost."}},
		},
		"several": {`,"status":"waiting","review_outcome":"attacks","review_unresolved":3`, []check{{"Review", hooks.Failed, 3, "3 problems are open."}}},
		"one without an end": {
			`,"status":"waiting","review_outcome":"unfinished","review_reason":"The token limit was reached."`,
			[]check{{"Review", hooks.Impossible, 0, "The token limit was reached."}},
		},
		"both": {
			`,"status":"waiting","last_test_result":"pass","review_outcome":"clean"`,
			[]check{{"Test", hooks.Passed, 0, inHistory}, {"Review", hooks.Passed, 0, "No problem is open."}},
		},
		"work that goes on": {`,"status":"in_progress","last_test_result":"fail","review_outcome":"clean"`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			h, s, task := taskFrom(t, `,"turns":4,"test_run_start_turn":3,"test_fail_count":1,"tested":{"/a":{}},"custom_pass_patterns":["ok"]`+c.has, nil)
			var is []check
			for _, run := range task.Hooks {
				says, err := s.HookOutput(t.Context(), task.ID, run.ID, 0)
				if err != nil || !run.Ended.Equal(updated) || run.Answers[0].Turn != 4 {
					t.Errorf("%s = %+v, %v", run.Name, run, err)
				}
				is = append(is, check{run.Name, run.Outcome, run.Problems, strings.TrimSpace(string(says))})
			}
			if !slices.Equal(is, c.want) {
				t.Errorf("checks = %+v, want %+v", is, c.want)
			}
			// Work that has not passed is not accepted by itself, as before.
			if _, holds := task.NotPassed(); holds != slices.ContainsFunc(c.want, func(c check) bool { return c.outcome != hooks.Passed }) {
				t.Errorf("something holds the work back: %v", holds)
			}
			for _, name := range []string{"test_", "tested", "review_", "custom_"} {
				if file := h.read(taskPath + "task.json"); strings.Contains(file, `"`+name) {
					t.Errorf("the task still has %s…:\n%s", name, file)
				}
			}
		})
	}
}

// A test changes nothing, so its task waits as it did before. The agent of its last turn is not
// at work any more.
func TestATaskThatWasBeingTestedWaits(t *testing.T) {
	_, _, task := taskFrom(t, `,"status":"in_progress","is_test_run":true,"steps":[{"agent":"impl","turn":1,"outcome":"done"},{"agent":"test","turn":2}]`, nil)
	if task.Status != store.TaskStatusWaiting || task.Steps[0].Outcome != store.StepDone || task.Steps[1].Outcome != store.StepStopped {
		t.Errorf("task is %s with the steps %+v", task.Status, task.Steps)
	}
}

func TestTasksWithoutATester(t *testing.T) {
	_, _, task := taskFrom(t, `,"flow_id":"implement-and-check","routine_spawn_flow":"implement-and-check","sandbox_by_activity":{"testing":"codex","title":"claude"},
		"inbox":[{"id":"22222222-2222-4222-8222-222222222222","from":{"kind":"wallfacer"},"about":"test","text":"It fails"}]`, nil)
	if task.FlowID != "implement" || task.RoutineSpawnFlow != "implement" {
		t.Errorf("the task runs %q and makes tasks with %q", task.FlowID, task.RoutineSpawnFlow)
	}
	if len(task.SandboxByActivity) != 1 || task.SandboxByActivity[store.SandboxActivityTitle] != "claude" {
		t.Errorf("programs = %v", task.SandboxByActivity)
	}
	if is := task.Inbox[0]; is.About != store.AboutCheck || is.Text != "It fails" {
		t.Errorf("the message waits as %+v", is)
	}
}

// Hooks and tasks of the form before stay as they are beside what is converted.
func TestChecksOfBeforeStay(t *testing.T) {
	const run = `{"id":"r1","name":"make","kind":"command","moment":"done","of":"x","folder":"/a","trees":{},"started":"2026-01-02T03:04:05Z","outcome":"passed"}`
	h := homeWith(t, map[string]string{
		"format.json": `{"format":3}`, "data/format.json": `{"format":3}`, "workspaces.json": aList,
		taskPath + "task.json": `{"id":"` + aTask + `","prompt":"Do it","status":"waiting","model":"kept","last_test_result":"pass","hooks":[` + run + `]}`,
	}).migrated()
	_, task := h.task()
	if len(task.Hooks) != 2 || task.Hooks[0].ID != "r1" || task.Hooks[1].Name != "Test" {
		t.Errorf("checks = %+v", task.Hooks)
	}
	if is := fields(t, h.read(taskPath+"task.json")); is["model"] != "kept" {
		t.Error("the first step has run once more")
	}
	if due, err := migrate.Due(h.Place); err != nil || due {
		t.Errorf("due = %v, %v after everything was converted", due, err)
	}
}
