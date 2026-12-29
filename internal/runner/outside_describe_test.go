// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workspace"
	"latere.ai/x/wallfacer/internal/workspace/workspacetest"
)

// opened is a workspace that is open until it is opened anew or the test ends.
type opened struct {
	mgr   *workspace.Manager
	id    string
	store *store.Store
	leave func()
}

func newOpened(t *testing.T, mgr *workspace.Manager) *opened {
	t.Helper()
	ws, err := mgr.Create("", []string{t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	o := &opened{mgr: mgr, id: ws.ID, leave: func() {}}
	o.anew(t)
	return o
}

// anew leaves the workspace and opens it when it has closed. An agent keeps it open.
func (o *opened) anew(t *testing.T) {
	t.Helper()
	before := o.store
	testwait.Until(t, func() bool {
		o.leave()
		snap, release, err := o.mgr.Open(o.id)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(release)
		o.store, o.leave = snap.Store, release
		return o.store != before
	}, "the workspace closes")
}

// describing is a bench whose tasks are described when their workspace is opened.
type describing struct {
	*bench

	tasks *opened
	other *opened // with nothing but tasks that get their title, which tells that the first one was gone through
}

func newDescribing(t *testing.T, rules []rule, configure ...func(*runner.RunnerConfig)) *describing {
	t.Helper()
	mgr := workspacetest.Manager(t, t.TempDir())
	rules = append([]rule{{Match: "look at the end", Replies: slices.Repeat([]reply{codexSays("The end")}, 20)}}, rules...)
	d := &describing{bench: newBench(t, nil, rules, append(configure, func(c *runner.RunnerConfig) { c.WorkspaceManager = mgr })...)}
	d.tasks, d.other = newOpened(t, mgr), newOpened(t, mgr)
	d.store = d.tasks.store
	return d
}

// next opens the workspace of the tasks anew and returns when its tasks were gone through.
func (d *describing) next() {
	d.t.Helper()
	d.tasks.anew(d.t)
	d.store = d.tasks.store
	d.passed()
}

// passed returns when all workspaces that are open were gone through. That happens one after the
// other in any order, so the second title in the other one, which is opened for it, comes after a
// whole round.
func (d *describing) passed() {
	d.t.Helper()
	for range 2 {
		task, err := d.other.store.CreateTaskWithOptions(d.t.Context(), store.TaskCreateOptions{
			Prompt: "look at the end", SandboxByActivity: map[store.SandboxActivity]harness.ID{store.SandboxActivityTitle: harness.Codex},
		})
		if err != nil {
			d.t.Fatal(err)
		}
		d.other.anew(d.t)
		testwait.Until(d.t, func() bool {
			got, err := d.other.store.GetTask(d.t.Context(), task.ID)
			return err == nil && got.Title == "The end"
		}, "the last title is written")
	}
}

// asked returns what the agents were started for, by a word of each prompt.
func (d *describing) asked(words ...string) []string {
	var got []string
	for _, l := range d.launches() {
		for _, word := range words {
			if strings.Contains(l.Input, word) {
				got = append(got, word)
			}
		}
	}
	return got
}

// worked is a task with a turn, that a person has not seen a summary of.
func (d *describing) worked(status store.TaskStatus, opts store.TaskCreateOptions) *store.Task {
	d.t.Helper()
	task := d.addTask(store.TaskStatusBacklog, opts)
	d.did(task, harness.Claude, []string{spoke("I have done " + task.Prompt)})
	if err := d.store.UpdateTaskTurns(d.t.Context(), task.ID, 1); err != nil {
		d.t.Fatal(err)
	}
	if err := d.store.ForceUpdateTaskStatus(d.t.Context(), task.ID, status); err != nil {
		d.t.Fatal(err)
	}
	return d.task(task)
}

// TestDescribe_WhatTasksLack checks that a workspace that is opened gets the titles and
// summaries that its tasks lack, and that nothing else of them changes: a task stands as it does
// since when it did.
func TestDescribe_WhatTasksLack(t *testing.T) {
	t.Parallel()
	d := newDescribing(t, []rule{
		{Match: titlePrompt, Replies: slices.Repeat([]reply{says("Fix the sum")}, 9)},
		{Match: oversightPrompt, Replies: slices.Repeat([]reply{oversightReply}, 9)},
	})
	routine := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "nightly", Kind: store.TaskKindRoutine})
	idea := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "an idea"})
	works := d.worked(store.TaskStatusCommitting, store.TaskCreateOptions{Prompt: "lands now", Title: "Lands"})
	done := d.worked(store.TaskStatusDone, store.TaskCreateOptions{Prompt: "the sum"})
	failed := d.worked(store.TaskStatusFailed, store.TaskCreateOptions{Prompt: "the login", Title: "Login"})
	run := d.worked(store.TaskStatusWaiting, store.TaskCreateOptions{Prompt: "nightly", Tags: []string{store.RunTag(routine.ID)}})
	known := d.worked(store.TaskStatusDone, store.TaskCreateOptions{Prompt: "known", Title: "Known"})
	if err := d.store.SaveOversight(known.ID, store.TaskOversight{Status: store.OversightStatusReady}); err != nil {
		t.Fatal(err)
	}
	split := d.worked(store.TaskStatusWaiting, store.TaskCreateOptions{Prompt: "the reader", Title: "Reader"})
	part := store.TaskCreateOptions{Prompt: "find who reads", Kind: store.TaskKindPart, Part: &store.Part{Lead: split.ID, Name: "readers", Reads: true}}
	if err := d.store.SplitWork(t.Context(), split.ID, store.Split{Add: []store.TaskCreateOptions{part}}); err != nil {
		t.Fatal(err)
	}
	split = d.task(split)
	damaged := d.worked(store.TaskStatusDone, store.TaskCreateOptions{Prompt: "damaged", Title: "Damaged"})
	unreadable := filepath.Join(d.store.DataDir(), damaged.ID.String(), "oversight.json")
	writeFile(t, unreadable, "x")
	start(t, d.DescribeTasks)
	d.next()
	d.next()

	for _, tc := range []struct {
		task           *store.Task
		title, summary string
	}{
		{routine, "", "pending"},
		{idea, "Fix the sum", "pending"},
		{works, "Lands", "pending"},
		{done, "Fix the sum", "ready 1"},
		{failed, "Login", "ready 1"},
		{run, "", "ready 1"},
		{known, "Known", "ready 0"},
		{split, "Reader", "pending"},
	} {
		got := d.task(tc.task)
		o, err := d.store.GetOversight(tc.task.ID)
		if err != nil {
			t.Fatal(err)
		}
		summary := string(o.Status)
		if o.Status == store.OversightStatusReady {
			summary = fmt.Sprint(o.Status, " ", len(o.Phases))
		}
		if got.Title != tc.title || summary != tc.summary {
			t.Errorf("%s has the title %q and the summary %s, want %q and %s", tc.task.Prompt, got.Title, summary, tc.title, tc.summary)
		}
		if !got.UpdatedAt.Equal(tc.task.UpdatedAt) || got.Status != tc.task.Status {
			t.Errorf("%s is %s since %s, want %s since %s", tc.task.Prompt, got.Status, got.UpdatedAt, tc.task.Status, tc.task.UpdatedAt)
		}
	}
	if got := readFile(unreadable); got != "x" {
		t.Errorf("a summary that cannot be read was written over with %q", got)
	}
	if got := d.asked(titlePrompt, oversightPrompt); len(got) != 2+3+4 { // and those of the other workspace
		t.Errorf("agents were started for %q, want each once", got)
	}
}

