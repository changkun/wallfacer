// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
)

// workspaceBody is the body of a request about a workspace, with a branch when
// one is given.
func workspaceBody(t *testing.T, workspace string, branch ...string) string {
	t.Helper()
	body := map[string]string{"workspace": workspace}
	if len(branch) > 0 {
		body["branch"] = branch[0]
	}
	return toJSON(t, body)
}

func TestGitRequest_FolderWithoutGitIsRefused(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	a := newAPI(t, folder)
	for _, path := range []string{"push", "sync", "rebase-on-main"} {
		wantReply(t, a.do(http.MethodPost, "/api/git/"+path, workspaceBody(t, folder)), http.StatusBadRequest, `"code":"git_no_repository"`)
	}
	for _, path := range []string{"checkout", "create-branch"} {
		wantReply(t, a.do(http.MethodPost, "/api/git/"+path, workspaceBody(t, folder, "x")), http.StatusBadRequest, `"code":"git_no_repository"`)
	}
	wantReply(t, a.do(http.MethodGet, "/api/git/branches?workspace="+queryEscape(folder), ""), http.StatusBadRequest, `"code":"git_no_repository"`)
}

// Both ways of catching up move the local commits on top of the remote ones.
func TestGitRequest_CatchUpKeepsLocalCommits(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"sync", "rebase-on-main"} {
		t.Run(path, func(t *testing.T) {
			repo, origin := newClone(t)
			pushFrom(t, origin, "remote.txt", "remote\n")
			commitFile(t, repo, "local.txt", "local\n")

			a := newAPI(t, repo)
			wantReply(t, a.do(http.MethodPost, "/api/git/"+path, workspaceBody(t, repo)), http.StatusOK, "output")
			if got := git(t, repo, "log", "--format=%s", "-2"); got != "write local.txt\nwrite remote.txt" {
				t.Errorf("history = %q, want the local commit on top of the remote one", got)
			}
		})
	}
}

// A conflict is reported and the workspace is left as it was.
func TestGitRequest_ConflictLeavesTheWorkspaceAsItWas(t *testing.T) {
	t.Parallel()
	repo, origin := newClone(t)
	pushFrom(t, origin, "file.txt", "remote\n")
	commitFile(t, repo, "file.txt", "local\n")
	head := git(t, repo, "rev-parse", "HEAD")

	a := newAPI(t, repo)
	wantReply(t, a.do(http.MethodPost, "/api/git/sync", workspaceBody(t, repo)), http.StatusConflict, `"code":"git_rebase_conflict"`)
	if got := git(t, repo, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD moved from %s to %s", head, got)
	}
	if got := git(t, repo, "status", "--porcelain"); got != "" {
		t.Errorf("the workspace is left with changes: %s", got)
	}
}

// pushFrom commits a file in a clone of its own and pushes it to origin.
func pushFrom(t *testing.T, origin, name, content string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(dir), "clone", "-q", origin, dir)
	setIdentity(t, dir)
	commitFile(t, dir, name, content)
	git(t, dir, "push", "-q", "origin", "main")
}

func TestGitRequest_GitFailuresAreShown(t *testing.T) {
	t.Parallel()
	repo, origin := newClone(t)
	must(t, os.RemoveAll(origin))
	a := newAPI(t, repo)
	wantReply(t, a.do(http.MethodPost, "/api/git/sync", workspaceBody(t, repo)), http.StatusInternalServerError, `"code":"git_fetch_failed"`)
	wantReply(t, a.do(http.MethodPost, "/api/git/checkout", workspaceBody(t, repo, "nowhere")), http.StatusConflict, "nowhere")
	wantReply(t, a.do(http.MethodPost, "/api/git/create-branch", workspaceBody(t, repo, "main")), http.StatusConflict, "already exists")
	if got := git(t, repo, "branch", "--show-current"); got != "main" {
		t.Errorf("current branch = %q, want main", got)
	}
}

// The sync of a workspace is refused while a task still needs its local state.
func TestGitRequest_SyncWaitsForDependingTasks(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	a := newAPI(t, repo)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, repo)
	wantReply(t, a.do(http.MethodPost, "/api/git/sync", workspaceBody(t, repo)), http.StatusConflict, id.String())
}

type taskDiff struct {
	Diff         string         `json:"diff"`
	BehindCounts map[string]int `json:"behind_counts"`
}

