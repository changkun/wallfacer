// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// looksAt is a server in which a person looks at all changes below db, and whose commits
// say so.
func looksAt(t *testing.T, s shipchoice.Shipping, folder string, configure ...func(*runner.RunnerConfig)) *bench {
	t.Helper()
	dir := recorded(t, s, folder)
	chooses(t, dir, func(w *workspace.Workspace) { w.LookAt = look.Paths{"db/"} })
	return serverIn(t, dir, nil, configure...)
}

func (b *bench) acceptAs(task *store.Task, a store.Acceptance) *store.Task {
	b.t.Helper()
	if err := b.store.Accept(b.t.Context(), task.ID, a); err != nil {
		b.t.Fatal(err)
	}
	b.Land(task.ID)
	b.settle()
	return b.task(task)
}

func (b *bench) toLookAt(task *store.Task) []look.File {
	b.t.Helper()
	files, err := b.ToLookAt(b.t.Context(), b.task(task))
	if err != nil {
		b.t.Fatal(err)
	}
	return files
}

func wantLook(t *testing.T, task *store.Task, text string) {
	t.Helper()
	if task.Status != store.TaskStatusWaiting || task.Landing == nil || task.Landing.Stop == nil || task.Landing.Stop.Problem != store.ProblemLook || task.Landing.Stop.Text != text {
		t.Fatalf("status %q, landing %+v, want it to wait because %q", task.Status, task.Landing, text)
	}
}

// TestLook_WorkWaitsUntilAPersonHasLooked does not land what the automation has accepted,
// nor what has changed since the person looked at it.
func TestLook_WorkWaitsUntilAPersonHasLooked(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := looksAt(t, shipchoice.Shipping{Land: shipchoice.LandHere}, repo)
	task := b.addWork("work.txt", "work")
	wt := task.WorktreePaths[repo]
	commit(t, wt, "db/a.sql", "create table a;")
	first := git(t, repo, "rev-parse", "main")

	wantLook(t, b.acceptAs(task, store.Acceptance{By: store.TriggerAutoSubmit}), "db/a.sql must be reviewed by a person before the merge.")
	seen := b.toLookAt(task)
	if len(seen) != 1 || seen[0].Path != "db/a.sql" || seen[0].Folder != repo {
		t.Fatalf("to be looked at is %+v", seen)
	}
	commit(t, wt, "db/a.sql", "drop table a;")
	wantLook(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: seen}), "db/a.sql has changed since you looked at it. Look at it again, and accept the work.")
	if git(t, repo, "rev-parse", "main") != first {
		t.Fatal("work has landed that nobody has looked at")
	}

	// What others bring to the branch is no reason to look again.
	seen = b.toLookAt(task)
	commit(t, repo, "theirs.txt", "theirs")
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: seen}))
	if last := said(t, repo, "main"); !strings.HasSuffix(last[len(last)-1], "\nLooked-at: db/a.sql") {
		t.Errorf("the last commit says %q", last[len(last)-1])
	}
}

func TestLook_OtherWorkLandsByItself(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := looksAt(t, shipchoice.Shipping{Land: shipchoice.LandHere}, repo)
	task := b.addWork("work.txt", "work")
	if files := b.toLookAt(task); len(files) != 0 {
		t.Errorf("to be looked at is %+v", files)
	}
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerAutoSubmit}))
}

// TestLook_InAFolderWithoutGit looks at the copy that the agent works in.
func TestLook_InAFolderWithoutGit(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "a.txt"), "a")
	b := looksAt(t, shipchoice.Shipping{Land: shipchoice.LandHere}, folder)
	task := b.addWork("work.txt", "work")
	commit(t, task.WorktreePaths[folder], "db/a.sql", "create table a;")
	wantLook(t, b.acceptAs(task, store.Acceptance{By: store.TriggerAutoSubmit}), "db/a.sql must be reviewed by a person before the merge.")
	wantDone(t, b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)}))
	if _, err := os.Stat(filepath.Join(folder, "db", "a.sql")); err != nil {
		t.Error(err)
	}
}

// TestLook_StaysInAPullRequest keeps what the person has looked at while the host has the
// work: bringing it up to date asks nobody again, and what the agent changes does.
func TestLook_StaysInAPullRequest(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	h := &host{t: t, origins: map[string]string{repo: testrepo.Publish(t, repo)}}
	b := looksAt(t, pull, repo, h.serve)
	task := b.addWork("work.txt", "work")
	wt := task.WorktreePaths[repo]
	commit(t, wt, "db/a.sql", "create table a;")
	got := b.acceptAs(task, store.Acceptance{By: store.TriggerUser, LookedAt: b.toLookAt(task)})
	if !got.WaitsForHost() {
		t.Fatalf("status %q, landing %+v, want a pull request", got.Status, got.Landing)
	}
	if got = b.acceptAs(task, store.Acceptance{By: store.TriggerSync}); !got.WaitsForHost() || got.Landing.ByAutomation {
		t.Fatalf("after it was brought up to date: status %q, landing %+v", got.Status, got.Landing)
	}
	commit(t, wt, "db/a.sql", "drop table a;")
	wantLook(t, b.acceptAs(task, store.Acceptance{By: store.TriggerSync}), "db/a.sql has changed since you looked at it. Look at it again, and accept the work.")
}
