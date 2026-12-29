// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// changedWorktree adds a worktree in which a task has committed one file,
// changed and deleted others without committing, and left new ones untracked.
func changedWorktree(t *testing.T, repo string) string {
	t.Helper()
	commitFile(t, repo, "gone.txt", "to be deleted\n")
	wt := addWorktree(t, repo, "task/a")
	commitFile(t, repo, "later.txt", "the default branch moves on\n")
	commitFile(t, wt, "committed.txt", "committed line\n")
	must(t, os.WriteFile(filepath.Join(wt, "file.txt"), []byte("edited line\n"), 0o600))
	must(t, os.Remove(filepath.Join(wt, "gone.txt")))
	must(t, os.WriteFile(filepath.Join(wt, "new.txt"), []byte("untracked line\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(wt, "größe.txt"), []byte("line in a file with another name\n"), 0o600))
	return wt
}

// allChanges are the lines of the diff of a changedWorktree.
var allChanges = []string{
	"+committed line", "+edited line", "-to be deleted", "+untracked line", "+line in a file with another name",
}

// checkTester runs what the prompt of a test names and checks that it shows the changes of a
// changedWorktree. A new file is named there, and the agent reads it.
func checkTester(t *testing.T, prompt, worktree string) {
	t.Helper()
	shown := ""
	for _, command := range regexp.MustCompile("`git ([^`]+)`").FindAllStringSubmatch(prompt, -1) {
		shown += git(t, worktree, strings.Fields(strings.ReplaceAll(command[1], " -- <file>", ""))...) + "\n"
	}
	for _, want := range []string{"+committed line", "+edited line", "-to be deleted", "?? new.txt"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the tester does not see %q in\n%s", want, shown)
		}
	}
	if strings.Contains(shown, "moves on") {
		t.Errorf("the tester sees a change of the default branch in\n%s", shown)
	}
}

// Whoever looks at the work of a task sees the same: what it changed since it
// began, committed or not, and nothing that others did meanwhile.
func TestTaskDiff_IsTheSameForEveryReader(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	wt := changedWorktree(t, repo)
	status := git(t, wt, "status", "--porcelain")
	a := newAPI(t, repo)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt)
	check := func(reader, diff string) {
		t.Helper()
		for _, want := range allChanges {
			if !strings.Contains(diff, want) {
				t.Errorf("%s does not see %q", reader, want)
			}
		}
		if strings.Contains(diff, "moves on") {
			t.Errorf("%s sees a change of the default branch", reader)
		}
	}

	rec := a.get(id, "/diff")
	wantReply(t, rec, http.StatusOK, "")
	check("the diff view", decode[struct{ Diff string }](t, rec).Diff)

	t.Run("critic", func(t *testing.T) {
		adversarialtest.NeedEngine(t)
		oneRoundReview(t, a, func(_ context.Context, cwd string) (string, error) {
			for name, want := range map[string]string{
				"committed.txt": "committed line\n", "file.txt": "edited line\n", "new.txt": "untracked line\n",
			} {
				if got, err := os.ReadFile(filepath.Join(cwd, name)); err != nil || string(got) != want {
					t.Errorf("the critic's %s = %q, %v, want %q", name, got, err, want)
				}
			}
			if _, err := os.Stat(filepath.Join(cwd, "gone.txt")); !os.IsNotExist(err) {
				t.Error("the critic still has the deleted file")
			}
			return noAttacks, nil
		})
		var asked atomic.Bool
		a.r.ReviewFn = criticPrompt(func(prompt string) {
			asked.Store(true)
			check("the critic", prompt)
		}, a.r.ReviewFn)
		wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
		a.settle(t)
		if !asked.Load() {
			t.Error("the critic was not asked")
		}
	})

	wantReply(t, a.post(id, "/test", ""), http.StatusOK, "testing")
	run, _ := a.r.run(id)
	checkTester(t, run.prompt, wt)

	if got := git(t, wt, "status", "--porcelain"); got != status {
		t.Errorf("looking at the work changed it:\n%s\nwant\n%s", got, status)
	}
}

// putAway returns the working copy of a repository in which something is committed and
// something is not, and whose files are away.
func putAway(t *testing.T, repo string) string {
	t.Helper()
	c := workcopy.Copy{Folder: repo, Dir: filepath.Join(t.TempDir(), "app")}
	must(t, c.Make(t.Context(), "task/away", testrepo.Tip(t, repo, "HEAD")))
	commitFile(t, c.Dir, "committed.txt", "committed\n")
	must(t, os.WriteFile(filepath.Join(c.Dir, "new.txt"), []byte("new\n"), 0o644))
	must(t, c.PutAway(t.Context(), t.TempDir()))
	return c.Dir
}

func TestTaskDiff_NamesFilesTheSameWithAnyGitSettings(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	wt := changedWorktree(t, repo)
	git(t, repo, "config", "diff.mnemonicPrefix", "true")
	git(t, repo, "config", "color.ui", "always")
	a := newAPI(t, repo)
	names := func(when string, id uuid.UUID, files ...string) {
		t.Helper()
		rec := a.get(id, "/diff")
		wantReply(t, rec, http.StatusOK, "")
		diff := decode[struct{ Diff string }](t, rec).Diff
		for _, file := range files {
			if want := "\n+++ b/" + file + "\n"; !strings.Contains(diff, want) {
				t.Errorf("%s: no %q in\n%s", when, want, diff)
			}
		}
	}
	names("in the working copy", a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt), "committed.txt", "file.txt", "new.txt")

	names("while the files are away", a.seedWith(t, store.TaskStatusWaiting, "sess-2", repo, putAway(t, repo)), "committed.txt", "new.txt")
}

