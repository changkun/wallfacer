// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// fleet adds three agents and the fleet "crew" with the given steps. The writer
// and the checker ask for the workspace, the thinker does not. Each says its
// name in its prompt, by which a rule can tell them apart.
func fleet(t *testing.T, steps string) func(*runner.RunnerConfig) {
	t.Helper()
	return func(c *runner.RunnerConfig) {
		for name, needs := range map[string]string{"writer": "workspace.write", "checker": "workspace.read", "thinker": ""} {
			writeFile(t, filepath.Join(c.AgentsDir, name+".yaml"),
				fmt.Sprintf("slug: %[1]s\ntitle: %[1]s\nprompt_tmpl: I am the %[1]s\ncapabilities: [%[2]s]\n", name, needs))
		}
		writeFile(t, filepath.Join(c.FlowsDir, "crew.yaml"), "slug: crew\nname: Crew\nsteps:\n"+steps)
	}
}

const (
	writer  = "I am the writer"
	checker = "I am the checker"
	thinker = "I am the thinker"
)

// fleetRules answers the runner's own agents, and those of the fleet in order.
func fleetRules(replies ...reply) []rule {
	return append([]rule{{Match: commitPrompt, Replies: []reply{says("add the file")}}}, taskRules(replies...)...)
}

// crew returns who was launched for the task, in order.
func (b *bench) crew() string {
	b.t.Helper()
	var who []string
	for _, l := range b.taskLaunches() {
		line := strings.Join(l.Args, " ")
		i := slices.IndexFunc([]string{writer, checker, thinker}, func(name string) bool { return strings.Contains(line, name) })
		who = append(who, []string{"other", "writer", "checker", "thinker"}[i+1])
	}
	return strings.Join(who, " ")
}

func (b *bench) addFleetTask(opts store.TaskCreateOptions) *store.Task {
	b.t.Helper()
	opts.FlowID = "crew"
	return b.addTask(store.TaskStatusInProgress, opts)
}

const inSequence = "  - agent_slug: writer\n  - agent_slug: checker\n  - agent_slug: thinker\n    input_from: checker\n"

// TestEdge_FleetWorksOnABranch checks a fleet with a fixed sequence: its agents
// work in the task's worktree or not in any folder of the user, each leaves a
// turn, and the task waits with the last answer. The user's folder is as it was
// until the task is committed.
func TestEdge_FleetWorksOnABranch(t *testing.T) {
	t.Parallel()
	for name, folder := range map[string]func(*testing.T) string{
		"repository": runner.NewRepo,
		"plain folder": func(t *testing.T) string {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "README.md"), "start\n")
			return dir
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ws := folder(t)
			b := newBench(t, []string{ws}, fleetRules(
				reply{Files: map[string]string{"new.txt": "written\n"}, Stdout: says("wrote it").Stdout}, says("it is good"), says("all done"),
			), fleet(t, inSequence))
			head := ""
			if name == "repository" {
				head = git(t, ws, "rev-parse", "HEAD")
			}
			task := b.addFleetTask(store.TaskCreateOptions{})
			task = b.run(task, task.Prompt, "")

			if task.Status != store.TaskStatusWaiting || text(task.Result) != "all done" || text(task.SessionID) != "s1" {
				t.Fatalf("status %s, result %q, session %q, want it to wait with the last answer", task.Status, text(task.Result), text(task.SessionID))
			}
			if exists(filepath.Join(ws, "new.txt")) {
				t.Error("the user's folder has the file before the commit")
			}
			if head != "" && (git(t, ws, "status", "--porcelain") != "" || git(t, ws, "rev-parse", "HEAD") != head) {
				t.Error("the user's repository changed before the commit")
			}
			worktree := task.WorktreePaths[ws]
			ran := b.taskLaunches()
			if b.crew() != "writer checker thinker" || !sameFile(ran[0].Dir, worktree) || !sameFile(ran[1].Dir, worktree) {
				t.Fatalf("%s ran in %v, want the first two in %s", b.crew(), ran, worktree)
			}
			here, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			for _, dir := range []string{here, ws, worktree} {
				if sameFile(ran[2].Dir, dir) {
					t.Errorf("the thinker, which asks for no folder, ran in %s", dir)
				}
			}
			if exists(ran[2].Dir) {
				t.Errorf("%s is left", ran[2].Dir)
			}
			if got := strings.Join(ran[2].Args, " "); !strings.Contains(got, thinker+"\n\nit is good") {
				t.Errorf("the thinker got %q, want the checker's answer", got)
			}
			if task.Turns != 3 || task.Usage.CostUSD < 1.5 {
				t.Errorf("%d turns for $%v, want three with their cost", task.Turns, task.Usage.CostUSD)
			}
			for n, want := range []string{"wrote it", "it is good", "all done"} {
				if got := b.turn(task, n+1); !strings.Contains(got, want) {
					t.Errorf("turn %d = %q, want %q", n+1, got, want)
				}
			}

			if err := b.Commit(task.ID, text(task.SessionID)); err != nil {
				t.Fatal(err)
			}
			if got := readFile(filepath.Join(ws, "new.txt")); got != "written\n" {
				t.Errorf("after the commit the file is %q", got)
			}
		})
	}
}

