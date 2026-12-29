// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// held is a reply that the agent gives once the bench releases it.
func held(rep reply) reply {
	rep.Hold = true
	return rep
}

// told returns the command line of the n-th turn of the task's own agent.
func (b *bench) told(n int) string {
	b.t.Helper()
	ran := b.taskLaunches()
	if n >= len(ran) {
		b.t.Fatalf("%d turns, want turn %d", len(ran), n+1)
	}
	return strings.Join(ran[n].Args, " ")
}

// TestEdge_AMessageDuringATurnStartsTheNext checks what is said while the agent
// works: it is read once, in the same conversation, in a turn that follows
// without the task waiting in between.
func TestEdge_AMessageDuringATurnStartsTheNext(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(says("first")), says("second")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	b.say(task, "also the docs")
	b.say(task, "and the changelog")
	b.release()
	b.settle()

	got := b.task(task)
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "second" || got.Turns != 2 || len(got.Inbox) != 0 {
		t.Errorf("status %s, result %q after %d turns, %d messages left", got.Status, text(got.Result), got.Turns, len(got.Inbox))
	}
	second := b.told(1)
	for _, want := range []string{"--resume s1", "also the docs", "and the changelog", "Message from the person you work for"} {
		if !strings.Contains(second, want) {
			t.Errorf("the second turn was told %q, want %q in it", second, want)
		}
	}
	if waited := strings.Count(b.events(task, store.EventTypeStateChange), `"to":"waiting"`); waited != 1 {
		t.Errorf("the task waited %d times, want once, at the end", waited)
	}
}

// TestEdge_AMessageAfterAFailureGoesOn checks a task whose turn failed while a
// message waited, and one that is written to after it failed.
func TestEdge_AMessageAfterAFailureGoesOn(t *testing.T) {
	t.Parallel()
	broken := reply{Stdout: started, Stderr: "segfault", Exit: 3}
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(broken), broken, says("done")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	b.say(task, "mind the tests")
	b.release()
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusFailed || got.Turns != 2 {
		t.Fatalf("status %s after %d turns, want the second failure", got.Status, got.Turns)
	}

	got := b.tell(task, "try again")
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "done" {
		t.Fatalf("status %s, result %q, want the answer", got.Status, text(got.Result))
	}
	// The first message was given to a turn that never answered.
	for _, want := range []string{"mind the tests", "try again"} {
		if third := b.told(2); !strings.Contains(third, want) {
			t.Errorf("the third turn was told %q, want %q in it", third, want)
		}
	}
}

// TestEdge_StopAndReadNow checks a turn that its person ends to be heard: the
// next one starts at once with the message, and without one the task waits.
func TestEdge_StopAndReadNow(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(reply{Stdout: started}), says("heard"), reply{Hold: true}))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	b.say(task, "not that file")
	b.StopAgents(task.ID)
	b.settle()
	got := b.task(task)
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "heard" || !strings.Contains(b.told(1), "not that file") {
		t.Fatalf("status %s, result %q, told %q", got.Status, text(got.Result), b.told(1))
	}

	b.say(task, "once more")
	runner.WaitUntil(t, "the agent works again", func() bool { return len(b.taskLaunches()) == 3 })
	b.StopAgents(task.ID)
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || text(got.Result) != "heard" || got.FailureCategory != "" {
		t.Errorf("status %s, result %q, category %q, want the task to wait with its last answer", got.Status, text(got.Result), got.FailureCategory)
	}
}

// TestEdge_AStoppedTaskWaits checks a turn that its person ends for good: the task waits with
// the message that is still unread, and also when it was stopped before its agent had begun.
func TestEdge_AStoppedTaskWaits(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(reply{Stdout: started, Hold: true}, says("heard")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	b.say(task, "not that file")
	stop := func() {
		if err := b.store.StopTurn(t.Context(), task.ID); err != nil {
			t.Fatal(err)
		}
		b.StopAgents(task.ID)
	}
	stop()
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || got.FailureCategory != store.FailureCategoryStopped || len(got.WaitingMessages()) != 1 || len(b.taskLaunches()) != 1 {
		t.Fatalf("status %s, category %q, %d messages wait after %d turns", got.Status, got.FailureCategory, len(got.WaitingMessages()), len(b.taskLaunches()))
	}

	got := b.tell(task, "go on")
	if got.Status != store.TaskStatusWaiting || got.FailureCategory != "" || text(got.Result) != "heard" {
		t.Fatalf("status %s, category %q, result %q, want the answer", got.Status, got.FailureCategory, text(got.Result))
	}
	if told := b.told(1); !strings.Contains(told, "not that file") || !strings.Contains(told, "go on") {
		t.Errorf("the agent was told %q, want both messages", told)
	}

	turns := len(b.taskLaunches())
	if err := b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	stop()
	b.RunBackground(task.ID)
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || !got.IsStopped() || len(b.taskLaunches()) != turns {
		t.Errorf("status %s, stopped %t, %d turns more, want none", got.Status, got.IsStopped(), len(b.taskLaunches())-turns)
	}
}

// TestEdge_AMessageDuringATestIsReadAfterIt checks that a test is not told what
// is said to the task, and that the task's own agent reads it right after,
// together with why the test failed.
func TestEdge_AMessageDuringATestIsReadAfterIt(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(says("**FAIL** the button is dead")), says("fixed")))
	task, _ := b.addWorktreeTask(store.TaskStatusInProgress)
	if err := b.store.UpdateTaskResult(t.Context(), task.ID, "made a button", "s1", "end_turn", 1); err != nil {
		t.Fatal(err)
	}
	if err := b.store.UpdateTaskTestRun(t.Context(), task.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	b.TestBackground(task.ID, "verify it")
	runner.WaitUntil(t, "the test runs", func() bool { return len(b.launches()) == 1 })
	b.say(task, "make it green")
	b.release()
	b.settle()

	got := b.task(task)
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "fixed" || got.LastTestResult != "" || got.IsTestRun {
		t.Errorf("status %s, result %q, verdict %q", got.Status, text(got.Result), got.LastTestResult)
	}
	if first := b.told(0); strings.Contains(first, "make it green") {
		t.Errorf("the test was told %q", first)
	}
	for _, want := range []string{"--resume s1", "make it green", "the button is dead"} {
		if second := b.told(1); !strings.Contains(second, want) {
			t.Errorf("the agent was told %q, want %q in it", second, want)
		}
	}
}