// The automatic test sees the same as one that a person starts.
func TestTaskDiff_AutomaticTestSeesUncommittedWork(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t, repo)
	wt := changedWorktree(t, repo)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt)
	a.switchOn(t, "autotest")
	run, ok := a.r.run(id)
	if !ok {
		t.Fatal("no test agent started")
	}
	checkTester(t, run.prompt, wt)
}

// A diff that cannot be made is not an empty one: nothing is judged by it.
func TestTaskDiff_FailureIsNotAnEmptyDiff(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	wt := changedWorktree(t, repo)
	index := filepath.Join(git(t, wt, "rev-parse", "--absolute-git-dir"), "index")
	must(t, os.WriteFile(index, []byte("damaged"), 0o600))
	a := newAPI(t, repo)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt)

	wantReply(t, a.get(id, "/diff"), http.StatusInternalServerError, `"code":"task_diff_failed"`)
	wantReply(t, a.post(id, "/test", ""), http.StatusInternalServerError, `"code":"task_diff_failed"`)
	if got := a.status(t, id); got != store.TaskStatusWaiting {
		t.Errorf("status = %s, want the task still waiting", got)
	}
	oneRoundReview(t, a, func(context.Context, string) (string, error) { return noAttacks, nil })
	wantReply(t, a.post(id, "/review", ""), http.StatusAccepted, "running")
	a.settle(t)
	if got := a.task(t, id).ReviewUnresolved; got != nil {
		t.Errorf("the review found %d attacks in work it could not read", *got)
	}
}

// The changes of a task stay readable while it is merged: between the merge
// and the removal of the worktree, and while the worktree is being removed.
func TestTaskDiff_WhileTheTaskIsMerged(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	wt := addWorktree(t, repo, "task/a")
	base := testrepo.Tip(t, repo, "HEAD")
	commitFile(t, wt, "committed.txt", "committed line\n")
	git(t, repo, "merge", "--ff-only", "task/a")
	hash := testrepo.Tip(t, repo, "HEAD")
	a := newAPI(t, repo)
	id := a.seedWith(t, store.TaskStatusCommitting, "sess-1", repo, wt)
	must(t, a.s.UpdateTaskBaseCommitHashes(t.Context(), id, map[string]string{repo: base}))
	must(t, a.s.UpdateTaskCommitHashes(t.Context(), id, map[string]string{repo: hash}))

	wantReply(t, a.get(id, "/diff"), http.StatusOK, "+committed line")
	must(t, os.Remove(filepath.Join(wt, ".git")))
	must(t, os.Remove(filepath.Join(wt, "committed.txt")))
	must(t, a.s.UpdateTaskTitle(t.Context(), id, "another title")) // the answer before is not used again
	wantReply(t, a.get(id, "/diff"), http.StatusOK, "+committed line")
}

// What a retry does after an earlier merge is not hidden by that merge.
func TestTaskDiff_WorkAfterAnEarlierMerge(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	wt := addWorktree(t, repo, "task/a")
	a := newAPI(t, repo)
	id := a.seedWith(t, store.TaskStatusCommitting, "sess-1", repo, wt)
	must(t, a.s.UpdateTaskCommitHashes(t.Context(), id, map[string]string{repo: testrepo.Tip(t, repo, "HEAD")}))
	commitFile(t, wt, "second.txt", "second line\n")
	wantReply(t, a.get(id, "/diff"), http.StatusOK, "+second line")
}
