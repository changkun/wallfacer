// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

func TestCommitPipelinePersistsCommitHistoryBeforeCleanup(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, r := setupTestRunner(t, []string{repo})
	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Two feedback changes"})
	if err != nil {
		t.Fatal(err)
	}
	paths, branch, err := r.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskWorktrees(ctx, task.ID, paths, branch); err != nil {
		t.Fatal(err)
	}
	wt := paths[repo]
	for turn, name := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(wt, name+".txt"), []byte(name+" change\n"), 0644); err != nil {
			t.Fatal(err)
		}
		gitRun(t, wt, "add", ".")
		gitRun(t, wt, "commit", "-m", name+" feedback change")
		if err := r.captureTaskCommits(ctx, task.ID, turn+1); err != nil {
			t.Fatal(err)
		}
	}
	// The target has moved, so that the commits are written anew when they reach it.
	gitRun(t, repo, "commit", "--allow-empty", "-m", "of somebody else")
	landWork(t, s, r, task.ID, store.TaskStatusDone)
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatal("commit did not clean up worktree")
	}
	raw, err := os.ReadFile(filepath.Join(s.DataDir(), task.ID.String(), "commit-history.json"))
	if err != nil {
		t.Fatalf("task lost its commit history after cleanup: %v", err)
	}
	var history []store.TaskCommit
	if err := json.Unmarshal(raw, &history, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || !strings.Contains(history[0].Patch, "+first change") || !strings.Contains(history[1].Patch, "+second change") {
		t.Fatal("commit history did not retain both patches")
	}
	if history[0].Turn != 1 || history[1].Turn != 2 {
		t.Fatal("feedback turn attribution lost")
	}
	if on := gitRun(t, repo, "log", "--reverse", "--format=%H", "-2", "main"); on != history[0].Hash+"\n"+history[1].Hash {
		t.Fatalf("the history has %s and %s, main has %s", history[0].Hash, history[1].Hash, on)
	}
	reopened, err := storetest.NewFileStore(t, s.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := TaskCommits(ctx, computer.New(), reopened, task.ID)
	if err != nil || len(persisted) != 2 {
		t.Fatalf("history unreadable after restart: %v", err)
	}

}

func TestTaskCommitsAmendRetryAndMultipleRepositories(t *testing.T) {
	t.Parallel()
	a, b := NewRepo(t), NewRepo(t)
	s, r := setupTestRunner(t, []string{a, b})
	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "history"})
	if err != nil {
		t.Fatal(err)
	}
	paths, branch, err := r.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskWorktrees(ctx, task.ID, paths, branch); err != nil {
		t.Fatal(err)
	}
	if commits, err := TaskCommits(ctx, computer.New(), s, task.ID); err != nil || len(commits) != 0 {
		t.Fatal("unchanged worktree included base commits")
	}
	writeCommit := func(repo, content string, amend bool) {
		t.Helper()
		wt := paths[repo]
		if err := os.WriteFile(filepath.Join(wt, "feature.txt"), []byte(content+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		gitRun(t, wt, "add", ".")
		args := []string{"commit", "-m", content}
		if amend {
			args = append(args, "--amend")
		}
		gitRun(t, wt, args...)
	}
	writeCommit(a, "original", false)
	if err := r.captureTaskCommits(ctx, task.ID, 1); err != nil {
		t.Fatal(err)
	}
	writeCommit(a, "amended", true)
	writeCommit(b, "other repository", false)
	live, err := TaskCommits(ctx, computer.New(), s, task.ID)
	if err != nil || len(live) != 2 || live[0].Subject != "amended" || live[1].Subject != "other repository" {
		t.Fatalf("commits %+v, %v, want those of both repositories as they are now", live, err)
	}
	saved, _ := s.GetTaskCommits(task.ID)
	if len(saved) != 1 {
		t.Fatal("GET discovery mutated saved history")
	}
	if err := r.captureTaskCommits(ctx, task.ID, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(ctx, task.ID, store.TaskStatusFailed); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetTaskForRetry(ctx, task.ID, "retry", true); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskWorktrees(ctx, task.ID, paths, branch); err != nil {
		t.Fatal(err)
	}
	writeCommit(a, "retry change", false)
	if err := r.captureTaskCommits(ctx, task.ID, 1); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetTaskCommits(task.ID)
	if err != nil || len(got) != 3 {
		t.Fatalf("history after retry: %v", err)
	}
	if got[0].Turn != 2 || got[0].Attempt != 1 || !strings.Contains(got[0].Patch, "+amended") {
		t.Fatal("the commit of the first attempt is lost")
	}
	last := got[len(got)-1]
	if last.Attempt != 2 || last.Turn != 1 || !strings.Contains(last.Patch, "+retry change") {
		t.Fatal("retry attribution incorrect")
	}
}

func TestCommitHistorySnapshotAndEmptyRepositoryE2E(t *testing.T) {
	t.Parallel()
	for _, emptyGit := range []bool{false, true} {
		name := "plain-directory"
		if emptyGit {
			name = "empty-git-repository"
		}
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			if emptyGit {
				gitRun(t, repo, "init", "-b", "main")
			}
			s, r := setupTestRunner(t, []string{repo})
			ctx := context.Background()
			task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "first implementation"})
			if err != nil {
				t.Fatal(err)
			}
			paths, branch, err := r.EnsureTaskWorktrees(task.ID, nil, "")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.UpdateTaskWorktrees(ctx, task.ID, paths, branch); err != nil {
				t.Fatal(err)
			}
			wt := paths[repo]
			if err := os.WriteFile(filepath.Join(wt, "first.txt"), []byte("first implementation\n"), 0644); err != nil {
				t.Fatal(err)
			}
			gitRun(t, wt, "add", ".")
			gitRun(t, wt, "commit", "-m", "first implementation")
			landWork(t, s, r, task.ID, store.TaskStatusDone)
			content, err := os.ReadFile(filepath.Join(repo, "first.txt"))
			if err != nil || string(content) != "first implementation\n" {
				t.Fatalf("work did not reach original workspace: %v", err)
			}
			commits, err := TaskCommits(ctx, computer.New(), s, task.ID)
			if err != nil || len(commits) != 1 || !strings.Contains(commits[0].Patch, "+first implementation") {
				t.Fatalf("snapshot history lost or included synthetic root: %v", err)
			}
			_, gitErr := os.Stat(filepath.Join(repo, ".git"))
			if emptyGit && gitErr != nil {
				t.Fatal("original repository metadata removed")
			}
			if !emptyGit && !os.IsNotExist(gitErr) {
				t.Fatal("synthetic repository leaked into workspace")
			}
		})
	}
}

