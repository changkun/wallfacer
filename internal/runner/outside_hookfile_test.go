// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// asks returns a server whose person is asked about the hooks that a repository brings.
func asks(t *testing.T, rules []rule, folders ...string) *bench {
	t.Helper()
	return asksIn(t, shipsFrom(t, here, folders...), rules)
}

func asksIn(t *testing.T, dir string, rules []rule, configure ...func(*runner.RunnerConfig)) *bench {
	t.Helper()
	book, err := hookfile.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return serverIn(t, dir, rules, append(configure, func(c *runner.RunnerConfig) { c.HookFiles = book })...)
}

// brings commits hooks for some moments to a repository, in the file for them.
func brings(t *testing.T, dir string, set hooks.Hooks) {
	t.Helper()
	commit(t, dir, hookfile.Name, fileOf(t, set))
}

// fileOf returns the content of a file with hooks. JSON is YAML too.
func fileOf(t *testing.T, set hooks.Hooks) string {
	t.Helper()
	of := map[string][]map[string]string{}
	for moment, list := range set {
		of[string(moment)] = []map[string]string{}
		for _, hook := range list {
			of[string(moment)] = append(of[string(moment)], map[string]string{"run": hook.Run})
		}
	}
	content, err := json.Marshal(map[string]any{"hooks": of}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// commits is edits by an agent that commits the file.
func commits(name, content string) reply {
	rep := edits("done", name, content)
	rep.Git = [][]string{{"add", "."}, {"commit", "-m", "change " + name}}
	return rep
}

// allow allows the version of the file that a repository has on its branch now.
func (b *bench) allow(repo string) {
	b.t.Helper()
	file, err := hookfile.Read(b.t.Context(), computer.New(), repo, "HEAD")
	if err == nil {
		err = b.cfg.HookFiles.Allow(file)
	}
	if err != nil {
		b.t.Fatal(err)
	}
}

// wantHeld checks that a task waits at a moment for an answer to the hooks of a repository.
func (b *bench) wantHeld(got *store.Task, at hooks.Moment, repo string) {
	b.t.Helper()
	if got.Status != store.TaskStatusWaiting || got.HeldHooks == nil || *got.HeldHooks != (store.HeldHooks{Moment: at, Folder: repo}) {
		b.t.Fatalf("the task is %s and held at %+v (%s), want it to wait at %s", got.Status, got.HeldHooks, b.events(got, store.EventTypeError), at)
	}
	if held, err := b.HooksHold(b.t.Context(), got); !held || err != nil {
		b.t.Errorf("it is still up to an answer: %t, %v", held, err)
	}
	if notes := b.events(got, store.EventTypeSystem); !strings.Contains(notes, "The hooks of "+filepath.Base(repo)+" are not allowed yet.") {
		b.t.Errorf("the history does not have why: %s", notes)
	}
}

// goesOn has a task go on after the answer.
func (b *bench) goesOn(task *store.Task) *store.Task {
	b.t.Helper()
	if held, err := b.HooksHold(b.t.Context(), b.task(task)); held || err != nil {
		b.t.Fatalf("it is still up to an answer: %t, %v", held, err)
	}
	at, _, err := b.store.GoOnFromHooks(b.t.Context(), task.ID)
	switch {
	case err != nil:
		b.t.Fatal(err)
	case at == hooks.Made:
		b.RunBackground(task.ID)
	case at == hooks.Done:
		b.HooksBackground(task.ID, "")
	default:
		b.Land(task.ID)
	}
	b.settle()
	return b.task(task)
}

// No command of a repository runs and no other runs in its place before the person has
// answered. Then the task goes on where it stood.
func TestRepositoryHooks_WaitForAnAnswer(t *testing.T) {
	t.Parallel()
	for _, moment := range []hooks.Moment{hooks.Made, hooks.Done, hooks.Landing} {
		t.Run(string(moment), func(t *testing.T) {
			t.Parallel()
			repo := runner.NewRepo(t)
			command, ran := tracing(t, repo, "true")
			brings(t, repo, hooks.Hooks{moment: {{Run: command + " theirs"}}})
			b := asks(t, taskRules(edits("done", "work.txt", "yes")), repo)
			b.set(func(w *workspace.Workspace) { w.Hooks = hooks.Hooks{moment: {{Run: command + " mine"}}} })
			var task *store.Task
			if moment == hooks.Landing {
				task, _ = b.addWorktreeTask(store.TaskStatusWaiting)
				writeFile(t, filepath.Join(task.WorktreePaths[repo], "work.txt"), "yes")
				task = b.acceptAs(task, store.Acceptance{By: store.TriggerUser, Message: "The words of the person"})
				wantStop(t, task, store.ProblemHooks, "The hooks of "+filepath.Base(repo)+" are not allowed yet.")
			} else {
				task = b.starts()
			}
			b.wantHeld(task, moment, repo)
			if agents := len(b.taskLaunches()); ran() != "" || (agents > 0) != (moment == hooks.Done) {
				t.Fatalf("ran %s, and %d agents", ran(), agents)
			}

			b.allow(repo)
			task = b.goesOn(task)
			if ran() != "theirs" || task.HeldHooks != nil {
				t.Errorf("after the answer: ran %s, and it is held at %+v", ran(), task.HeldHooks)
			}
			if moment == hooks.Landing {
				wantDone(t, task)
				if last := git(t, repo, "log", "-1", "--format=%s", "main"); last != "The words of the person" {
					t.Errorf("the commit has the message %q", last)
				}
			} else if task.Status != store.TaskStatusWaiting || text(task.Result) != "done" || len(b.taskLaunches()) != 1 {
				t.Errorf("the task is %s with %q after %d agents", task.Status, text(task.Result), len(b.taskLaunches()))
			}
		})
	}
}

// The branch that a task works for is deleted. The hooks of the version on which its work
// began are those that count, and none of them is left out.
func TestRepositoryHooks_OfABranchThatIsGone(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	git(t, repo, "switch", "-q", "-c", "feature")
	brings(t, repo, hooks.Hooks{hooks.Done: {{Run: command + " theirs"}}})
	b := asks(t, taskRules(edits("done", "work.txt", "yes")), repo)
	task, _ := b.addWorktreeTask(store.TaskStatusWaiting)
	git(t, repo, "switch", "-q", "--detach")
	git(t, repo, "branch", "-q", "-D", "feature")
	task = b.tell(task, "do it")
	b.wantHeld(task, hooks.Done, repo)
	b.allow(repo)
	if task = b.goesOn(task); ran() != "theirs" || task.Status != store.TaskStatusWaiting {
		t.Errorf("after the answer: ran %s, and the task is %s", ran(), task.Status)
	}
}

// The branch goes while accepted work waits for an answer to its hooks. The versions of the
// repository can be read all the same, no answer is waited for, and the merge says what is wrong.
func TestRepositoryHooks_OfAMergeWhoseBranchIsGone(t *testing.T) {
	t.Parallel()
	repo := namedRepo(t, "shop")
	command, ran := tracing(t, repo, "true")
	brings(t, repo, hooks.Hooks{hooks.Landing: {{Run: command + " main"}}})
	git(t, repo, "switch", "-q", "-c", "feature")
	brings(t, repo, hooks.Hooks{hooks.Landing: {{Run: command + " feature"}}})
	b := asks(t, nil, repo)
	task := b.land(b.addWork("work.txt", "yes"))
	b.wantHeld(task, hooks.Landing, repo)
	git(t, repo, "switch", "-q", "main")
	git(t, repo, "branch", "-q", "-D", "feature")

	all, err := b.cfg.WorkspaceManager.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	files, err := b.HookFiles(t.Context(), all[0].DataKey, repo)
	if err != nil || len(files) != 1 || files[0].Hooks[hooks.Landing][0].Run != command+" main" {
		t.Errorf("the versions are %+v (%v), want the one of main", files, err)
	}
	if held, _ := b.HooksHold(t.Context(), task); held {
		t.Error("the task still waits for an answer")
	}
	if _, _, err := b.store.GoOnFromHooks(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	wantStop(t, b.task(task), store.ProblemLost, "The branch feature no longer exists in shop.")
	if ran() != "" {
		t.Errorf("ran %s", ran())
	}
}

// Who has written to the task meanwhile is heard first, and asked again.
func TestRepositoryHooks_AWordWhileTheyWait(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	brings(t, repo, hooks.Hooks{hooks.Done: {{Run: command + " done"}}})
	b := asks(t, taskRules(edits("first", "work.txt", "1"), edits("second", "work.txt", "2")), repo)
	task := b.starts()
	b.wantHeld(task, hooks.Done, repo)
	task = b.tell(task, "do it in another way")
	b.wantHeld(task, hooks.Done, repo)
	if text(task.Result) != "second" || ran() != "" {
		t.Errorf("the agent has done %q, and ran %s", text(task.Result), ran())
	}
}

// The task has another version of the file on its branch and in its files. What runs is that
// of the target, and once the person has looked at the change and accepted it, the new one
// is allowed.
func TestRepositoryHooks_ATaskThatChangesThem(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	all := func(by string) hooks.Hooks {
		return hooks.Hooks{hooks.Done: {{Run: command + " done-" + by}}, hooks.Landing: {{Run: command + " landing-" + by}}}
	}
	brings(t, repo, all("old"))
	changed := commits(hookfile.Name, fileOf(t, all("new")))
	b := asks(t, taskRules(changed, commits("work.txt", "yes")), repo)
	b.allow(repo)

	task := b.starts()
	if ran() != "done-old" || task.HeldHooks != nil {
		t.Fatalf("ran %s, and it is held at %+v", ran(), task.HeldHooks)
	}
	wantLook(t, b.acceptAs(task, store.Acceptance{By: store.TriggerAutoSubmit}), "`"+hookfile.Name+"` must be reviewed by a person before the merge.")
	seen := b.toLookAt(task)
	if len(seen) != 1 || seen[0].Path != hookfile.Name {
		t.Fatalf("to be looked at is %+v", seen)
	}
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: seen}))
	if ran() != "done-old,landing-old" {
		t.Errorf("ran %s", ran())
	}
	next := b.starts()
	wantDone(t, b.land(next))
	if ran() != "done-old,landing-old,done-new,landing-new" {
		t.Errorf("the next task: ran %s", ran())
	}
}

