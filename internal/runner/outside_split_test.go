// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// splits lets the agent of the workflow "split" have others do parts of its work.
func splits(t *testing.T) func(*runner.RunnerConfig) {
	t.Helper()
	return func(c *runner.RunnerConfig) {
		writeFile(t, filepath.Join(c.FlowsDir, "split.yaml"), "slug: split\nname: Split\ndynamic: true\nsteps:\n  - agent_slug: impl\n")
	}
}

const (
	planFile = "$WALLFACER_TASK_DIR/parts/plan.json"
	// lookers has two parts that look at the same time, and one that needs what they find.
	lookers = `{"why": "They share nothing.", "parts": [
		{"name": "readers", "do": "find who reads", "reads": true},
		{"name": "limits", "do": "find the limits", "reads": true, "size": "small"},
		{"name": "gaps", "do": "compare them", "reads": true, "after": ["readers", "limits"]}]}`
)

// plans is a turn of a lead that ends with a plan.
func plans(text, plan string) reply {
	rep := says(text)
	rep.Files = map[string]string{planFile: plan}
	return rep
}

// thePart answers the agent of a part.
func thePart(name string, replies ...reply) rule {
	return rule{Match: fmt.Sprintf("Your part is %q", name), Replies: replies}
}

func (b *bench) addSplitTask() *store.Task {
	b.t.Helper()
	return b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "look into the reader", FlowID: "split"})
}

// part returns a part of a task by its name.
func (b *bench) part(lead *store.Task, name string) *store.Task {
	b.t.Helper()
	parts := b.store.PartsOf(context.Background(), lead.ID)
	i := slices.IndexFunc(parts, func(p store.Task) bool { return p.Part.Name == name })
	if i < 0 {
		b.t.Fatalf("the task has no part %q, only %d. It says %s%s", name, len(parts), b.events(lead, store.EventTypeSystem), b.events(lead, store.EventTypeError))
	}
	return &parts[i]
}

// wantParts checks the names and the states of all parts.
func (b *bench) wantParts(lead *store.Task, want string) {
	b.t.Helper()
	var is []string
	for _, p := range b.store.PartsOf(context.Background(), lead.ID) {
		is = append(is, p.Part.Name+": "+string(p.Status))
	}
	if got := strings.Join(is, ", "); got != want {
		b.t.Errorf("the parts are %q, want %q", got, want)
		for _, p := range b.store.PartsOf(context.Background(), lead.ID) {
			b.t.Logf("%s: %s", p.Part.Name, b.events(&p, store.EventTypeError))
		}
	}
}

// partState is what the agents read about a part in state.json.
type partState struct {
	Name, State, Answer, Evidence, Against string
	After, Copies, Commits                 []string
}

func (b *bench) stateOf(lead *store.Task) map[string]partState {
	b.t.Helper()
	var file struct{ Parts []partState }
	if err := json.Unmarshal([]byte(readFile(filepath.Join(b.taskDir(lead), "parts", "state.json"))), &file, jsonopt.Read); err != nil {
		b.t.Fatal(err)
	}
	all := map[string]partState{}
	for _, p := range file.Parts {
		all[p.Name] = p
	}
	return all
}

func wantIn(t *testing.T, what, text string, phrases ...string) {
	t.Helper()
	for _, phrase := range phrases {
		if !strings.Contains(text, phrase) {
			t.Errorf("%s does not have %q:\n%s", what, phrase, text)
		}
	}
}

