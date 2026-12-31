// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
	"latere.ai/x/wallfacer/internal/pkg/gitrun"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

var (
	failGitFolder = newFailure(http.StatusBadRequest, "git_folder_not_in_workspace",
		"This folder is not in the workspace.")
	failGitNoRepository = newFailure(http.StatusBadRequest, "git_no_repository",
		"This folder is not a git repository.")
	failGitBranchName = newFailure(http.StatusBadRequest, "git_branch_name_invalid",
		"Enter a valid branch name, without spaces, two dots in a row or a dash at the start.")
	failGitUnfinished = newFailure(http.StatusConflict, "git_operation_in_progress",
		"A rebase, merge, cherry-pick or revert is in progress in this folder. Finish or abort it first.")
	failGitLanding = newFailure(http.StatusConflict, "git_work_lands",
		"A task is being merged in this repository. Try again in a moment.")
	failGitListBranches = newFailure(http.StatusInternalServerError, "git_branches_failed",
		"The branches could not be listed.")
	failGitCheckout = newFailure(http.StatusConflict, "git_checkout_failed",
		"The branch was not switched.")
	failGitCreateBranch = newFailure(http.StatusConflict, "git_create_branch_failed",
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

// folderGit is what git says about a folder of the workspace.
//
//ts:export FolderGit
type folderGit struct {
	Path            string `json:"path"`
	Name            string `json:"name"`
	IsGitRepo       bool   `json:"is_git_repo"`
	Branch          string `json:"branch,omitempty"` // empty when no branch is checked out
	RemoteURL       string `json:"remote_url,omitempty"`
	HasRemote       bool   `json:"has_remote"` // whether the branch follows one of a remote
	AheadCount      int    `json:"ahead_count"`
	BehindCount     int    `json:"behind_count"`
	MainBranch      string `json:"main_branch,omitempty"` // the default branch of the remote
	BehindMainCount int    `json:"behind_main_count"`
	// Syncing is set while git brings the branch and that of the remote together.
	Syncing bool `json:"syncing,omitzero"`
}

// collectStatuses fetches git status for all workspaces concurrently,
// capping parallelism at 4 to avoid overwhelming the system with git subprocesses.
func (b *Board) collectStatuses(ctx context.Context) []folderGit {
	workspaces := b.Folders()
	results := make([]folderGit, len(workspaces))
	var g errgroup.Group
	g.SetLimit(4) // at most 4 git processes, and at most 4 goroutines
	for i, ws := range workspaces {
		g.Go(func() error {
			results[i] = gitOf(ctx, ws)
			results[i].Syncing = b.runner.Syncing(ctx, ws)
			return nil
		})
	}
	_ = g.Wait() // every task returns nil
	return results
}

// gitOf says about a folder as much as can be read. It is asked every few seconds, so git is started
// only for what has changed since. What cannot be read is left out: the page shows the rest, and
// a press on one of its buttons shows what is wrong.
func gitOf(ctx context.Context, folder string) folderGit {
	s := folderGit{Path: folder, Name: filepath.Base(folder)}
	if !gitfolder.IsIn(folder) {
		return s
	}
	s.IsGitRepo = true
	s.Branch, _ = gitref.Branch(ctx, folder)
	s.RemoteURL = gitorigin.Address(folder)
	followed, _ := gitbranch.Followed(ctx, folder)
	if followed == "" {
		return s
	}
	s.HasRemote = true
	s.AheadCount, s.BehindCount, _ = gitbranch.Apart(ctx, folder, "HEAD", followed)
	s.MainBranch = gitbranch.OfRemote(ctx, folder)
	if s.Branch != s.MainBranch {
		_, s.BehindMainCount, _ = gitbranch.Apart(ctx, folder, "HEAD", gitbranch.Remote(s.MainBranch)) // which the remote may not have
	}
	return s
}

// GitStatus returns git status for every folder of the workspace.
func (b *Board) GitStatus(w http.ResponseWriter, r *http.Request) {
	reply.JSON(w, http.StatusOK, b.collectStatuses(r.Context()))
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
		now, err := json.Marshal(b.collectStatuses(ctx), jsonopt.Answer)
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
	fetching.Go(func() { b.followRemotes(seen) })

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
		fail(w, r, failInternal, err)
		return true
	}
	if unfinished != "" {
		fail(w, r, failGitUnfinished, nil)
	}
	return unfinished != ""
}

// failGit answers a request with f and with what git printed.
func failGit(w http.ResponseWriter, r *http.Request, f failure, err error, output string) {
	failWith(w, r, f, err, map[string]any{"output": strings.TrimSpace(output)})
}

// changeFolder calls do for a command that changes the folder of the person, unless an
// operation is unfinished there. Tasks work in copies of their own and do not mind; only the
// moment in which work lands has to be over. The context of do goes on when the page that
// asked is closed, because git would stop in the middle.
func (b *Board) changeFolder(w http.ResponseWriter, r *http.Request, folder string, do func(ctx context.Context)) {
	release, err := b.holdLine(r.Context(), folder, gitWaitsForLanding)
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

// landedDiff returns what a task has brought into a repository, from the commits on record.
func landedDiff(ctx context.Context, repoPath string, task *store.Task) string {
	commit := task.CommitHashes[repoPath]
	if commit == "" {
		return ""
	}
	args := gitpatch.Args("show", commit)
	if base := task.BaseCommitHashes[repoPath]; base != "" {
		args = gitpatch.Args("diff", base, commit)
	}
	out, err := cmdexec.Git(repoPath, args...).WithContext(ctx).Output()
	if err != nil {
		logger.Git.Debug("read what a task has landed", "repo", repoPath, "error", err)
	}
	return out
}

// taskDiff is what a task changed, as one patch over all its repositories.
//
//ts:export TaskDiff
type taskDiff struct {
	Diff string `json:"diff"`
	// BehindCounts is the number of commits each repository's task branch is
	// behind its target, by the name of the folder. Those up to date are left
	// out.
	BehindCounts map[string]int `json:"behind_counts"`
}

// TaskDiff returns the git diff for a task's worktrees versus their targets. ETag and
// Cache-Control headers are set so browsers can issue conditional requests.
func (b *Board) TaskDiff(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	diff, refused := b.diffOf(r.Context(), id)
	if refused != nil {
		refused.answer(w, r)
		return
	}
	answerDiff(w, r, diff)
}

// diffOf returns what a task has changed. It is kept: that of a task that has ended for good
// (done, cancelled or archived) for ever, and that of any other one for constants.DiffCacheTTL
// (10 s), and both only until the task changes.
func (b *Board) diffOf(ctx context.Context, id uuid.UUID) (diffCacheEntry, *refusal) {
	s := b.store
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return diffCacheEntry{}, &refusal{failure: failTaskNotFound, cause: err}
	}
	if len(task.WorktreePaths) == 0 {
		return newDiffCacheEntry(taskDiff{BehindCounts: map[string]int{}}, task), nil
	}

	if entry, ok := b.diffCache.get(id, task.UpdatedAt); ok {
		return entry, nil
	}

	task, patches, err := readPatches(ctx, s, task)
	if err != nil {
		return diffCacheEntry{}, &refusal{failure: failTaskDiff, cause: err}
	}
	var combined strings.Builder
	for _, p := range patches {
		if len(task.WorktreePaths) > 1 {
			fmt.Fprintf(&combined, "=== %s ===\n", filepath.Base(p.workspace))
		}
		combined.WriteString(p.diff)
	}
	behindCounts := make(map[string]int)
	for repoPath, worktreePath := range task.WorktreePaths {
		if _, err := os.Stat(workcopy.At(worktreePath)); err != nil || !gitfolder.IsIn(repoPath) {
			continue
		}
		if n, err := b.countBehind(ctx, task, repoPath); err == nil && n > 0 {
			behindCounts[filepath.Base(repoPath)] = n
		}
	}

	entry := newDiffCacheEntry(taskDiff{Diff: combined.String(), BehindCounts: behindCounts}, task)
	// The worktrees of a task that works, or is being synced, change all the time.
	if task.Status != store.TaskStatusInProgress {
		b.diffCache.set(id, entry)
	}
	return entry, nil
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
func (b *Board) switchBranch(w http.ResponseWriter, r *http.Request, f failure, args ...string) {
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
	if !b.hasFolder(folder) {
		fail(w, r, failGitFolder, nil)
		return false
	}
	return true
}

// hasFolder reports whether a path is one of the folders of the workspace. A
// request names the folder it is about, and may not name any other.
func (b *Board) hasFolder(path string) bool {
	return slices.Contains(b.Folders(), path)
}