// TestDescribe_AFewAtATime checks how many agents one opening starts, for the newest tasks
// first.
func TestDescribe_AFewAtATime(t *testing.T) {
	t.Parallel()
	d := newDescribing(t, []rule{{Match: titlePrompt, Replies: slices.Repeat([]reply{says("Fix the sum")}, 20)}})
	tasks := make([]*store.Task, 12)
	for i := range tasks {
		tasks[i] = d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	}
	titled := func() (n int) {
		for _, task := range tasks {
			if d.task(task).Title != "" {
				n++
			}
		}
		return n
	}
	start(t, d.DescribeTasks)
	d.passed()
	if n := titled(); n != 10 || d.task(tasks[0]).Title != "" || d.task(tasks[1]).Title != "" {
		t.Errorf("%d tasks have a title, want the ten newest", n)
	}
	d.next()
	if n := titled(); n != 12 {
		t.Errorf("%d tasks have a title after the next opening, want all", n)
	}
}

// TestDescribe_FailsOnce checks a task for which it fails: the others wait for the next opening,
// because the reason is often one that all have, and this one is not tried again.
func TestDescribe_FailsOnce(t *testing.T) {
	t.Parallel()
	d := newDescribing(t, []rule{
		{Match: "the first", Replies: []reply{says("Fix the sum")}},
		{Match: "the second", Replies: []reply{{Exit: 1}, says("Too late")}},
		{Match: "the third", Replies: []reply{says(""), says("Too late")}},
	})
	first := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "the first"})
	second := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "the second"})
	third := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "the third"})
	start(t, d.DescribeTasks)
	for i, want := range [][]string{{"the third"}, {"the third", "the second"}, {"the third", "the second", "the first"}} {
		if i == 0 {
			testwait.Until(t, func() bool { return d.task(third).Undescribed }, "the third one was tried")
		} else {
			d.next()
		}
		if got := d.asked("the first", "the second", "the third"); !slices.Equal(got, want) {
			t.Errorf("after opening %d, agents were started for %q, want %q", i+1, got, want)
		}
	}
	if a, b, c := d.task(first).Title, d.task(second).Title, d.task(third).Title; a != "Fix the sum" || b+c != "" {
		t.Errorf("the titles are %q, %q and %q", a, b, c)
	}
}