// turn returns the stored output of a turn.
func (b *bench) turn(task *store.Task, n int) string {
	b.t.Helper()
	data, err := b.store.ReadBlob(task.ID, fmt.Sprintf("outputs/turn-%04d.json", n))
	if err != nil {
		return "<none>"
	}
	return string(data)
}

// TestEdge_FleetKeepsTheBudget checks that a fleet starts no further step once
// the task has spent its limit, also after a step that may fail and in the
// middle of a step that was cut off.
func TestEdge_FleetKeepsTheBudget(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		steps string
		first reply
	}{
		"between steps":          {inSequence, says("wrote it")},
		"the step may fail":      {"  - agent_slug: writer\n    optional: true\n  - agent_slug: checker\n", says("wrote it")},
		"the agent failed":       {inSequence, ends("no way", "", true)},
		"the step was cut off":   {inSequence, ends("wrote half", "max_tokens", false)},
		"nothing else is to do":  {"  - agent_slug: writer\n", says("wrote it")},
		"the last one was tried": {"  - agent_slug: writer\n    optional: true\n", ends("no way", "", true)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, fleetRules(tc.first, says("too much")), fleet(t, tc.steps))
			task := b.run(b.addFleetTask(store.TaskCreateOptions{MaxCostUSD: 0.4}), "go", "")
			if task.Status != store.TaskStatusWaiting || task.FailureCategory != store.FailureCategoryBudget || b.crew() != "writer" {
				t.Errorf("status %s, category %q, launched %q, want one agent and a task that waits for more budget", task.Status, task.FailureCategory, b.crew())
			}
			if !strings.Contains(b.events(task, store.EventTypeSystem), "budget_exceeded") {
				t.Error("the timeline does not name the budget")
			}
		})
	}
}

// TestEdge_StopAFleet checks a task that is stopped while a step works: the
// agent ends, no other starts, and a cancelled task stays cancelled. The stop
// comes before the task is stored as cancelled.
func TestEdge_StopAFleet(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		steps  string
		cancel bool
		want   store.TaskStatus
	}{
		"cancelled":               {inSequence, true, store.TaskStatusCancelled},
		"during an optional step": {"  - agent_slug: writer\n    optional: true\n  - agent_slug: checker\n", false, store.TaskStatusFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, fleetRules(reply{Hold: true}, says("too late")), fleet(t, tc.steps))
			task := b.addFleetTask(store.TaskCreateOptions{})
			b.RunBackground(task.ID, "go", "", false)
			runner.WaitUntil(t, "the writer works", func() bool { return len(b.launches()) == 1 })
			if tc.cancel {
				if err := b.store.CancelTask(context.Background(), task.ID); err != nil {
					t.Fatal(err)
				}
			}
			b.StopAgents(task.ID)
			b.settle()
			if got := b.task(task); got.Status != tc.want || b.crew() != "writer" {
				t.Errorf("status %s after %q, want %s after the writer alone", got.Status, b.crew(), tc.want)
			}
		})
	}
}