// What the person has not seen is not allowed by looking at a change to it.
func TestRepositoryHooks_AChangeOnTopOfWhatNobodyKnows(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	brings(t, repo, hooks.Hooks{hooks.Landing: {{Run: command + " old"}}})
	b := asks(t, nil, repo)
	b.set(func(w *workspace.Workspace) {
		w.HooksOf = map[string]hooks.Hooks{repo: {hooks.Made: {}, hooks.Done: {}, hooks.Landing: {}}}
	})
	task := b.addWork("work.txt", "yes")
	brings(t, task.WorktreePaths[repo], hooks.Hooks{hooks.Landing: {{Run: command + " old"}, {Run: command + " new"}}})
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)}))
	file, err := hookfile.Read(t.Context(), computer.New(), repo, "main")
	if err != nil || b.cfg.HookFiles.To(file) != hookfile.Asks || ran() != "" {
		t.Errorf("the answer is %q (%v), and ran %s", b.cfg.HookFiles.To(file), err, ran())
	}
}

// Someone else changes the file on the branch. The next moment of a task asks again, although
// an earlier version was allowed.
func TestRepositoryHooks_AChangeOnTheBranch(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	all := func(by string) hooks.Hooks {
		return hooks.Hooks{hooks.Made: {{Run: command + " made-" + by}}, hooks.Landing: {{Run: command + " landing-" + by}}}
	}
	brings(t, repo, all("old"))
	b := asks(t, taskRules(commits("work.txt", "1"), commits("work.txt", "2")), repo)
	b.allow(repo)
	task := b.starts()
	brings(t, repo, all("new"))
	task = b.tell(task, "go on") // its copy is of the old version
	task = b.land(task)
	b.wantHeld(task, hooks.Landing, repo)
	if ran() != "made-old" {
		t.Errorf("ran %s", ran())
	}
	b.allow(repo)
	wantDone(t, b.goesOn(task))
	if !strings.HasSuffix(ran(), "landing-new") || strings.Contains(ran(), "landing-old") {
		t.Errorf("after the answer: ran %s", ran())
	}
}