// Once the worktree is gone, the change is rebuilt from what the repository
// still knows about the task.
func TestGitRequest_DiffAfterTheWorktreeIsGone(t *testing.T) {
	t.Parallel()
	repo := newRepo(t)
	base := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "checkout", "-q", "-b", "task/kept")
	commitFile(t, repo, "parser.go", "package parser\n")
	commit := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "checkout", "-q", "main")
	commitFile(t, repo, "later.txt", "later\n")
	gone := filepath.Join(t.TempDir(), "gone")

	cases := []struct {
		name         string
		branch       string
		commit, base string
		want         string
	}{
		{"both commits known", "", commit, base, "+package parser"},
		{"only the result known", "", commit, "", "+package parser"},
		{"branch still there", "task/kept", "", "", "+package parser"},
		{"nothing known", "", "", "", ""},
		{"branch deleted", "task/deleted", "", "", ""},
		{"commits collected", "", strings.Repeat("a", 40), strings.Repeat("b", 40), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t, repo)
			id := a.seed(t, store.TaskStatusDone, "")
			must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{repo: gone}, tc.branch))
			if tc.commit != "" {
				must(t, a.s.UpdateTaskCommitHashes(t.Context(), id, map[string]string{repo: tc.commit}))
			}
			if tc.base != "" {
				must(t, a.s.UpdateTaskBaseCommitHashes(t.Context(), id, map[string]string{repo: tc.base}))
			}
			rec := a.get(id, "/diff")
			wantReply(t, rec, http.StatusOK, "")
			got := decode[taskDiff](t, rec).Diff
			if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
				t.Errorf("diff = %q, want %q", got, tc.want)
			}
			if strings.Contains(got, "later.txt") {
				t.Error("the diff shows a change that is not the task's")
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "immutable" {
				t.Errorf("Cache-Control = %q, want a finished task to be immutable", cc)
			}
			// The answer from the cache is the same.
			if again := a.get(id, "/diff"); again.Body.String() != rec.Body.String() || again.Header().Get("Cache-Control") != "immutable" {
				t.Errorf("second answer = %s, want the same", again.Body)
			}
		})
	}
}

// A task over several repositories names each of them, and an unrelated history
// is compared with the default branch.
func TestGitRequest_DiffOverSeveralRepositories(t *testing.T) {
	t.Parallel()
	repo, other := newRepo(t), newRepo(t)
	wt := addWorktree(t, repo, "task/a")
	commitFile(t, wt, "parser.go", "package parser\n")
	otherWT := addWorktree(t, other, "task/b")
	git(t, otherWT, "checkout", "-q", "--orphan", "task/c")
	commitFile(t, otherWT, "file.txt", "rewritten\n")

	a := newAPI(t, repo, other)
	id := a.seed(t, store.TaskStatusWaiting, "")
	wantReply(t, a.get(id, "/diff"), http.StatusOK, `"diff":""`)

	must(t, a.s.UpdateTaskWorktrees(t.Context(), id, map[string]string{repo: wt, other: otherWT}, "task/a"))
	rec := a.get(id, "/diff")
	wantReply(t, rec, http.StatusOK, "")
	got := decode[taskDiff](t, rec).Diff
	for _, want := range []string{"=== " + filepath.Base(repo) + " ===", "=== " + filepath.Base(other) + " ===", "+package parser", "+rewritten"} {
		if !strings.Contains(got, want) {
			t.Errorf("the diff lacks %q", want)
		}
	}
}

// unfinished are git operations that stop on a conflict in the folder that
// conflicted returns, and wait there for the user.
var unfinished = map[string][]string{
	"rebase":      {"rebase", "origin/main"},
	"merge":       {"merge", "origin/main"},
	"cherry-pick": {"cherry-pick", "origin/main"},
	"revert":      {"revert", "--no-edit", "HEAD~1"},
}

// conflicted creates a repository with two local commits that conflict with
// the remote one.
func conflicted(t *testing.T) string {
	t.Helper()
	repo, origin := newClone(t)
	pushFrom(t, origin, "file.txt", "remote\n")
	commitFile(t, repo, "file.txt", "local\n")
	commitFile(t, repo, "file.txt", "local again\n")
	git(t, repo, "fetch", "-q", "origin")
	return repo
}

// stopIn starts a git operation that stops on a conflict, and returns what git
// says about the folder then.
func stopIn(t *testing.T, folder string, operation []string) string {
	t.Helper()
	if out, err := gitCommand(folder, operation...).CombinedOutput(); err == nil {
		t.Fatalf("git %v went through, want a conflict: %s", operation, out)
	}
	return git(t, folder, "status")
}

// What the user has started in the folder and not finished stays theirs.
func TestGitRequest_UnfinishedOperationIsLeftAlone(t *testing.T) {
	t.Parallel()
	for name, operation := range unfinished {
		t.Run(name, func(t *testing.T) {
			repo := conflicted(t)
			state := stopIn(t, repo, operation)
			a := newAPI(t, repo)
			for _, path := range []string{"sync", "rebase-on-main", "checkout", "create-branch"} {
				var branch []string
				if path == "checkout" || path == "create-branch" {
					branch = []string{"other"}
				}
				wantReply(t, a.do(http.MethodPost, "/api/git/"+path, workspaceBody(t, repo, branch...)),
					http.StatusConflict, `"code":"git_operation_in_progress"`)
				if got := git(t, repo, "status"); got != state {
					t.Fatalf("after %s git says\n%s\nwant\n%s", path, got, state)
				}
			}
		})
	}
}

// The same holds for the worktree of a task, whoever asks for the sync.
func TestGitRequest_UnfinishedOperationInAWorktreeIsLeftAlone(t *testing.T) {
	t.Parallel()
	repo := conflicted(t)
	wt := addWorktree(t, repo, "task/x")
	git(t, repo, "reset", "-q", "--hard", "origin/main")
	state := stopIn(t, wt, unfinished["merge"])
	a := newAPI(t, repo)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", repo, wt)

	wantReply(t, a.post(id, "/sync", ""), http.StatusConflict, `"code":"task_git_operation_in_progress"`)
	a.switchOn(t, "autosync")
	if got := a.status(t, id); got != store.TaskStatusWaiting {
		t.Errorf("status = %s, want the task still waiting", got)
	}
	if got := git(t, wt, "status"); got != state {
		t.Errorf("git says\n%s\nwant\n%s", got, state)
	}
}