// TestEdge_FleetStartsOver checks that a retry, and a round with feedback, go
// through the whole sequence again in the same worktree, and that the first
// agent is told what the round is for.
func TestEdge_FleetStartsOver(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply, oversightReply, oversightReply}},
		{Match: writer, Replies: []reply{{Files: map[string]string{"new.txt": "written\n"}, Stdout: says("wrote it").Stdout}, says("wrote again"), says("and again")}},
		{Match: checker, Replies: []reply{{Exit: 1, Stderr: "segfault"}, says("good"), says("better")}},
	}, fleet(t, "  - agent_slug: writer\n  - agent_slug: checker\n"))
	task := b.addFleetTask(store.TaskCreateOptions{})
	task = b.run(task, task.Prompt, "")
	if task.Status != store.TaskStatusFailed || task.FailureCategory != store.FailureCategoryContainerCrash || !strings.Contains(text(task.Result), "segfault") {
		t.Fatalf("status %s, category %q, result %q, want the crash", task.Status, task.FailureCategory, text(task.Result))
	}
	if text(task.SessionID) != "s1" || task.Turns != 2 {
		t.Errorf("session %q after %d turns, want the writer's after two", text(task.SessionID), task.Turns)
	}
	worktree := task.WorktreePaths[b.cfg.Workspaces[0]]

	if err := b.store.AutoRetryTask(context.Background(), task.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.store.UpdateTaskStatus(context.Background(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	task = b.run(task, task.Prompt, text(task.SessionID))
	if task.Status != store.TaskStatusWaiting || text(task.Result) != "good" || b.crew() != "writer checker writer checker" {
		t.Fatalf("status %s, result %q after %q, want a second round", task.Status, text(task.Result), b.crew())
	}

	if err := b.store.UpdateTaskStatus(context.Background(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	turns := task.Turns
	task = b.run(task, "add a test", text(task.SessionID))
	if text(task.Result) != "better" || task.Turns != turns+2 {
		t.Errorf("result %q after %d turns, want the third round after the %d before", text(task.Result), task.Turns, turns)
	}
	ran := b.taskLaunches()
	if got := strings.Join(ran[4].Args, " "); !strings.Contains(got, task.Prompt+"\n\nadd a test") {
		t.Errorf("the writer got %q, want the task and the feedback", got)
	}
	for _, l := range ran {
		if !sameFile(l.Dir, worktree) {
			t.Errorf("an agent ran in %s, want %s", l.Dir, worktree)
		}
	}
	if got := readFile(filepath.Join(worktree, "new.txt")); got != "written\n" {
		t.Errorf("the work of the first round is %q", got)
	}
}

const sideBySide = "  - agent_slug: writer\n    run_in_parallel_with: [checker]\n  - agent_slug: checker\n    run_in_parallel_with: [writer]\n"

// TestEdge_FleetSideBySide checks steps that run at the same time: each is
// listed, both are in the live log line by line, and each has a turn of its own.
func TestEdge_FleetSideBySide(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply}},
		{Match: writer, Replies: []reply{{Hold: true, Stdout: says("wrote it").Stdout}}},
		{Match: checker, Replies: []reply{{Hold: true, Stdout: says("it is good").Stdout}}},
	}, fleet(t, sideBySide))
	task := b.addFleetTask(store.TaskCreateOptions{})
	b.RunBackground(task.ID, "go", "", false)
	runner.WaitUntil(t, "both work", func() bool { return len(b.launches()) == 2 && len(b.running()) == 2 })
	seen := readLines(t, b.TaskLogReader(task.ID), 2)
	if !strings.Contains(seen, "wrote it") || !strings.Contains(seen, "it is good") {
		t.Errorf("the live log is %q, want both answers", seen)
	}
	b.release()
	b.settle()
	task = b.task(task)
	if task.Status != store.TaskStatusWaiting || text(task.Result) != "it is good" || task.Turns != 2 {
		t.Errorf("status %s, result %q, %d turns, want the answer of the last step in the list", task.Status, text(task.Result), task.Turns)
	}
	if both := b.turn(task, 1) + b.turn(task, 2); !strings.Contains(both, "wrote it") || !strings.Contains(both, "it is good") {
		t.Errorf("the turns are %q", both)
	}
}

// readLines reads n lines of a live log.
func readLines(t *testing.T, log *livelog.Reader, n int) string {
	t.Helper()
	if log == nil {
		t.Fatal("there is no live log")
	}
	seen := ""
	for strings.Count(seen, "\n") < n {
		chunk, err := log.ReadChunk(context.Background())
		if err != nil {
			t.Fatalf("live log after %q: %v", seen, err)
		}
		seen += string(chunk)
	}
	return seen
}