// With one of two repositories unanswered, the commands of the other do not run either: an
// agent works in both.
func TestRepositoryHooks_OfOneOfTwoRepositories(t *testing.T) {
	t.Parallel()
	api, web := runner.NewRepo(t), runner.NewRepo(t)
	command, ran := tracing(t, api, "true")
	of := testrepo.Command(t, web, "true")
	brings(t, web, hooks.Hooks{hooks.Made: {{Run: of}}})
	b := asks(t, taskRules(says("done")), api, web)
	b.atMade(hooks.Hook{Run: command + " api"})
	b.set(func(w *workspace.Workspace) {
		w.HooksOf = map[string]hooks.Hooks{api: {hooks.Made: {{Run: command + " api"}}}}
	})
	task := b.starts()
	b.wantHeld(task, hooks.Made, web)
	if ran() != "" || len(b.taskLaunches()) != 0 {
		t.Errorf("ran %s, and %d agents", ran(), len(b.taskLaunches()))
	}
	if err := b.cfg.HookFiles.Refuse(web); err != nil {
		t.Fatal(err)
	}
	if task = b.goesOn(task); ran() != "api" || text(task.Result) != "done" {
		t.Errorf("after the answer: ran %s, and the agent %q", ran(), text(task.Result))
	}
}

// A folder that is in no repository has the file of its person.
func TestRepositoryHooks_InAFolderWithoutHistory(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	file := filepath.Join(folder, hookfile.Name)
	writeFile(t, file, `hooks: {done: [{run: git status}]}`)
	b := asks(t, taskRules(commits(hookfile.Name, `hooks: {done: [{run: git log}]}`)), folder)
	task := b.starts()
	b.wantHeld(task, hooks.Done, folder)
	read, err := hookfile.Read(t.Context(), computer.New(), folder, "")
	if err == nil {
		err = b.cfg.HookFiles.Allow(read)
	}
	if err != nil {
		t.Fatal(err)
	}
	if task = b.goesOn(task); outcomes(task) != "git status: passed" {
		t.Errorf("ran %s", outcomes(task))
	}
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)}))
	if read, err = hookfile.Read(t.Context(), computer.New(), folder, ""); err != nil || b.cfg.HookFiles.To(read) != hookfile.Allowed || !strings.Contains(readFile(file), "git log") {
		t.Errorf("the version that was looked at is %q (%v)", b.cfg.HookFiles.To(read), err)
	}
}

