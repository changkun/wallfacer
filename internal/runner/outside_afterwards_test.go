// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// atLanded has hooks run after the work of the workspace has landed.
func (b *bench) atLanded(list ...hooks.Hook) {
	b.t.Helper()
	b.set(func(w *workspace.Workspace) { w.Hooks = hooks.Hooks{hooks.Landed: list} })
}

// noCopyLeft checks that nothing is left of the copies in which hooks have run.
func (b *bench) noCopyLeft(repo string) {
	b.t.Helper()
	left, err := filepath.Glob(filepath.Join(b.cfg.WorktreesDir, "after-*"))
	if refs := git(b.t, repo, "for-each-ref", "refs/wallfacer"); err != nil || len(left) > 0 || refs != "" {
		b.t.Errorf("left are %v and the refs %q (%v)", left, refs, err)
	}
}

// made takes what would become tasks.
type made struct {
	mu    sync.Mutex
	in    string // the workspace of the last one
	tasks []store.TaskCreateOptions
	fails error
}

func (m *made) take(_ context.Context, workspace string, task store.TaskCreateOptions) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.in = workspace
	m.tasks = append(m.tasks, task)
	return m.fails
}

// The commands have a copy of what has landed, whatever is in the folder of the person.
func TestLandedHooks_RunOnWhatHasLanded(t *testing.T) {
	t.Parallel()
	const knows = `test "$WALLFACER_MOMENT" = landed && test "$(git rev-parse HEAD)" = "$WALLFACER_COMMIT" && test "$(git diff --name-only $WALLFACER_BASE $WALLFACER_COMMIT)" = work.txt &&` +
		` test ! -e mine.txt && test "$PWD" != "$WALLFACER_FOLDER" && echo built > built || { env | grep WALLFACER; ls; exit 1; }`
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, knows)
	b := ships(t, here, nil, repo)
	b.atLanded(hooks.Hook{Run: command + " deploy"}, hooks.Hook{Run: command + " announce", Name: "Announce"})
	writeFile(t, filepath.Join(repo, "mine.txt"), "not committed")
	got := b.land(b.addWork("work.txt", "edit"))
	wantDone(t, got)
	if want := command + " deploy: passed, Announce: passed"; outcomes(got) != want || ran() != "deploy,announce" {
		t.Errorf("the runs are %s, want %s: %s", outcomes(got), want, b.outputOf(got, 0, 0))
	}
	if run := got.Hooks[0]; run.Commit != got.CommitHashes[repo] || run.Folder != repo || run.Ended.IsZero() {
		t.Errorf("the run is %+v", run)
	}
	if exists(filepath.Join(repo, "built")) {
		t.Error("what a command writes is in the folder of the person")
	}
	b.noCopyLeft(repo)
}

// The work stays where it is, no agent hears of it, and the person finds the output.
func TestLandedHooks_OneThatFails(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "echo no access; exit 1")
	b := ships(t, here, nil, repo)
	b.atLanded(hooks.Hook{Run: command + " deploy"}, hooks.Hook{Run: command + " announce"})
	got := b.land(b.addWork("work.txt", "edit"))
	wantDone(t, got)
	if outcomes(got) != command+" deploy: failed" || ran() != "deploy" || b.outputOf(got, 0, 0) != "no access" || len(b.taskLaunches()) != 0 {
		t.Errorf("ran %s with %s, %q, and %d agents", ran(), outcomes(got), b.outputOf(got, 0, 0), len(b.taskLaunches()))
	}

	// It runs again when the person wants it, as long as it is still set.
	if err := b.RunAgainAfterLanding(t.Context(), got.ID, got.Hooks[0]); err != nil {
		t.Fatal(err)
	}
	b.settle()
	if got = b.task(got); ran() != "deploy,deploy" || len(got.Hooks) != 1 {
		t.Errorf("again: ran %s with %s", ran(), outcomes(got))
	}
	b.atLanded(hooks.Hook{Run: command + " deploy all"})
	if err := b.RunAgainAfterLanding(t.Context(), got.ID, got.Hooks[0]); !errors.Is(err, runner.ErrOtherHook) {
		t.Errorf("one that is not set any more: %v", err)
	}
	b.noCopyLeft(repo)
}

// A command that could not run says why, because no message does.
func TestLandedHooks_OneThatCannotRun(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, nil, repo)
	b.atLanded(hooks.Hook{Run: "git status", Variables: filepath.Join(t.TempDir(), "gone.env")})
	got := b.land(b.addWork("work.txt", "edit"))
	wantDone(t, got)
	if outcomes(got) != "git status: impossible" || !strings.Contains(b.outputOf(got, 0, 0), "gone.env") {
		t.Errorf("%s with %q", outcomes(got), b.outputOf(got, 0, 0))
	}
}