func TestCommitHistoryFailureKeepsWorktree(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, r := setupTestRunner(t, []string{repo})
	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "history"})
	if err != nil {
		t.Fatal(err)
	}
	paths, branch, err := r.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskWorktrees(ctx, task.ID, paths, branch); err != nil {
		t.Fatal(err)
	}
	wt := paths[repo]
	gitRun(t, wt, "commit", "--allow-empty", "-m", "preserve this")
	if err := os.Mkdir(filepath.Join(s.DataDir(), task.ID.String(), "commit-history.json"), 0700); err != nil {
		t.Fatal(err)
	}
	got := landWork(t, s, r, task.ID, store.TaskStatusWaiting)
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("worktree deleted despite history failure")
	}
	if got.Landing.Stop == nil || !strings.Contains(got.Landing.Stop.Detail, "commit-history.json") {
		t.Fatalf("history failure not visible: %+v", got.Landing.Stop)
	}
}

// A task that ends has its working copies removed while its history is read.
func TestTaskCommitsWhileTheWorktreeGoes(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	s, _ := setupTestRunner(t, []string{repo})
	ctx := context.Background()
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "history"})
	if err != nil {
		t.Fatal(err)
	}
	// Git has begun to remove it: the folder stands, and is no repository.
	if err := s.UpdateTaskWorktrees(ctx, task.ID, map[string]string{repo: t.TempDir()}, "task"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTaskCommits(task.ID, []store.TaskCommit{{Repository: repo, Hash: "a1", Subject: "saved before"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := TaskCommits(ctx, computer.New(), s, task.ID); err == nil {
		t.Error("the broken worktree of a task that goes on is not reported")
	}
	for _, status := range []store.TaskStatus{store.TaskStatusCommitting, store.TaskStatusDone, store.TaskStatusCancelled} {
		if err := s.ForceUpdateTaskStatus(ctx, task.ID, status); err != nil {
			t.Fatal(err)
		}
		commits, err := TaskCommits(ctx, computer.New(), s, task.ID)
		if err != nil || len(commits) != 1 {
			t.Errorf("%s: %d commits, %v", status, len(commits), err)
		}
	}
}
