// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// TestGitSync_WhyItFailed answers each failure with its own code and what a person can do with.
func TestGitSync_WhyItFailed(t *testing.T) {
	t.Parallel()
	repo, _ := newClone(t)
	a := newAPI(t, repo)
	for _, tc := range []struct {
		err    error
		status int
		text   string
	}{
		{runner.ErrSyncs, http.StatusConflict, `"git_syncing"`},
		{runner.ErrFollowsNone, http.StatusConflict, `"git_no_upstream"`},
		{&gitbranch.InTheWay{Files: []string{"a.txt"}}, http.StatusConflict, `"git_changes_in_the_way"`},
		{&gitbranch.InTheWay{Busy: true}, http.StatusConflict, `"git_operation_in_progress"`},
		{&runner.SyncError{Step: runner.SyncTurn, Err: errDiskFull}, http.StatusConflict, `"git_work_lands"`},
		{&runner.SyncError{Step: runner.SyncFetch, Err: errDiskFull}, http.StatusInternalServerError, `"git_fetch_failed"`},
		{&runner.SyncError{Step: runner.SyncPush, Err: errDiskFull}, http.StatusInternalServerError, `"git_push_failed"`},
		{&runner.SyncError{Step: runner.SyncPush, Err: &gitremote.Refused{Output: "main is protected\n"}}, http.StatusInternalServerError, `"output":"main is protected"`},
		{errDiskFull, http.StatusInternalServerError, `"git_sync_failed"`},
	} {
		a.r.SyncErr = tc.err
		wantReply(t, a.do(http.MethodPost, "/git/sync", workspaceBody(t, repo)), tc.status, tc.text)
	}
}

// TestGitSync_AConflict makes a task that is on its way to be merged, because the person has
// accepted it with the press. The answer names it.
func TestGitSync_AConflict(t *testing.T) {
	t.Parallel()
	repo, _ := newClone(t)
	a := newAPI(t, repo)
	conflict := runner.SyncWork{
		ID:     uuid.New(),
		Branch: "task/x", Worktrees: map[string]string{repo: t.TempDir()}, Targets: map[string]string{repo: "main"},
		Syncs: store.Syncs{Folder: repo, Branch: "main", Commit: "abc", Onto: "refs/remotes/origin/main", Push: true},
	}
	a.r.Conflict, a.r.Synced = &conflict, runner.Synced{Task: conflict.ID}
	wantReply(t, a.do(http.MethodPost, "/git/sync", workspaceBody(t, repo)), http.StatusOK, `{"got":0,"task":"`+conflict.ID.String()+`"}`)

	task, err := a.s.GetTask(t.Context(), conflict.ID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != store.TaskStatusCommitting || task.Title != "Sync main with origin/main" || !slices.Contains(a.r.LandCalls, task.ID) {
		t.Errorf("the task %q is %s, and %v land", task.Title, task.Status, a.r.LandCalls)
	}
	if task.Syncs == nil || *task.Syncs != conflict.Syncs || task.WorktreePaths[repo] != conflict.Worktrees[repo] {
		t.Errorf("the task has %+v and %v, want the commits to sync", task.Syncs, task.WorktreePaths)
	}
	if task.Evidence.LacksSomething() {
		t.Errorf("the task lacks %+v, want nothing that its agent was not asked for", task.Evidence)
	}
}

// TestGitStatus_WhileSyncing tells the pages, so that each shows it.
func TestGitStatus_WhileSyncing(t *testing.T) {
	t.Parallel()
	repo, _ := newClone(t)
	a := newAPI(t, repo)
	if rec := a.do(http.MethodGet, "/git/status", ""); strings.Contains(rec.Body.String(), `"syncing"`) {
		t.Errorf("nothing is synced, and the answer is %s", rec.Body)
	}
	a.r.Syncs = map[string]bool{repo: true}
	wantReply(t, a.do(http.MethodGet, "/git/status", ""), http.StatusOK, `"syncing":true`)
}

// TestGitStatus_EachFolderAtItsPlace checks that the answers, which are collected at the same time,
// are in the order of the folders.
func TestGitStatus_EachFolderAtItsPlace(t *testing.T) {
	t.Parallel()
	folders := make([]string, 8) // more than are asked at once
	for i := range folders {
		folders[i] = t.TempDir()
	}
	a := newAPI(t, folders...)
	var got []struct {
		Path string `json:"path"`
	}
	rec := a.do(http.MethodGet, "/git/status", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &got, jsonopt.Read); err != nil || len(got) != len(folders) {
		t.Fatalf("%d answers, %v", len(got), err)
	}
	for i := range got {
		if got[i].Path != folders[i] {
			t.Errorf("answer %d is about %s, want %s", i, got[i].Path, folders[i])
		}
	}
}