// Work that lands while a command still runs has its turn after it, in the order of the
// commits. The landing does not wait.
func TestLandedHooks_OneAfterTheOther(t *testing.T) {
	t.Parallel()
	repo, gate := runner.NewRepo(t), filepath.Join(t.TempDir(), "open")
	command, ran := tracing(t, repo, "while ! test -e '"+filepath.ToSlash(gate)+"'; do sleep 0.05; done; git log --format=%s -1 >> '"+filepath.ToSlash(gate)+"'")
	b := ships(t, here, nil, repo)
	b.atLanded(hooks.Hook{Run: command + " deploy"})
	first, second := b.addWork("first.txt", "1"), b.addWork("second.txt", "2")
	for _, task := range []*store.Task{first, second} {
		b.accept(task)
		runner.WaitUntil(t, "the work has landed", func() bool { return b.task(task).Status == store.TaskStatusDone })
	}
	runner.WaitUntil(t, "the first command runs", func() bool { return ran() != "" })
	if ran() != "deploy" {
		t.Errorf("ran %s at the same time", ran())
	}
	if one, two := b.task(first).Hooks[0], b.task(second).Hooks[0]; one.Queued || !two.Queued {
		t.Errorf("the first is queued: %t, the second: %t", one.Queued, two.Queued)
	}
	writeFile(t, gate, "")
	b.settle()
	if got := readFile(gate); got != "change first.txt\nchange second.txt\n" {
		t.Errorf("they ran on\n%s", got)
	}
}

// Work can land before the hooks of its repository are allowed. What follows waits then, for the
// version of the file that has landed.
func TestLandedHooks_WaitForAnAnswer(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	brings(t, repo, hooks.Hooks{hooks.Landed: {{Run: command + " theirs"}}})
	b := asks(t, nil, repo)
	b.atLanded(hooks.Hook{Run: command + " mine"})
	task := b.land(b.addWork("work.txt", "yes"))
	wantDone(t, task)
	if task.HeldHooks == nil || *task.HeldHooks != (store.HeldHooks{Moment: hooks.Landed, Folder: repo}) || ran() != "" {
		t.Fatalf("ran %s, and it is held at %+v", ran(), task.HeldHooks)
	}
	if notes := b.events(task, store.EventTypeSystem); !strings.Contains(notes, "are not allowed yet.") {
		t.Errorf("the history does not have why: %s", notes)
	}
	goesOn := func() {
		t.Helper()
		if err := b.GoOnAfterLanding(task.ID); err != nil {
			t.Fatal(err)
		}
		b.settle()
		task = b.task(task)
	}
	if goesOn(); ran() != "" || task.HeldHooks == nil {
		t.Errorf("before the answer: ran %s", ran())
	}
	all, err := b.cfg.WorkspaceManager.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	b.allow(repo)
	brings(t, repo, hooks.Hooks{hooks.Landed: {{Run: command + " later"}}})
	files, err := b.HookFiles(t.Context(), all[0].DataKey, repo)
	if err != nil || len(files) != 2 || files[1].Hooks[hooks.Landed][0].Run != command+" theirs" {
		t.Errorf("the person is asked about %+v (%v)", files, err)
	}
	goesOn()
	if goesOn(); ran() != "theirs" || task.HeldHooks != nil || task.Status != store.TaskStatusDone {
		t.Errorf("after the answer: ran %s, and the task is %s, held at %+v", ran(), task.Status, task.HeldHooks)
	}
}

// A person who accepts a change of the file allows it, so the new version runs at once.
func TestLandedHooks_AsTheWorkHasThem(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	brings(t, repo, hooks.Hooks{hooks.Landed: {{Run: command + " old"}}})
	b := asks(t, nil, repo)
	b.allow(repo)
	task := b.addWork("work.txt", "yes")
	brings(t, task.WorktreePaths[repo], hooks.Hooks{hooks.Landed: {{Run: command + " new"}}})
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)}))
	if ran() != "new" {
		t.Errorf("ran %s", ran())
	}
}