// TestEdge_StopAFleetSideBySide checks that a task whose steps run at the same
// time can be stopped after one of them has ended.
func TestEdge_StopAFleetSideBySide(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: writer, Replies: []reply{says("wrote it")}},
		{Match: checker, Replies: []reply{{Hold: true, Stdout: started}}},
	}, fleet(t, sideBySide))
	task := b.addFleetTask(store.TaskCreateOptions{})
	b.RunBackground(task.ID, "go", "", false)
	runner.WaitUntil(t, "the writer has ended", func() bool {
		return len(b.launches()) == 2 && strings.Contains(b.turn(task, 1)+b.turn(task, 2), "wrote it") && len(b.running()) == 1
	})
	if b.TaskLogReader(task.ID) == nil {
		t.Error("the live log is gone while the checker works")
	}
	if err := b.store.CancelTask(context.Background(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.StopAgents(task.ID)
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusCancelled {
		t.Errorf("status %s, want cancelled", got.Status)
	}
}

// TestEdge_TestOfAFleetsWork checks that a test of a task that waits after a
// fleet has one agent, the tester, and stores its verdict.
func TestEdge_TestOfAFleetsWork(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, fleetRules(says("wrote it"), says("it is good"), says("all done"), says("**PASS**")), fleet(t, inSequence))
	task := b.run(b.addFleetTask(store.TaskCreateOptions{}), "go", "")
	ctx := context.Background()
	if err := b.store.UpdateTaskTestRun(ctx, task.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.store.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	task = b.run(task, "check the work", "")
	if task.Status != store.TaskStatusWaiting || task.LastTestResult != "pass" || text(task.Result) != "all done" {
		t.Errorf("status %s, verdict %q, result %q, want a pass beside the fleet's answer", task.Status, task.LastTestResult, text(task.Result))
	}
	ran := b.taskLaunches()
	if b.crew() != "writer checker thinker other" || !sameFile(ran[3].Dir, task.WorktreePaths[b.cfg.Workspaces[0]]) {
		t.Errorf("launched %q, the last in %s, want one tester in the worktree", b.crew(), ran[len(ran)-1].Dir)
	}
}

// TestEdge_FleetLikeImplement checks a copy of the built-in fleet: the tester
// is asked to verify the work, and the title, the summary and the commit
// message come when they do for every task, not from agents in the sequence.
func TestEdge_FleetLikeImplement(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, fleetRules(says("wrote it"), says("**PASS**")),
		fleet(t, "  - agent_slug: impl\n  - agent_slug: test\n"+
			"  - agent_slug: commit-msg\n    run_in_parallel_with: [title, oversight]\n"+
			"  - agent_slug: title\n    run_in_parallel_with: [commit-msg, oversight]\n"+
			"  - agent_slug: oversight\n    run_in_parallel_with: [commit-msg, title]\n"))
	task := b.addFleetTask(store.TaskCreateOptions{Criteria: "it compiles"})
	task = b.run(task, task.Prompt, "")
	if task.Status != store.TaskStatusWaiting || text(task.Result) != "**PASS**" || task.Turns != 2 {
		t.Fatalf("status %s, result %q, %d turns, want it to wait after two", task.Status, text(task.Result), task.Turns)
	}
	got := strings.Join(b.taskLaunches()[1].Args, " ")
	for _, want := range []string{"test verification agent", task.Prompt, "it compiles", "wrote it"} {
		if !strings.Contains(got, want) {
			t.Errorf("the tester was not told %q: %q", want, got)
		}
	}
	if o, err := b.store.GetOversight(task.ID); err != nil || o.Status != store.OversightStatusReady {
		t.Errorf("summary %+v, error %v, want it ready", o, err)
	}
}

// TestEdge_AStepGoesOnAfterACut checks a step whose agent is cut off at the
// limit of one answer: it goes on in its session, and the next step gets the
// end of what it said.
func TestEdge_AStepGoesOnAfterACut(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, fleetRules(ends("the first half", "max_tokens", false), says("the rest"), says("all done")),
		fleet(t, "  - agent_slug: checker\n  - agent_slug: thinker\n    input_from: checker\n"))
	task := b.run(b.addFleetTask(store.TaskCreateOptions{}), "go", "")
	ran := b.taskLaunches()
	if task.Status != store.TaskStatusWaiting || task.Turns != 3 || len(ran) != 3 {
		t.Fatalf("status %s after %d turns and %d launches, want three", task.Status, task.Turns, len(ran))
	}
	if got := strings.Join(ran[1].Args, " "); !strings.Contains(got, "--resume s1") {
		t.Errorf("the second launch is %q, want it to go on in the session", got)
	}
	if got := strings.Join(ran[2].Args, " "); !strings.Contains(got, "the rest") {
		t.Errorf("the thinker got %q, want the end of the answer", got)
	}
}

// TestEdge_ACutStepThatCodexTakesOver checks a step that was cut off and whose
// harness is then at its limit: codex, which knows nothing of the conversation,
// gets the whole prompt of the step.
func TestEdge_ACutStepThatCodexTakesOver(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, fleetRules(ends("the first half", "max_tokens", false), ends("You have hit your limit", "", true), codexSays("done")),
		fleet(t, "  - agent_slug: writer\n"))
	task := b.addFleetTask(store.TaskCreateOptions{})
	task = b.run(task, task.Prompt, "")
	ran := b.taskLaunches()
	if text(task.Result) != "done" || len(ran) != 3 || ran[2].Harness != "codex" {
		t.Fatalf("result %q after %d launches, want codex to finish the work", text(task.Result), len(ran))
	}
	if got := strings.Join(ran[2].Args, " "); !strings.Contains(got, writer+"\n\n"+task.Prompt) {
		t.Errorf("codex got %q, want the writer's prompt", got)
	}
}