// Two parts look at the same time and a third after them, in copies of what the lead has done so
// far. The lead sleeps meanwhile, and ends the task with their answers.
func TestParts_LookAtTheSameTime(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, splits(t), withEnv(t, "WALLFACER_MAX_PARALLEL=5"))
	lead := b.addSplitTask()
	first := plans("I split it.", lookers)
	first.Files["work.txt"] = "begun"
	look := func(answer string) reply {
		rep := says(answer)
		rep.Hold, rep.Mute = true, true
		rep.Files, rep.Git = map[string]string{"trash.txt": "x"}, [][]string{{"cat-file", "-e", "HEAD:work.txt"}}
		return rep
	}
	b.follow(among(
		thePart("readers", look("a.go reads it")), thePart("limits", look("there are none")), thePart("gaps", look("a.go has no limit")),
		rule{Replies: []reply{first, says("a.go needs a limit")}},
	))
	if got := b.run(lead); got.Status != store.TaskStatusWaiting || !got.WaitsForParts() || got.Plan[0].Why != "They share nothing." || *got.Result != "I split it." {
		t.Errorf("the lead is %s with the plan %+v", got.Status, got.Plan)
	}
	b.wantParts(lead, "readers: backlog, limits: backlog, gaps: backlog")
	if prompt := b.told(0); !strings.Contains(prompt, filepath.Join("parts", "plan.json")) || !strings.Contains(prompt, "Up to 5 agents") {
		t.Errorf("the lead was not told how it splits its work: %s", prompt)
	}

	if args := strings.Join(b.taskLaunches()[0].Args, " "); !strings.Contains(args, "--disallowedTools Agent,Task,Workflow") {
		t.Errorf("the lead can start agents that its plan does not have: %s", args)
	}

	go func() { // both have to begin before one ends
		runner.WaitUntil(t, "two parts look", func() bool { return len(b.launchedWith("Your part is")) == 2 })
		b.release()
	}()
	b.carry()
	b.wantParts(lead, "readers: done, limits: done, gaps: done")
	got := b.task(lead)
	if *got.Result != "a.go needs a limit" || got.Turns != 2 || got.Parts.Done != 3 || got.Parts.Usage.CostUSD != 1.5 {
		t.Errorf("the task has %q after %d turns, and its parts %+v", *got.Result, got.Turns, got.Parts)
	}
	wantIn(t, "what the lead is told in the end", b.told(len(b.taskLaunches())-1),
		"- readers is done.\n- limits is done.\n- gaps is done.", filepath.Join("parts", "state.json")+" has all parts of your task")
	wantIn(t, "what the last part is told", b.launchedWith(`Your part is "gaps"`)[0], filepath.Join("parts", "task.md"), filepath.Join("parts", "state.json"), "compare them", "You do one part of a task")
	is := b.stateOf(lead)
	if p := is["gaps"]; p.State != "done" || !slices.Equal(p.After, []string{"readers", "limits"}) || strings.TrimSpace(readFile(p.Answer)) != "a.go has no limit" {
		t.Errorf("the lead reads %+v", p)
	}
	if task := readFile(filepath.Join(b.taskDir(lead), "parts", "task.md")); !strings.Contains(task, "look into the reader") {
		t.Errorf("the parts read the task %q", task)
	}
	for _, name := range []string{"readers", "limits", "gaps"} {
		if dir := filepath.Join(b.cfg.WorktreesDir, b.part(lead, name).ID.String()); exists(dir) {
			t.Errorf("the copy of %s is still there", name)
		}
	}
	if copied := got.WorktreePaths[b.cfg.Workspaces[0]]; exists(filepath.Join(copied, "trash.txt")) || exists(filepath.Join(b.taskDir(lead), "parts", "plan.json")) {
		t.Error("what a part has changed, or the plan, is still there")
	}
}