// An instruction is a task of its own, one for all repositories. The work of such a task starts
// no other, but its commands run.
func TestLandedHooks_AnInstructionIsATask(t *testing.T) {
	t.Parallel()
	api, web := runner.NewRepo(t), runner.NewRepo(t)
	b := ships(t, here, nil, api, web)
	tasks := &made{}
	b.SetTaskMaker(tasks.take)
	b.atLanded(hooks.Hook{Ask: "Update the docs.", Model: "opus"}, hooks.Hook{Run: "git status"})
	first, copied := b.withWorktrees(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{CreatedBy: "anna"}), store.TaskStatusWaiting)
	commit(t, copied, "work.txt", "yes")
	commit(t, first.WorktreePaths[web], "page.txt", "yes")
	first = b.land(first)
	wantDone(t, first)
	if len(tasks.tasks) != 1 {
		t.Fatalf("%d tasks are made", len(tasks.tasks))
	}
	next := tasks.tasks[0]
	if next.FromHook != hooks.Landed || next.Title != "Update the docs." || next.ModelOverride != "opus" || !strings.HasPrefix(next.Prompt, "Update the docs.\n\n") ||
		!strings.Contains(next.Prompt, first.CommitHashes[api]) || !strings.Contains(next.Prompt, first.CommitHashes[web]) {
		t.Errorf("the task is %+v", next)
	}
	if all, err := b.cfg.WorkspaceManager.ListWorkspaces(); err != nil || tasks.in != all[0].ID || next.CreatedBy != "anna" {
		t.Errorf("the task is of %s in %s (%v)", next.CreatedBy, tasks.in, err)
	}
	if notes := b.events(first, store.EventTypeSystem); !strings.Contains(notes, "The hook “Update the docs.” started a task.") {
		t.Errorf("the history has %s", notes)
	}

	second, copied := b.withWorktrees(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{FromHook: hooks.Landed}), store.TaskStatusWaiting)
	commit(t, copied, "docs.txt", "yes")
	if second = b.land(second); outcomes(second) != "git status: passed" || len(tasks.tasks) != 1 {
		t.Errorf("after it: %s, and %d tasks", outcomes(second), len(tasks.tasks))
	}

	tasks.fails = errors.New("the disk is full")
	third := b.land(b.addWork("more.txt", "yes"))
	if problems := b.events(third, store.EventTypeError); !strings.Contains(problems, "could not start a task: the disk is full") {
		t.Errorf("the history has %s", problems)
	}
}

func TestLandedHooks_InAFolderWithoutHistory(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "a.txt"), "start\n")
	b := ships(t, here, nil, folder)
	b.atLanded(hooks.Hook{Run: "git hash-object work.txt"}, hooks.Hook{Run: "git init -q"})
	got := b.land(b.addWork("work.txt", "yes"))
	wantDone(t, got)
	if len(got.Hooks) != 2 || got.Hooks[0].Outcome != hooks.Passed || got.Hooks[1].Outcome != hooks.Passed || got.Hooks[0].Commit != "" {
		t.Errorf("the runs are %+v: %s", got.Hooks, b.outputOf(got, 0, 0))
	}
	if exists(filepath.Join(folder, ".git")) {
		t.Error("a command ran in the folder of the person")
	}
}

// Work in a pull request has not landed before that is merged, and then it is the commit of the
// host that counts.
func TestLandedHooks_AfterAPullRequest(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	b, h := onHost(t, pull, nil, repo)
	b.atLanded(hooks.Hook{Run: command + " deploy"})
	got := b.land(b.addWork("work.txt", "yes"))
	wantOnHost(t, got, repo, 1)
	if ran() != "" {
		t.Errorf("ran %s before the merge", ran())
	}
	merged := h.merge(1, "squash")
	got = b.decided(got)
	wantDone(t, got)
	if ran() != "deploy" || got.Hooks[0].Commit != merged {
		t.Errorf("ran %s on %s, want %s", ran(), got.Hooks[0].Commit, merged)
	}
}

// The workspace stays open for a command, since a task that is done does not keep it open.
func TestLandedHooks_WhereNobodyLooks(t *testing.T) {
	t.Parallel()
	repo, gate := runner.NewRepo(t), filepath.Join(t.TempDir(), "open")
	command, ran := tracing(t, repo, "while ! test -e '"+filepath.ToSlash(gate)+"'; do sleep 0.05; done")
	b, _, leave := newManagedBench(t, repo, nil)
	b.atLanded(hooks.Hook{Run: command + " deploy"})
	task := b.addWork("work.txt", "edit")
	b.accept(task)
	runner.WaitUntil(t, "the command runs", func() bool { return ran() != "" })
	runner.WaitUntil(t, "only the command is left", func() bool { return len(b.PendingGoroutines()) == 1 })
	if leave(); b.store.IsClosed() {
		t.Error("the workspace closed under the command")
	}
	writeFile(t, gate, "")
	b.settle()
	if got := b.task(task); outcomes(got) != command+" deploy: passed" || !b.store.IsClosed() {
		t.Errorf("the runs are %s, and the workspace is closed: %t", outcomes(got), b.store.IsClosed())
	}
}