// TestEdge_AMessageOutlivesTheServer checks a message that was accepted while a
// turn ran in a server that then ended: the next server delivers it, once.
func TestEdge_AMessageOutlivesTheServer(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, taskRules(held(says("never read")), says("after the restart")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	b.say(task, "keep the old name")
	b.Shutdown()
	b.store.Close()

	for range 2 { // the second start finds nothing to say
		again, err := storetest.NewFileStore(t, b.data)
		if err != nil {
			t.Fatal(err)
		}
		b.store = again
		b.Runner = runner.NewRunner(again, b.cfg)
		b.RecoverOrphanedTasks(context.Background(), again)
		b.carry()
		if got := b.task(task); text(got.Result) != "after the restart" || got.Status != store.TaskStatusWaiting {
			t.Errorf("status %s, result %q, want the answer to the message", got.Status, text(got.Result))
		}
		b.Shutdown()
		again.Close()
	}
	if n := len(b.taskLaunches()); n != 2 {
		t.Errorf("%d turns, want the message to be read once", n)
	}
	if second := b.told(1); !strings.Contains(second, "keep the old name") || !strings.Contains(second, "--resume s1") {
		t.Errorf("the turn after the restart was told %q, want it to go on in its conversation", second)
	}
}

// TestEdge_AUsedUpBudgetHoldsNoMessage checks that what is said to a task starts its next
// turn also when the task has used more than its budget.
func TestEdge_AUsedUpBudgetHoldsNoMessage(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, taskRules(held(says("long")), says("short")))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Budget: store.Budget{CostUSD: 0.1}})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.launches()) == 1 })
	b.say(task, "be short")
	b.release()
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || text(got.Result) != "short" || len(got.Inbox) != 0 || !strings.Contains(b.told(1), "be short") {
		t.Errorf("status %s, result %q, %d messages left, told %q", got.Status, text(got.Result), len(got.Inbox), b.told(1))
	}
}

// TestEdge_MessagesReachASteppedFlow checks a task whose agents work one after
// the other: what is said while they do starts another round.
func TestEdge_MessagesReachASteppedFlow(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: oversightPrompt, Replies: []reply{oversightReply, oversightReply}},
		{Match: writer, Replies: []reply{held(says("wrote it")), says("wrote again")}},
		{Match: checker, Replies: []reply{says("good"), says("better")}},
	}, crewOf(t, "  - agent_slug: writer\n  - agent_slug: checker\n"))
	task := b.addCrewTask(store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the writer works", func() bool { return len(b.launches()) == 1 })
	b.say(task, "add a test")
	b.release()
	b.settle()
	if got := b.task(task); text(got.Result) != "better" || got.Status != store.TaskStatusWaiting || b.crew() != "writer checker writer checker" {
		t.Errorf("status %s, result %q after %q, want a second round", got.Status, text(got.Result), b.crew())
	}
	if third := b.told(2); !strings.Contains(third, "add a test") {
		t.Errorf("the second round was told %q", third)
	}
}

// TestEdge_ManyMessagesAtOnceAreAllRead checks messages that arrive around the
// end of a turn, from several places: each is read, and none twice.
func TestEdge_ManyMessagesAtOnceAreAllRead(t *testing.T) {
	t.Parallel()
	var replies []reply
	const n = 8
	for i := range n + 1 {
		replies = append(replies, says(fmt.Sprintf("answer %d", i)))
	}
	b := newBench(t, []string{runner.NewRepo(t)}, []rule{
		{Match: oversightPrompt, Replies: append([]reply(nil), manyOversights(n+1)...)},
		{Match: "", Replies: replies},
	})
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{})
	b.RunBackground(task.ID)
	done := make(chan struct{})
	for i := range n {
		go func() {
			defer func() { done <- struct{}{} }()
			b.say(task, fmt.Sprintf("<message %d>", i))
		}()
	}
	for range n {
		<-done
	}
	runner.WaitUntil(t, "every message is read", func() bool {
		got := b.task(task)
		return got.Status == store.TaskStatusWaiting && len(got.Inbox) == 0
	})
	b.settle()
	var all strings.Builder
	for i := range b.taskLaunches() {
		all.WriteString(b.told(i) + "\n")
	}
	for i := range n {
		if got := strings.Count(all.String(), fmt.Sprintf("<message %d>", i)); got != 1 {
			t.Errorf("message %d was read %d times", i, got)
		}
	}
}

func manyOversights(n int) []reply {
	out := make([]reply, n)
	for i := range out {
		out[i] = oversightReply
	}
	return out
}