// What an agent writes that is no plan is told to it at once, and nothing of it is done. After
// three such files the task waits for its person.
func TestParts_APlanThatCannotBeUsed(t *testing.T) {
	t.Parallel()
	const changes = `{"parts": [{"name": "readers", "do": "find", "reads": true}, {"name": "limits", "do": "find", "reads": true, "depends_on": ["readers"]}]}`
	t.Run("then one that can", func(t *testing.T) {
		t.Parallel()
		inAnswer := codexSays("I split it.\n\n--- plan\n" + lookers)
		b := newBench(t, []string{runner.NewRepo(t)}, taskRules(codexSays("I split it.\n--- plan\n{"), plansOn(codexSays("I split it."), changes), inAnswer), splits(t))
		lead := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "look into the reader", FlowID: "split", Sandbox: "codex"})
		got := b.run(lead)
		b.wantParts(lead, "readers: backlog, limits: backlog, gaps: backlog")
		if got.Turns != 3 || *got.Result != "I split it." {
			t.Errorf("the task has %q after %d turns", *got.Result, got.Turns)
		}
		wantIn(t, "the second turn", b.told(1), "Your plan cannot be used, and nothing of it was done:\n\n- The plan could not be read: ")
		wantIn(t, "the third turn", b.told(2), `- There is no field "depends_on" in "limits".`)
	})
	t.Run("three times", func(t *testing.T) {
		t.Parallel()
		b := serverIn(t, shipsFrom(t, here, runner.NewRepo(t)), taskRules(slices.Repeat([]reply{plans("I split it.", changes)}, 3)...), splits(t))
		b.atDone(hooks.Hook{Run: "exit 1"})
		lead := b.addSplitTask()
		got := b.run(lead)
		if b.wantParts(lead, ""); got.Status != store.TaskStatusWaiting || got.Turns != 3 || len(got.Hooks) > 0 {
			t.Errorf("the task is %s after %d turns, and hooks ran: %+v", got.Status, got.Turns, got.Hooks)
		}
		wantIn(t, "the timeline", b.events(lead, store.EventTypeSystem), "The agent has written 3 plans in a row that cannot be used.")
		b.follow(taskRules(says("I looked myself")))
		b.atDone()
		b.tell(lead, "Do it yourself.")
		wantIn(t, "what the agent is told then", b.told(3), "Do it yourself.", `There is no field "depends_on"`)
	})
}

func plansOn(rep reply, plan string) reply {
	rep.Files = map[string]string{planFile: plan}
	return rep
}

// A task whose workflow has no such agent, one whose organization lets nothing start alone, and a
// part have no parts.
func TestParts_WhoCannotSplit(t *testing.T) {
	t.Parallel()
	const none = "This task cannot have parts."
	for name, tt := range map[string]struct {
		opts  store.TaskCreateOptions
		alone rules.Alone
		want  string
	}{
		"another workflow": {store.TaskCreateOptions{}, "", none},
		"a rule":           {store.TaskCreateOptions{FlowID: "split"}, rules.AloneNothing, none},
		"a part":           {store.TaskCreateOptions{Kind: store.TaskKindPart, Title: "a", FlowID: "split"}, "", `A part cannot be split. Ask the lead with a message to "lead".`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			team := joins(t)
			team.says(rules.Rules{Alone: tt.alone})
			repo, _ := ofAcme(t, "tally")
			b := newBench(t, []string{repo}, taskRules(plans("I split it.", lookers), says("I looked myself")), splits(t), team.serve)
			if tt.opts.Kind == store.TaskKindPart {
				lead, _ := b.addWorktreeTask(store.TaskStatusWaiting)
				tt.opts.Part = &store.Part{Lead: lead.ID, Name: "a", Reads: true}
			}
			task := b.addTask(store.TaskStatusInProgress, tt.opts)
			got := b.run(task)
			if *got.Result != "I looked myself" || got.Turns != 2 || len(b.store.PartsOf(context.Background(), task.ID)) > 0 {
				t.Errorf("the task has %q after %d turns", *got.Result, got.Turns)
			}
			if first := b.told(0); strings.Contains(first, filepath.Join("parts", "plan.json")) {
				t.Errorf("its agent was told how to split work: %s", first)
			}
			wantIn(t, "the second turn", b.told(1), tt.want)
		})
	}
}

// Parts begin with a commit. An agent whose work cannot be committed puts it right first, and its
// plan is used after that.
func TestParts_BeginWithACommit(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	inHook(t, repo, "pre-commit", "test ! -e bad.txt || { echo no bad files; exit 1; }")
	b := newBench(t, []string{repo}, nil, splits(t))
	first, second := plans("I split it.", lookers), says("I put it right.")
	first.Files["bad.txt"] = "x"
	second.Git = [][]string{{"rm", "-q", "-f", "--cached", "bad.txt"}, {"clean", "-fdq"}}
	b.follow(among(rule{Replies: []reply{first, second}}))
	lead := b.addSplitTask()
	b.run(lead)
	b.wantParts(lead, "readers: backlog, limits: backlog, gaps: backlog")
	wantIn(t, "the second turn", b.launchedWith("The parts of your task begin")[0], "no bad files", "A plan that you have written is used after that.")
}