// Work that has brought nothing new is followed by nothing.
func TestLandedHooks_WithoutChanges(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	b := ships(t, here, taskRules(says("nothing to do")), repo)
	b.atLanded(hooks.Hook{Run: command + " deploy"})
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	if task = b.land(task); task.Status != store.TaskStatusDone || ran() != "" {
		t.Errorf("the task is %s and ran %s", task.Status, ran())
	}

	// Also when the same task has landed work before.
	task = b.land(b.addWork("work.txt", "yes"))
	task = b.land(b.tell(task, "is that all?"))
	wantDone(t, task)
	if ran() != "deploy" || outcomes(task) != command+" deploy: passed" {
		t.Errorf("ran %s, and the runs are %s", ran(), outcomes(task))
	}
}

func TestReleasedHooks(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, `echo "$WALLFACER_MOMENT $WALLFACER_VERSION"; test $1 = publish && test "$(git rev-parse HEAD)" = "$WALLFACER_COMMIT"`)
	brings(t, repo, hooks.Hooks{hooks.Released: {{Run: command + " publish"}, {Run: command + " announce"}}})
	b := asks(t, nil, repo)
	all, err := b.cfg.WorkspaceManager.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	key, tip := all[0].DataKey, testrepo.Tip(t, repo, "main")
	if _, held := errors.AsType[*hookfile.Held](b.MayRelease(t.Context(), key, repo, tip)); !held {
		t.Error("a release is made whose hooks are not allowed")
	}
	b.allow(repo)
	git(t, repo, "tag", "-a", "-m", "one", "v1.2.0") // a tag that is an object of its own
	git(t, repo, "tag", "v1.3.0")
	if err := errors.Join(b.MayRelease(t.Context(), key, repo, tip), b.Released(t.Context(), key, repo, "v1.2.0")); err != nil {
		t.Fatal(err)
	}
	b.settle()
	runs := b.store.Released().Runs()
	if ran() != "publish,announce" || len(runs) != 2 || runs[0].Outcome != hooks.Passed || runs[1].Outcome != hooks.Failed || runs[0].Version != "v1.2.0" || runs[0].Commit != tip {
		t.Fatalf("ran %s: %+v", ran(), runs)
	}
	if out, err := b.store.Released().HookOutput(runs[0].ID); err != nil || string(out) != "released v1.2.0" {
		t.Errorf("the output is %q (%v)", out, err)
	}
	if err := b.RunAgainAfterRelease(t.Context(), key, runs[1]); err != nil {
		t.Fatal(err)
	}
	b.settle()
	if again := b.store.Released().Runs(); ran() != "publish,announce,announce" || len(again) != 2 || again[1].ID == runs[1].ID {
		t.Errorf("again: ran %s: %+v", ran(), again)
	}
	b.noCopyLeft(repo)

	tasks := &made{}
	b.SetTaskMaker(tasks.take)
	b.set(func(w *workspace.Workspace) {
		w.HooksOf = map[string]hooks.Hooks{repo: {hooks.Released: {{Ask: "Write the announcement."}}}}
	})
	if err := b.Released(t.Context(), key, repo, "v1.3.0"); err != nil {
		t.Fatal(err)
	}
	if len(tasks.tasks) != 1 || tasks.tasks[0].FromHook != hooks.Released || !strings.Contains(tasks.tasks[0].Prompt, "v1.3.0") {
		t.Errorf("the tasks are %+v", tasks.tasks)
	}
	if err := b.Released(t.Context(), key, repo, "v9"); err == nil {
		t.Error("hooks run after a release that is not there")
	}
}

// TestReleased_ATagOnATag has the hooks run on the commit, however many tags are between.
func TestReleased_ATagOnATag(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	brings(t, repo, hooks.Hooks{hooks.Released: {{Run: "git --version"}}})
	b := asks(t, nil, repo)
	b.allow(repo)
	all, err := b.cfg.WorkspaceManager.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	git(t, repo, "tag", "-a", "-m", "one", "candidate")
	git(t, repo, "tag", "-a", "-m", "two", "v2.0.0", "candidate")
	if err := b.Released(t.Context(), all[0].DataKey, repo, "v2.0.0"); err != nil {
		t.Fatal(err)
	}
	b.settle()
	if runs := b.store.Released().Runs(); len(runs) != 1 || runs[0].Commit != testrepo.Tip(t, repo, "main") || runs[0].Outcome != hooks.Passed {
		t.Errorf("the runs are %+v", runs)
	}
}