// TestDescribe_WithoutAProgram checks that no task loses its try when no agent can work.
func TestDescribe_WithoutAProgram(t *testing.T) {
	t.Parallel()
	d := newDescribing(t, nil, func(c *runner.RunnerConfig) { c.Binaries[harness.Claude] += "-gone" })
	task := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{
		Prompt: "the first", SandboxByActivity: map[store.SandboxActivity]harness.ID{store.SandboxActivityTitle: harness.Claude},
	})
	start(t, d.DescribeTasks)
	d.next()
	if d.task(task).Undescribed || len(d.asked("the first")) > 0 {
		t.Error("an agent was started for the task whose program is not there")
	}
}

// TestDescribe_WorkspaceThatCloses checks that a task keeps its try when its workspace closes
// before its turn has come.
func TestDescribe_WorkspaceThatCloses(t *testing.T) {
	t.Parallel()
	d := newDescribing(t, []rule{
		{Match: "the first", Replies: []reply{says("Fix the sum")}},
		{Match: "the second", Replies: []reply{{Hold: true, Stdout: says("Fix the login").Stdout}}},
	})
	first := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "the first"})
	d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "the second"})
	start(t, d.DescribeTasks)
	testwait.Until(t, func() bool { return len(d.asked("the second")) == 1 }, "an agent was started")
	d.tasks.leave() // its agent keeps it open, and nothing else does
	d.release()
	d.passed()
	d.next()
	if got := d.task(first); got.Undescribed || got.Title != "Fix the sum" {
		t.Errorf("the first task has the title %q, marked %t", got.Title, got.Undescribed)
	}
}

// TestDescribe_AfterTheLimit checks that a task is tried again when the account was at its limit.
func TestDescribe_AfterTheLimit(t *testing.T) {
	t.Parallel()
	d := newDescribing(t, always(ends("You have hit your limit", "", true), says("Fix the sum")), func(c *runner.RunnerConfig) {
		writeFile(t, c.EnvFile, strings.ReplaceAll(readFile(c.EnvFile), "OPENAI_API_KEY=key\n", "")) // nobody takes over
	})
	task := d.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{})
	start(t, d.DescribeTasks)
	testwait.Until(t, func() bool { return len(d.launches()) == 1 }, "an agent was started")
	d.tasks.anew(t)
	d.store = d.tasks.store
	testwait.Until(t, func() bool { return d.task(task).Title == "Fix the sum" }, "the title is written at the next opening")
}