// A part asks its lead and gets what this ends its turn with. Neither it nor the lead writes to
// anybody by a name that there is not.
func TestParts_AskTheirLead(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, splits(t))
	lead := b.addSplitTask()
	other := b.addTask(store.TaskStatusWaiting, store.TaskCreateOptions{Prompt: "rename Get"})
	asks := writes("I need a word.", "to: lead\nasks: yes\n\nWhich of the two?")
	asks.Files["$WALLFACER_TASK_DIR/outbox/wrong.md"] = "to: " + shortID(other) + "\n\nHello"
	answer := writes("The second one.", "to: limits\n\nThe limit is 5.")
	b.follow(among(
		rule{Match: `wrong.md: A part writes only to "lead".`, Replies: []reply{says("I see")}},
		rule{Match: `Message from the lead, which has split the task, in answer to your question:`, Replies: []reply{says("b.go reads it")}},
		rule{Match: `The limit is 5.`, Replies: []reply{says("5 is too much")}},
		thePart("readers", asks), thePart("limits", says("there are none")),
		rule{Match: `Message from the agent of your part "readers". It waits for your answer`, Replies: []reply{answer}},
		rule{Replies: []reply{plans("I split it.", `{"parts": [{"name": "readers", "do": "find", "reads": true}, {"name": "limits", "do": "find", "reads": true}]}`), says("b.go")}},
	))
	b.run(lead)
	limits := b.part(lead, "limits")
	if err := b.store.UpdateTaskStatus(context.Background(), limits.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err) // it begins after the answer of the lead
	}
	b.carry()
	if got := b.part(lead, "readers"); got.Status != store.TaskStatusDone || *got.Result != "b.go reads it" {
		t.Errorf("the part that has asked is %s", got.Status)
	}
	wantIn(t, "what the part hears", strings.Join(b.launchedWith("in answer to your question"), "\n"), "The second one.")
	if inbox := b.part(lead, "limits").Inbox; len(inbox) != 1 || inbox[0].Text != "The limit is 5." || inbox[0].From.Part != "lead" {
		t.Errorf("the other part has %+v", inbox)
	}
	if len(b.task(other).Inbox) > 0 {
		t.Error("a part has written to another task")
	}
	b.RunBackground(limits.ID)
	b.settle()
	b.carry()
	if got := b.task(lead); *got.Result != "b.go" || got.Parts.Open() != 0 {
		t.Errorf("the task has %q with the parts %+v", *got.Result, got.Parts)
	}
}