// A file that cannot be used holds the work as well, and says why.
func TestRepositoryHooks_AFileThatCannotBeUsed(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	commit(t, repo, hookfile.Name, "hooks:\n  doen: []\n")
	b := asks(t, nil, repo)
	wantStop(t, b.land(b.addWork("work.txt", "yes")), store.ProblemHooks, "wallfacer.yaml has the unknown key “doen” in its hooks.")
}

// The versions that a person is asked about: what work lands on, what new work begins on when
// that is another one, and what a waiting task needs.
func TestHookFiles(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	origin := testrepo.Publish(t, repo)
	b := asksIn(t, shipsFrom(t, push, repo), taskRules(says("done")))
	all, err := b.cfg.WorkspaceManager.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	want := func(when, want string) {
		t.Helper()
		files, err := b.HookFiles(t.Context(), all[0].DataKey, repo)
		if err != nil {
			t.Fatal(err)
		}
		var list []string
		for _, f := range files {
			list = append(list, f.Hooks[hooks.Made][0].Run)
		}
		if got := strings.Join(list, ","); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	version := func(dir, command string) { brings(t, dir, hooks.Hooks{hooks.Made: {{Run: command}}}) }
	want("without a file", "")
	version(repo, "first")
	want("here", "first")
	b.wantHeld(b.starts(), hooks.Made, repo)
	version(repo, "second")
	want("with a task that began before", "second,first")

	git(t, repo, "push", "origin", "main")
	other := clone(t, origin)
	version(other, "third")
	git(t, other, "push", "origin", "main")
	git(t, repo, "fetch", "origin")
	want("with a newer one on the remote", "third,second,first")

	plain := t.TempDir()
	writeFile(t, filepath.Join(plain, hookfile.Name), "hooks: {made: [{run: git status}]}")
	files, err := b.HookFiles(t.Context(), all[0].DataKey, plain)
	if err != nil || len(files) != 1 {
		t.Errorf("a folder without history has %d versions (%v)", len(files), err)
	}
}
