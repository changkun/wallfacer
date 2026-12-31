// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
)

var (
	failGitFolder = failure.New(failure.Invalid, "git_folder_not_in_workspace",
		"This folder is not in the workspace.")
	failGitNoRepository = failure.New(failure.Invalid, "git_no_repository",
		"This folder is not a git repository.")
	failGitBranchName = failure.New(failure.Invalid, "git_branch_name_invalid",
		"Enter a valid branch name, without spaces, two dots in a row or a dash at the start.")
	failGitUnfinished = failure.New(failure.Conflict, "git_operation_in_progress",
		"A rebase, merge, cherry-pick or revert is in progress in this folder. Finish or abort it first.")
	failGitLanding = failure.New(failure.Conflict, "git_work_lands",
		"A task is being merged in this repository. Try again in a moment.")
	failGitListBranches = failure.New(failure.Fault, "git_branches_failed",
		"The branches could not be listed.")
	failGitCheckout = failure.New(failure.Conflict, "git_checkout_failed",
		"The branch was not switched.")
	failGitCreateBranch = failure.New(failure.Conflict, "git_create_branch_failed",
		"The branch was not created.")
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
	if !gitfolder.IsIn(folder) {
		fail(w, r, failGitNoRepository, nil)
		return false
	}
	return true
}

// refuseIfUnfinished answers the request when a git operation waits in the
// folder for the user to finish it, and reports whether it did.
func refuseIfUnfinished(w http.ResponseWriter, r *http.Request, folder string) bool {
	unfinished, err := gitbranch.Unfinished(r.Context(), folder)
	if err != nil {
		fail(w, r, failure.Internal, err)
		return true
	}
	if unfinished != "" {
		fail(w, r, failGitUnfinished, nil)
	}
	return unfinished != ""
}

// failGit answers a request with f and with what git printed.
func failGit(w http.ResponseWriter, r *http.Request, f failure.Failure, err error, output string) {
	failWith(w, r, f, err, map[string]any{"output": strings.TrimSpace(output)})
}

// changeFolder calls do for a command that changes the folder of the person, unless an
// operation is unfinished there. Tasks work in copies of their own and do not mind; only the
// moment in which work lands has to be over. The context of do goes on when the page that
// asked is closed, because git would stop in the middle.
func (b *Board) changeFolder(w http.ResponseWriter, r *http.Request, folder string, do func(ctx context.Context)) {
	release, err := b.HoldLine(r.Context(), folder, gitWaitsForLanding)
	if err != nil {
		fail(w, r, failGitLanding, err)
		return
	}
	defer release()
	if refuseIfUnfinished(w, r, folder) {
		return
	}
	ctx, cancel := outlive(r.Context())
	defer cancel()
	do(ctx)
}

// gitWaitsForLanding is how long the person waits for work that lands before they hear of it.
const gitWaitsForLanding = 10 * time.Second

// outlive returns the context of a command of git that goes on when nobody asks for it any
// more, and is asked to end when it takes too long.
func outlive(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), gitremote.Limit)
}

// gitAnswer runs a command in a folder of the person and returns all that git printed.
func gitAnswer(ctx context.Context, folder string, args ...string) (string, error) {
	out, said, err := gitrun.Run(ctx, folder, args...)
	return strings.TrimSpace(out + "\n" + said), err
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
	out, err := cmdexec.Git(folder, "branch", "--list", "--format=%(refname:short)").WithContext(r.Context()).Output()
	if err != nil {
		fail(w, r, failGitListBranches, err)
		return
	}
	resp := gitBranches{Branches: strings.Fields(out)} // a branch name has no spaces
	if current, err := cmdexec.Git(folder, "branch", "--show-current").WithContext(r.Context()).Output(); err == nil {
		resp.Current = current
	}
	reply.JSON(w, http.StatusOK, resp)
}

// isValidBranchName rejects branch names that are empty, contain "..", contain
// whitespace/control characters, or begin with "-". The branch is passed
// positionally to git without a "--" separator, so a leading dash would be
// interpreted as a flag (e.g. "-f", "--orphan") rather than a branch name.
func isValidBranchName(b string) bool {
	if b == "" || strings.Contains(b, "..") || strings.ContainsAny(b, " \t\n\r") {
		return false
	}
	return !strings.HasPrefix(b, "-")
}

// GitCheckout switches the active branch for a workspace.
func (b *Board) GitCheckout(w http.ResponseWriter, r *http.Request) {
	b.switchBranch(w, r, failGitCheckout, "checkout")
}

// GitCreateBranch creates a new branch in the workspace and checks it out.
func (b *Board) GitCreateBranch(w http.ResponseWriter, r *http.Request) {
	b.switchBranch(w, r, failGitCreateBranch, "checkout", "-b")
}

// switchBranch runs a git command that ends on the requested branch, and
// answers with f when git refuses.
func (b *Board) switchBranch(w http.ResponseWriter, r *http.Request, f failure.Failure, args ...string) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
		Branch    string `json:"branch"`
	}](w, r)
	if !ok || !b.requireGitFolder(w, r, req.Workspace) {
		return
	}
	if !isValidBranchName(req.Branch) {
		fail(w, r, failGitBranchName, nil)
		return
	}
	args = append(args, req.Branch)
	b.changeFolder(w, r, req.Workspace, func(ctx context.Context) {
		logger.Git.Info("switch branch", "workspace", req.Workspace, "args", args)
		if out, err := gitAnswer(ctx, req.Workspace, args...); err != nil {
			failGit(w, r, f, err, out)
			return
		}
		reply.JSON(w, http.StatusOK, gitBranch{req.Branch})
	})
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
