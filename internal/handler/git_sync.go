// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/core"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

var (
	failGitSyncs = failure.New(failure.Conflict, "git_syncing",
		"This repository is already syncing.")
	failGitNoUpstream = failure.New(failure.Conflict, "git_no_upstream",
		"This branch does not track a remote branch. Push it once with `git push -u origin HEAD`.")
	failGitPush = failure.New(failure.Fault, "git_push_failed",
		"The push failed.")
	failGitSync = failure.New(failure.Fault, "git_sync_failed",
		"Git reported an error. The server log has the details.")
	failRuleLand = failure.New(failure.Conflict, "rule_land",
		"Your organization requires a pull request for this branch. Nothing was pushed.")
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
	push := b.LandsFromHere(r.Context(), folder, shipchoice.LandPush) == shipchoice.LandPush
	done, err := b.SyncBranch(r.Context(), b.Runner.SyncBranch, runner.BranchSync{Folder: folder, Push: push})
	if err == nil && done.Kept > 0 && done.Got == 0 && done.Task == uuid.Nil {
		refuse(w, r, b.AgainstRule(failRuleLand, rules.RuleLand, false, folder))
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
	done, err := b.SyncBranch(r.Context(), b.Runner.SyncBranch, runner.BranchSync{Folder: folder, Onto: onto})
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
	done, err := b.SyncBranch(r.Context(), b.Runner.Settle, runner.BranchSync{Folder: req.Folder})
	answerSynced(w, r, done, err)
}

func answerSynced(w http.ResponseWriter, r *http.Request, done runner.Synced, err error) {
	if err != nil {
		refuse(w, r, whyNotSynced(err))
		return
	}
	reply.JSON(w, http.StatusOK, syncReport{Got: done.Got, Task: done.Task})
}

// whyNotSynced returns the answer for a sync that has failed.
func whyNotSynced(err error) *core.Refusal {
	if blocked, ok := errors.AsType[*gitbranch.InTheWay](err); ok {
		if blocked.Busy {
			return &core.Refusal{Failure: failGitUnfinished}
		}
		return &core.Refusal{Failure: failGitInTheWay, Details: map[string]any{"files": blocked.Files}}
	}
	failed, ok := errors.AsType[*runner.SyncError](err)
	switch {
	case errors.Is(err, runner.ErrSyncs):
		return &core.Refusal{Failure: failGitSyncs}
	case errors.Is(err, runner.ErrFollowsNone):
		return &core.Refusal{Failure: failGitNoUpstream}
	case !ok:
		return &core.Refusal{Failure: failGitSync, Cause: err}
	}
	switch failed.Step {
	case runner.SyncTurn:
		return &core.Refusal{Failure: failGitLanding}
	case runner.SyncFetch:
		return &core.Refusal{Failure: core.FailGitFetch, Cause: failed.Err}
	default:
		answer := &core.Refusal{Failure: failGitPush, Cause: failed.Err}
		if refused, ok := errors.AsType[*gitremote.Refused](err); ok {
			answer.Details = map[string]any{"output": strings.TrimSpace(refused.Output)}
		}
		return answer
	}
}
