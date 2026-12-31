// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/project"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/work"
)

var (
	failGitSyncs = newFailure(http.StatusConflict, "git_syncing",
		"This repository is already syncing.")
	failGitNoUpstream = newFailure(http.StatusConflict, "git_no_upstream",
		"This branch does not track a remote branch. Push it once with `git push -u origin HEAD`.")
	// failGitFetch is a remote that cannot be asked for what is new.
	failGitFetch = newFailure(http.StatusInternalServerError, "git_fetch_failed",
		"The fetch failed. Check your connection and your access to the remote repository.")
	failGitPush = newFailure(http.StatusInternalServerError, "git_push_failed",
		"The push failed.")
	failGitSync = newFailure(http.StatusInternalServerError, "git_sync_failed",
		"Git reported an error. The server log has the details.")
)

// syncReport is what a sync of a branch has come to.
//
//ts:export BranchSynced
type syncReport struct {
	Got int `json:"got"` // the commits that came from the remote
	// Task is the one that resolves the conflicts. The branch gets both sides when it is merged.
	Task uuid.UUID `json:"task,omitzero"`
}

// GitSyncWorkspace brings the branch of a folder and the one that it follows together, and pushes
// unless a rule has commits land another way.
func (b *Board) GitSyncWorkspace(w http.ResponseWriter, r *http.Request) {
	folder, ok := b.folderToSync(w, r)
	if !ok {
		return
	}
	push := b.landsFromHere(r.Context(), folder, shipchoice.LandPush) == shipchoice.LandPush
	done, err := b.syncBranch(r.Context(), b.runner.SyncBranch, runner.BranchSync{Folder: folder, Push: push})
	if err == nil && done.Kept > 0 && done.Got == 0 && done.Task == uuid.Nil {
		b.against(failRuleLand, rules.RuleLand, false, folder).answer(w, r)
		return
	}
	answerSynced(w, r, done, err)
}

// GitRebaseOnMain puts the commits of the branch of a folder on those of the main branch of the
// remote.
func (b *Board) GitRebaseOnMain(w http.ResponseWriter, r *http.Request) {
	folder, ok := b.folderToSync(w, r)
	if !ok {
		return
	}
	onto := gitbranch.Remote(gitbranch.OfRemote(r.Context(), folder))
	done, err := b.syncBranch(r.Context(), b.runner.SyncBranch, runner.BranchSync{Folder: folder, Onto: onto})
	answerSynced(w, r, done, err)
}

func (b *Board) folderToSync(w http.ResponseWriter, r *http.Request) (folder string, ok bool) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
	}](w, r)
	if !ok || !b.requireGitFolder(w, r, req.Workspace) {
		return "", false
	}
	return req.Workspace, true
}

// SettleLineQuestion has work land in a repository again: the branch and that of the remote are
// brought together, or the remote is asked once more.
func (b *Board) SettleLineQuestion(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Folder string `json:"folder"`
	}](w, r)
	if !ok || !b.requireGitFolder(w, r, req.Folder) {
		return
	}
	done, err := b.syncBranch(r.Context(), b.runner.Settle, runner.BranchSync{Folder: req.Folder})
	answerSynced(w, r, done, err)
}

// syncBranch does what the person has asked for with one press. It goes on when the page is closed.
func (b *Board) syncBranch(ctx context.Context, do func(context.Context, runner.BranchSync) (runner.Synced, error), s runner.BranchSync) (runner.Synced, error) {
	s.Workspace = b.key
	s.Begin = func(ctx context.Context, conflict runner.SyncWork) error {
		return b.resolveInTask(ctx, conflict)
	}
	return do(context.WithoutCancel(ctx), s)
}

// resolveInTask makes the task for a branch that conflicts with its remote. Pressing Sync has
// accepted it: it is merged by itself unless its agent finds something that a person has to decide.
func (b *Board) resolveInTask(ctx context.Context, conflict runner.SyncWork) error {
	branch, onto := conflict.Syncs.Branch, conflict.Syncs.Remote()
	opts := store.TaskCreateOptions{
		ID: conflict.ID, Work: conflict.Work, Syncs: &conflict.Syncs, Project: project.First, CreatedBy: personIn(ctx),
		Title: fmt.Sprintf("Sync %s with %s", branch, onto),
		// The agent would otherwise try to bring the branch of the person up to date itself.
		Prompt: fmt.Sprintf("%[1]s of %[2]s and %[3]s have both changed, with conflicts. The branch that is checked out here has the commits that only this computer has. "+
			"They go on top of %[3]s, with the conflicts resolved.\n\nStay on this branch, and do not push. %[1]s and the remote are updated when this task is merged.",
			branch, filepath.Base(conflict.Syncs.Folder), onto),
	}
	_, err := b.createWithWork(ctx, work.Accept, opts)
	return err
}

func answerSynced(w http.ResponseWriter, r *http.Request, done runner.Synced, err error) {
	if err != nil {
		whyNotSynced(err).answer(w, r)
		return
	}
	reply.JSON(w, http.StatusOK, syncReport{Got: done.Got, Task: done.Task})
}

// whyNotSynced returns the answer for a sync that has failed.
func whyNotSynced(err error) *refusal {
	if blocked, ok := errors.AsType[*gitbranch.InTheWay](err); ok {
		if blocked.Busy {
			return &refusal{failure: failGitUnfinished}
		}
		return &refusal{failure: failGitInTheWay, details: map[string]any{"files": blocked.Files}}
	}
	failed, ok := errors.AsType[*runner.SyncError](err)
	switch {
	case errors.Is(err, runner.ErrSyncs):
		return &refusal{failure: failGitSyncs}
	case errors.Is(err, runner.ErrFollowsNone):
		return &refusal{failure: failGitNoUpstream}
	case !ok:
		return &refusal{failure: failGitSync, cause: err}
	}
	switch failed.Step {
	case runner.SyncTurn:
		return &refusal{failure: failGitLanding}
	case runner.SyncFetch:
		return &refusal{failure: failGitFetch, cause: failed.Err}
	default:
		answer := &refusal{failure: failGitPush, cause: failed.Err}
		if refused, ok := errors.AsType[*gitremote.Refused](err); ok {
			answer.details = map[string]any{"output": strings.TrimSpace(refused.Output)}
		}
		return answer
	}
}
