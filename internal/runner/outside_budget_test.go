// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// budgetFile is where the agent of a task reads how much is used.
func (b *bench) budgetFile(task *store.Task) string {
	return filepath.Join(b.cfg.WorktreesDir, task.ID.String(), ".task", "budget.md")
}

// waitForBudget waits until the file says something.
func (b *bench) waitForBudget(task *store.Task, want string) {
	b.t.Helper()
	runner.WaitUntil(b.t, fmt.Sprintf("the file says %q", want), func() bool { return exists(b.budgetFile(task)) && readFile(b.budgetFile(task)) == want })
}

// asked is a request of claude to its model, which it tells of while it works. It read 1,500
// thousand tokens, most of them from the cache.
const asked = `{"type":"assistant","session_id":"s1","message":{"id":"msg_1","content":[{"type":"text","text":"Let me look."}],` +
	`"usage":{"input_tokens":100000,"cache_read_input_tokens":1400000,"output_tokens":9}}}` + "\n"

// workedFor gives a task time in which agents have worked on it before.
func (b *bench) workedFor(task *store.Task, d time.Duration) {
	b.t.Helper()
	if err := b.store.AddWorked(b.t.Context(), task.ID, d); err != nil {
		b.t.Fatal(err)
	}
}

// TestEdge_AnAgentKnowsItsBudget checks what the agent of a task with a budget is told at
// first, what it reads in the middle of a turn, and that each later turn ends with what is
// used. The summary after each run costs half a dollar too.
func TestEdge_AnAgentKnowsItsBudget(t *testing.T) {
	t.Parallel()
	works := held(reply{Stdout: started + asked})
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("first"), works, ends("more to say", "max_tokens", false), says("last")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{Minutes: 45, CostUSD: 5}})
	task = b.run(task)

	file := b.budgetFile(task)
	about := "This task has a budget of about 45 minutes and $5.00. It is a guide, and nothing stops you when it is used up. How much is used stands in " + file
	if first := b.told(0); !strings.Contains(first, about) || strings.Contains(first, "Used of the budget") {
		t.Errorf("the agent is told %q, want its budget and nothing that is used", first)
	}
	if got, want := readFile(file), "time: 0 of 45 minutes\ncost: $0.50 of $5.00\ntokens: 7\n"; got != want {
		t.Errorf("after the turn the file says %q, want %q", got, want)
	}

	b.say(task, "go on")
	b.waitForBudget(task, "time: 0 of 45 minutes\ncost: $1.00 of $5.00, without this turn\ntokens: 1.5 million\n")
	const used = "\n\nUsed of the budget of this task: 0 of 45 minutes and $1.00 of $5.00."
	if second := b.told(1); !strings.Contains(second, "go on\n\n") || !strings.Contains(second, used) || strings.Contains(second, about) {
		t.Errorf("the second turn is told %q, want the message and what is used", second)
	}

	b.workedFor(task, 45*time.Minute)
	b.StopAgents(task.ID)
	b.settle()
	b.tell(task, "finish")
	up := "\n\nThe budget of this task is used up: 45 of 45 minutes and $1.50 of $5.00. Bring the work to an end that can be kept, and say what is left to do."
	if third := b.told(2); !strings.Contains(third, "finish\n\n") || !strings.Contains(third, up) {
		t.Errorf("the third turn is told %q, want that the budget is used up", third)
	}
	if fourth := b.told(3); !strings.Contains(fourth, "45 of 45 minutes and $2.00 of $5.00") || !strings.Contains(fourth, "Continue where you stopped.") {
		t.Errorf("the turn after a cut is told %q, want what is used and that it goes on", fourth)
	}
}

// TestEdge_TheTimeOfABudget checks that the time in the file goes on while the agent works, and
// that it is stored by then: a server that comes after a crash goes on from there.
func TestEdge_TheTimeOfABudget(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(says("done")), held(says("again"))))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{Minutes: 45}})
	b.workedFor(task, 31*time.Minute-200*time.Millisecond)
	b.RunBackground(task.ID)
	b.waitForBudget(task, "time: 31 of 45 minutes\ncost: $0.00, without this turn\ntokens: 0, without this turn\n")
	if got := b.task(task).Worked(); got < 31*time.Minute || got > 32*time.Minute {
		t.Errorf("%s are stored while the agent works, want the full minutes", got)
	}
	b.release()
	b.settle()
	before := b.task(task).Worked()
	b.settle()
	if got := b.task(task).Worked(); got != before {
		t.Errorf("the time went from %s to %s while nobody worked", before, got)
	}

	b.holdAgain()
	b.workedFor(task, 32*time.Minute-200*time.Millisecond-before)
	b.say(task, "again")
	runner.WaitUntil(t, "the file says the minutes of another turn", func() bool {
		return strings.HasPrefix(readFile(b.budgetFile(task)), "time: 32 of 45 minutes\n")
	})
	b.release()
	b.settle()
	if got := b.task(task).Worked(); got < 32*time.Minute {
		t.Errorf("%s are stored after another turn, want its time as well", got)
	}
}