// A lead ends a part that works, whose agent stops then and whose copy goes, and changes one that
// stands still. What it leaves out stays as it is.
func TestParts_ALeadChangesItsPlan(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, splits(t))
	lead := b.addSplitTask()
	late := filepath.Join(t.TempDir(), "late")
	works, breaks := held(reply{Stdout: started, Files: map[string]string{late: "x"}}), reply{Stderr: "broken", Exit: 1}
	b.follow(among(
		thePart("works", works), thePart("stands", breaks, says("I see more now")), thePart("queued", says("it is so")),
		rule{Replies: []reply{
			plans("I split it.", `{"parts": [{"name": "works", "do": "find", "reads": true}, {"name": "stands", "do": "find", "reads": true}, {"name": "queued", "do": "look", "reads": true, "after": ["stands"]}]}`),
			plans("I changed it.", `{"why": "One is enough.", "parts": [{"name": "stands", "do": "find it in b.go", "size": "small"}], "cancel": ["works"]}`),
			says("all there"),
		}},
	))
	b.run(lead)
	for _, name := range []string{"works", "stands"} {
		part := b.part(lead, name)
		if err := b.store.UpdateTaskStatus(context.Background(), part.ID, store.TaskStatusInProgress); err != nil {
			t.Fatal(err)
		}
		b.RunBackground(part.ID)
	}
	worked := b.part(lead, "works")
	runner.WaitUntil(t, "one works and one has failed", func() bool {
		return len(b.launchedWith(`Your part is "works"`)) == 1 && b.part(lead, "stands").Status == store.TaskStatusFailed
	})
	if err := b.store.SetTaskFailureCategory(context.Background(), b.part(lead, "stands").ID, store.FailureCategoryAgentError); err != nil { // which no retry helps
		t.Fatal(err)
	}
	b.carry()
	b.wantParts(lead, "works: cancelled, stands: done, queued: done")
	if exists(filepath.Join(b.cfg.WorktreesDir, worked.ID.String())) {
		t.Error("the copy of the cancelled part is still there")
	}
	if exists(late) {
		t.Error("the agent of the cancelled part has worked on")
	}
	got := b.task(lead)
	if len(got.Plan) != 2 || got.Plan[1].Why != "One is enough." || !slices.Equal(got.Plan[1].Changed, []string{"stands"}) || !slices.Equal(got.Plan[1].Cancelled, []string{"works"}) || *got.Result != "all there" {
		t.Errorf("the task has %q and the plan %+v", *got.Result, got.Plan)
	}
	if part := b.part(lead, "stands"); !part.Part.Small || part.Prompt != "find it in b.go" {
		t.Errorf("the changed part is %+v", part.Part)
	}
}

// A part that its lead takes for simple work runs on the model for titles and summaries.
func TestParts_SimpleWorkOnASmallModel(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, splits(t), withEnv(t, "WALLFACER_MODEL=claude/opus", "WALLFACER_SMALL_MODEL=claude/sonnet"))
	lead := b.addSplitTask()
	b.follow(among(thePart("readers", says("a.go")), thePart("limits", says("none")), thePart("gaps", says("all")), rule{Replies: []reply{plans("I split it.", lookers), says("done")}}))
	b.run(lead)
	b.carry()
	for name, model := range map[string]string{"readers": "opus", "limits": "sonnet"} {
		wantIn(t, "how "+name+" was started", b.launchedWith(fmt.Sprintf("Your part is %q", name))[0], "--model "+model)
	}
}

// A part that failed and is simple work after all begins again on the small model, also when that
// is of another program.
func TestParts_TurnOutToBeSimple(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, splits(t), withEnv(t, "WALLFACER_MODEL=claude/opus", "WALLFACER_SMALL_MODEL=openai/gpt-5"))
	lead := b.addSplitTask()
	breaks := reply{Stdout: started, Stderr: "segfault", Exit: 3}
	b.follow(among(
		thePart("a", breaks, codexSays("a.go")), thePart("b", says("nothing")),
		rule{Replies: []reply{
			plans("I split it.", `{"parts": [{"name": "a", "do": "find", "reads": true}, {"name": "b", "do": "look", "reads": true}]}`),
			plans("It is simple.", `{"parts": [{"name": "a", "do": "find it in a.go", "size": "small"}]}`),
			says("done"),
		}},
	))
	b.run(lead)
	part := b.part(lead, "a")
	if err := b.store.UpdateTaskStatus(t.Context(), part.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	b.run(part)
	if err := b.store.SetTaskFailureCategory(t.Context(), part.ID, store.FailureCategoryAgentError); err != nil { // which no retry helps
		t.Fatal(err)
	}
	b.carry()
	b.wantParts(lead, "a: done, b: done")
	if ran := b.ranOn(); !strings.HasPrefix(ran, "claude opus, claude opus, claude opus, ") || strings.Count(ran, "codex gpt-5") != 1 {
		t.Errorf("the agents ran on %q", ran)
	}
}

