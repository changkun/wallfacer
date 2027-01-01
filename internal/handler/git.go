// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failGitFolder = failure.New(failure.Invalid, "git_folder_not_in_workspace",
		"This folder is not in the workspace.")
	failGitNoRepository = failure.New(failure.Invalid, "git_no_repository",
		"This folder is not a git repository.")
)

// gitBranch is the branch a workspace folder is on after a switch.
//
//ts:export GitBranch
type gitBranch struct {
	Branch string `json:"branch"`
}

// gitBranches lists the local branches of a workspace folder.
//
//ts:export GitBranches
type gitBranches struct {
	Branches []string `json:"branches"`
	Current  string   `json:"current"` // empty when no branch is checked out
}

// GitStatus returns git status for every folder of the workspace.
func (b *Board) GitStatus(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.CollectGitStatuses(r.Context()))
}

// gitPollInterval is how often GitStatusStream asks git.
const gitPollInterval = 5 * time.Second

// GitStatusStream sends the answer of GitStatus as an event without a name, and
// again whenever it has changed. While it is open, somebody looks at the console, and
// the remotes of the folders are asked for new commits.
func (b *Board) GitStatusStream(w http.ResponseWriter, r *http.Request) {
	stream, ok := openStream(w, r)
	if !ok {
		return
	}
	var sent []byte
	sendChanged := func(ctx context.Context) error {
		now, err := json.Marshal(b.CollectGitStatuses(ctx), jsonopt.Answer)
		if err != nil || bytes.Equal(now, sent) {
			return err
		}
		sent = now
		return stream.Message(now)
	}
	if err := sendChanged(r.Context()); err != nil {
		return
	}

	seen, leave := context.WithCancel(r.Context())
	var fetching sync.WaitGroup
	defer fetching.Wait()
	defer leave()
	fetching.Go(func() { b.FollowRemotes(seen) })

	poll := time.NewTicker(gitPollInterval)
	defer poll.Stop()
	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-poll.C:
			err = sendChanged(r.Context())
		case <-keepalive.C:
			err = stream.Heartbeat()
		}
		if err != nil {
			return
		}
	}
}

// requireGitFolder checks that a request may run git in a folder, and answers
// it when it may not.
func (b *Board) requireGitFolder(w http.ResponseWriter, r *http.Request, folder string) bool {
	if !b.RequireFolder(w, r, folder) {
		return false
	}
	if !b.IsRepository(folder) {
		fail(w, r, failGitNoRepository, nil)
		return false
	}
	return true
}

// TaskDiff returns the git diff for a task's worktrees versus their targets. ETag and
// Cache-Control headers are set so browsers can issue conditional requests.
func (b *Board) TaskDiff(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	diff, refused := b.DiffOf(r.Context(), id)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	answerDiff(w, r, diff)
}

// GitBranches returns the list of local branches for a workspace.
func (b *Board) GitBranches(w http.ResponseWriter, r *http.Request) {
	folder := r.URL.Query().Get("workspace")
	if !b.requireGitFolder(w, r, folder) {
		return
	}
	names, current, refused := b.Branches(r.Context(), folder)
	if refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, gitBranches{Branches: names, Current: current})
}

// GitCheckout switches the active branch for a workspace.
func (b *Board) GitCheckout(w http.ResponseWriter, r *http.Request) {
	b.switchBranch(w, r, false)
}

// GitCreateBranch creates a new branch in the workspace and checks it out.
func (b *Board) GitCreateBranch(w http.ResponseWriter, r *http.Request) {
	b.switchBranch(w, r, true)
}

func (b *Board) switchBranch(w http.ResponseWriter, r *http.Request, create bool) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
		Branch    string `json:"branch"`
	}](w, r)
	if !ok || !b.requireGitFolder(w, r, req.Workspace) {
		return
	}
	if refused := b.SwitchBranch(r.Context(), req.Workspace, req.Branch, create); refused != nil {
		refuse(w, r, refused)
		return
	}
	reply.JSON(w, http.StatusOK, gitBranch{req.Branch})
}

// RequireFolder checks that a folder belongs to the workspace, and answers the
// request when it does not.
func (b *Board) RequireFolder(w http.ResponseWriter, r *http.Request, folder string) bool {
	if !b.HasFolder(folder) {
		fail(w, r, failGitFolder, nil)
		return false
	}
	return true
}