// TestEdge_ABudgetIsWrittenWhenItChanges checks that the file stays as it is while the agent
// prints and uses nothing more.
func TestEdge_ABudgetIsWrittenWhenItChanges(t *testing.T) {
	t.Parallel()
	works := held(says("done"))
	works.Talk = 10
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(works))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{CostUSD: 5}})
	b.RunBackground(task.ID)
	written := func() time.Time {
		info, err := os.Stat(b.budgetFile(task))
		if err != nil {
			t.Fatal(err)
		}
		return info.ModTime()
	}
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.running()) == 1 && b.TaskLogReader(task.ID) != nil })
	first := written()
	readLines(t, b.TaskLogReader(task.ID), 10)
	if last := written(); !last.Equal(first) {
		t.Errorf("the file was written at %s and again at %s, with nothing new", first, last)
	}
	b.release()
	b.settle()
}

// TestEdge_WithoutABudget checks that an agent is told nothing of budgets, and finds no file,
// when its task has none, also when it had one before.
func TestEdge_WithoutABudget(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(says("first")), says("second"), says("third"), says("fourth")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the time of the agent counts", func() bool { return len(b.AtWork().In("")) == 1 })
	time.Sleep(2 * time.Millisecond) // the time is stored in whole milliseconds
	b.release()
	b.settle()
	task = b.task(task)
	b.tell(task, "go on")
	for n := range 2 {
		// The folders of this test have its name.
		if told := strings.ReplaceAll(b.told(n), t.Name(), ""); strings.Contains(strings.ToLower(told), "budget") {
			t.Errorf("turn %d is told %q, want nothing of a budget", n+1, told)
		}
	}
	if exists(b.budgetFile(task)) {
		t.Error("there is a file about a budget that the task does not have")
	}
	if task.Worked() == 0 {
		t.Error("the time of the work is not counted")
	}

	set := func(budget store.Budget) {
		t.Helper()
		if err := b.store.EditTask(t.Context(), task.ID, store.TaskEdit{Budget: &budget}); err != nil {
			t.Fatal(err)
		}
	}
	set(store.Budget{Tokens: 20}) // three turns and two summaries take 35
	b.tell(task, "a budget")
	if got, want := readFile(b.budgetFile(task)), "time: 0 minutes\ncost: $2.50\ntokens: 35 of 20\n"; got != want {
		t.Errorf("the file says %q, want %q", got, want)
	}
	set(store.Budget{})
	b.tell(task, "none")
	if told := b.told(3); strings.Contains(told, "budget of this task") || exists(b.budgetFile(task)) {
		t.Errorf("without its budget the task has a file, or its agent is told %q", told)
	}
}

// TestReview_KnowsNoBudget checks that an agent which judges the work is not told of the budget,
// and that its time counts.
func TestReview_KnowsNoBudget(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("done"), says(passes)))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{Minutes: 45}}))
	reviewed := b.review(task, hooks.OneReviewer)
	if told := b.told(1); !strings.Contains(told, reviewPrompt) || strings.Contains(told, "budget") {
		t.Errorf("the reviewer is told %q", told)
	}
	if reviewed.Worked() <= task.Worked() {
		t.Errorf("the time went from %s to %s in a review, want more", task.Worked(), reviewed.Worked())
	}
}

// TestEdge_StepsShareABudget checks the agents of a flow: each is told of the budget, those
// after the first are told what is used, and time in which two work counts once.
func TestEdge_StepsShareABudget(t *testing.T) {
	t.Parallel()
	const sideBySide = "  - agent_slug: writer\n  - agent_slug: checker\n    run_in_parallel_with: [thinker]\n  - agent_slug: thinker\n    run_in_parallel_with: [checker]\n"
	b := newBench(t, []string{runner.NewRepo(t)}, crewRules(says("wrote it"), held(says("good")), held(says("fine"))), crewOf(t, sideBySide))
	task := b.addCrewTask(store.TaskCreateOptions{Budget: store.Budget{Minutes: 45}})
	begun := time.Now()
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "both work", func() bool { return len(b.running()) == 2 })
	both := time.Now()
	runner.WaitUntil(t, "they have worked for longer than the first", func() bool { return time.Since(both) > 2*both.Sub(begun) })
	b.release()
	runner.WaitUntil(t, "the work is done", func() bool { return b.task(task).Status == store.TaskStatusWaiting })
	most := time.Since(begun)
	b.settle()
	for n, used := range []bool{false, true, true} {
		told := b.told(n)
		if !strings.Contains(told, "This task has a budget of about 45 minutes.") || strings.Contains(told, "Used of the budget of this task: 0 of 45 minutes.") != used {
			t.Errorf("agent %d is told %q, want the budget, and what is used: %t", n+1, told, used)
		}
	}
	if got := b.task(task).Worked(); got < most/2 || got > most {
		t.Errorf("%s of work within %s, want the time of both once", got, most)
	}
}

// TestEdge_ASmallBudget is told in words that an agent reads right: one minute is no "1 minutes".
func TestEdge_ASmallBudget(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(says("done")))
	b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{Minutes: 1, Tokens: 25_000}}))
	if told := b.told(0); !strings.Contains(told, "a budget of about 1 minute and 25 thousand tokens.") {
		t.Errorf("the agent is told %q", told)
	}
}