// The hooks, the evidence and the summary are about the whole task, so they come when no part is
// open. A part that only reads needs nothing installed and thinks of no other task, and what it has
// committed is not work.
func TestParts_TheWholeIsLookedAtInTheEnd(t *testing.T) {
	t.Parallel()
	b := serverIn(t, shipsFrom(t, here, runner.NewRepo(t)), nil, splits(t))
	b.set(func(w *workspace.Workspace) {
		w.Hooks = hooks.Hooks{hooks.Made: {{Run: "echo made"}}, hooks.Done: {{Run: "echo done"}}}
	})
	lead := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "look into the reader", FlowID: "split", Criteria: "- Every reader is named"})
	look := edits("a.go reads it", "trash.txt", "x")
	has := filepath.Join(t.TempDir(), "has")
	look.Git = [][]string{{"add", "-A"}, {"commit", "-q", "-m", "trash"}, {"-c", `alias.has=!ls "$WALLFACER_TASK_DIR" >"$1" #`, "has", has}}
	first := plans("I split it.", `{"parts": [{"name": "a", "do": "find", "reads": true}, {"name": "b", "do": "find", "reads": true}]}`)
	first.Files["work.txt"] = "begun"
	b.follow(among(
		thePart("a", look), thePart("b", says("nothing")),
		rule{Replies: []reply{first, shown(says("a.go"))}},
	))
	if got := b.run(lead); outcomes(got) != "echo made: passed" || got.Turns != 1 || len(b.launches()) != len(b.taskLaunches()) {
		t.Errorf("while its parts are open, the task has the runs %q after %d turns, and %d summaries", outcomes(got), got.Turns, len(b.launches())-len(b.taskLaunches()))
	}
	b.carry()
	b.wantParts(lead, "a: done, b: done")
	if got := b.task(lead); outcomes(got) != "echo made: passed, echo done: passed" || got.Turns != 2 || len(b.launches()) != len(b.taskLaunches())+1 {
		t.Errorf("in the end the task has the runs %q after %d turns, and %d summaries", outcomes(got), got.Turns, len(b.launches())-len(b.taskLaunches()))
	}
	part := b.part(lead, "a")
	if commits, err := runner.TaskCommits(t.Context(), computer.New(), b.store, part.ID); len(part.Hooks) > 0 || len(commits) > 0 || err != nil {
		t.Errorf("the part has the runs %q and the commits %v, %v", outcomes(part), commits, err)
	}
	if files := readFile(has); !exists(filepath.Join(b.taskDir(lead), "board.json")) || !strings.Contains(files, "inbox") || strings.Contains(files, "board.json") {
		t.Errorf("the lead has to know the other tasks, and the part not, which has %q", files)
	}
}

// Another agent that gets a part goes on in its copy and is told what it takes over.
func TestParts_GoToAnotherAgent(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, crewOf(t, inSequence))
	lead, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	part, copied := b.withWorktrees(b.addPart(lead, "a"), store.TaskStatusInProgress)
	b.follow(among(
		rule{Match: writer, Replies: []reply{says("done")}}, thePart("a", writes("I am stuck", "to: lead\nasks: yes\n\nWhat now?")),
		rule{Replies: []reply{says("Another one does it"), says("done")}},
	))
	b.run(part)
	split := store.Split{Change: []store.PartChange{{ID: part.ID, Prompt: "do it well", FlowID: "agent/writer", Part: *part.Part}}}
	if err := b.store.SplitWork(context.Background(), lead.ID, split); err != nil {
		t.Fatal(err)
	}
	b.carry()
	ran := b.taskLaunches()
	i := slices.IndexFunc(ran, func(l launch) bool { return strings.Contains(strings.Join(l.Args, " "), writer) })
	if i < 0 {
		t.Fatal("no second agent has worked")
	}
	told := strings.Join(ran[i].Args, " ")
	wantIn(t, "the first agent", b.told(0), "You do one part of a task")
	wantIn(t, "the second agent", told, "Another agent has worked on this part before you", "I am stuck", "do it well")
	if !sameFile(ran[i].Dir, copied) || strings.Contains(told, "--resume") {
		t.Errorf("the second agent works in %s, want %s, in a conversation of its own", ran[i].Dir, copied)
	}
}

// What a lead wants to have checked is asked for once, although a part that reads changes nothing.
func TestParts_ShowWhatTheyWereAskedFor(t *testing.T) {
	t.Parallel()
	const all = `{"requirements": [{"given": 1, "by": "output", "run": "grep -r Get", "after": "a.go:1"}]}`
	b := newBench(t, []string{runner.NewRepo(t)}, nil, splits(t))
	lead := b.addSplitTask()
	shows := says("I have checked it")
	shows.Files = map[string]string{"$WALLFACER_TASK_DIR/evidence/evidence.json": all}
	b.follow(among(
		rule{Match: "This is missing in", Replies: []reply{shows}},
		thePart("a", says("a.go reads it")), thePart("b", says("nothing")),
		rule{Replies: []reply{plans("I split it.", `{"parts": [{"name": "a", "do": "find", "reads": true, "done": ["- Every place is named"]}, {"name": "b", "do": "find", "reads": true}]}`), says("done")}},
	))
	b.run(lead)
	b.carry()
	a := b.part(lead, "a")
	if *a.Result != "a.go reads it" || a.Turns != 2 || a.Status != store.TaskStatusDone {
		t.Errorf("the part is %s with %q after %d turns", a.Status, *a.Result, a.Turns)
	}
	wantIn(t, "what the part is told at first", b.launchedWith(`Your part is "a"`)[0], "\n1. - Every place is named")
	wantIn(t, "what is asked for", b.launchedWith("This is missing in")[0], "The file is missing.")
	if first := b.launchedWith(`Your part is "b"`); len(first) != 1 || strings.Contains(first[0], "evidence.json") {
		t.Errorf("a part that has nothing to show was started %d times and told to show it: %q", len(first), first)
	}
	wantIn(t, "what the lead can read", readFile(b.stateOf(lead)["a"].Evidence), "grep -r Get")
}

// The parts of a task in several folders, one of them without git and one that is a repository only
// since the task works there, have a copy of each with what the lead has changed.
func TestParts_InEveryFolder(t *testing.T) {
	t.Parallel()
	repo, plain, late := runner.NewRepo(t), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(plain, "notes.txt"), "old")
	writeFile(t, filepath.Join(late, "late.txt"), "old")
	b := newBench(t, []string{repo, plain, late}, nil, splits(t))
	lead, _ := b.withWorktrees(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "look", FlowID: "split"}), store.TaskStatusInProgress)
	testrepo.Init(t, late)
	testrepo.Git(t, late, "add", "-A")
	testrepo.Git(t, late, "commit", "-qm", "begin")
	first := plans("I split it.", `{"parts": [{"name": "a", "do": "find", "reads": true}, {"name": "b", "do": "find", "reads": true}]}`)
	first.Files[filepath.Join(lead.WorktreePaths[late], "late.txt")] = "new"
	first.Files[filepath.Join(lead.WorktreePaths[repo], "code.txt")], first.Files[filepath.Join(lead.WorktreePaths[plain], "notes.txt")] = "new", "new"
	stays := writes("I need a word.", "to: lead\nasks: yes\n\nWhich?")
	b.follow(among(thePart("a", stays), rule{Replies: []reply{first}}))
	b.run(lead)
	part := b.part(lead, "a")
	if err := b.store.UpdateTaskStatus(context.Background(), part.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	copies := b.run(part).WorktreePaths
	if got := readFile(filepath.Join(copies[repo], "code.txt")) + readFile(filepath.Join(copies[plain], "notes.txt")) + readFile(filepath.Join(copies[late], "late.txt")); got != "newnewnew" {
		t.Errorf("the part finds %q in its copies %v", got, copies)
	}
	if now := readFile(filepath.Join(plain, "notes.txt")) + readFile(filepath.Join(late, "late.txt")); now != "oldold" || exists(filepath.Join(repo, "code.txt")) {
		t.Error("the folders of the person have changed")
	}
}
