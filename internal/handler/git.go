// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"
	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/sse"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failGitFolder = newFailure(http.StatusBadRequest, "git_folder_not_in_workspace",
		"This folder does not belong to the open workspace.")
	failGitNoRepository = newFailure(http.StatusBadRequest, "git_no_repository",
		"This folder is not a git repository.")
	failGitBranchName = newFailure(http.StatusBadRequest, "git_branch_name_invalid",
		"This is not a valid branch name. Leave out spaces, two dots in a row and a dash at the start.")
	failGitUnfinished = newFailure(http.StatusConflict, "git_operation_in_progress",
		"A rebase, merge, cherry-pick or revert is not finished in this folder. Finish or abort it first.")
	failGitTasksDepend = newFailure(http.StatusConflict, "git_tasks_depend",
		"Tasks still work on this repository. Finish or cancel them first.")
	failGitConflict = newFailure(http.StatusConflict, "git_rebase_conflict",
		"The local commits conflict with the remote ones, so nothing was changed. Rebase by hand to resolve the conflict.")
	failGitRebase = newFailure(http.StatusInternalServerError, "git_rebase_failed",
		"Git could not rebase the branch, so nothing was changed. The answer of git says why.")
	failGitFetch = newFailure(http.StatusInternalServerError, "git_fetch_failed",
		"Git could not fetch from the remote repository. Check the connection and the access to it.")
	failGitPush = newFailure(http.StatusInternalServerError, "git_push_failed",
		"Git could not push the branch. The answer of git says why.")
	failGitListBranches = newFailure(http.StatusInternalServerError, "git_branches_failed",
		"Git could not list the branches of this repository.")
	failGitCheckout = newFailure(http.StatusConflict, "git_checkout_failed",
		"Git did not switch the branch. The answer of git says why.")
	failGitCreateBranch = newFailure(http.StatusConflict, "git_create_branch_failed",
		"Git did not create the branch. The answer of git says why.")
	failGitOpenFolder = newFailure(http.StatusInternalServerError, "git_open_folder_failed",
		"The folder could not be opened on the machine Wallfacer runs on.")
)

// gitReport is what git printed about an operation that went through.
//
//ts:export GitOutput
type gitReport struct {
	Output string `json:"output"`
}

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

// gitBlockingTask is a task that keeps a git operation on a workspace folder
// from running, as listed in the details of the failure git_tasks_depend.
//
//ts:export GitBlockingTask
type gitBlockingTask struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// collectWorkspaceStatuses fetches git status for all workspaces concurrently,
// capping parallelism at 4 to avoid overwhelming the system with git subprocesses.
func collectWorkspaceStatuses(workspaces []string) []gitutil.WorkspaceGitStatus {
	results := make([]gitutil.WorkspaceGitStatus, len(workspaces))
	var g errgroup.Group
	g.SetLimit(4) // at most 4 git processes, and at most 4 goroutines
	for i, ws := range workspaces {
		g.Go(func() error {
			results[i] = gitutil.WorkspaceStatus(ws)
			return nil
		})
	}
	_ = g.Wait() // every task returns nil
	return results
}

// workspaceMutationGuardStatuses returns the task statuses that may block
// workspace-level git mutations because the task holds worktrees.
func workspaceMutationGuardStatuses() []store.TaskStatus {
	return []store.TaskStatus{
		store.TaskStatusInProgress,
		store.TaskStatusWaiting,
		store.TaskStatusCommitting,
		store.TaskStatusFailed,
	}
}

// taskBlocksWorkspaceMutation reports whether the given task holds a live
// worktree in the specified workspace that would conflict with a git mutation.
// Failed tasks only block if their worktree directory still exists on disk.
func taskBlocksWorkspaceMutation(task store.Task, workspace string) bool {
	worktreePath, ok := task.WorktreePaths[workspace]
	if !ok || worktreePath == "" {
		return false
	}
	if task.Status != store.TaskStatusFailed {
		return true
	}
	if _, err := os.Stat(worktreePath); err != nil {
		return false
	}
	return true
}

// workspaceMutationBlockingTasks returns all tasks that would block a git
// mutation on the given workspace, checking tasks in all guard statuses.
func workspaceMutationBlockingTasks(ctx context.Context, s *store.Store, workspace string) ([]gitBlockingTask, error) {
	var blocking []gitBlockingTask
	for _, status := range workspaceMutationGuardStatuses() {
		tasks, err := s.ListTasksByStatus(ctx, status)
		if err != nil {
			return nil, err
		}
		for _, task := range tasks {
			if !taskBlocksWorkspaceMutation(task, workspace) {
				continue
			}
			blocking = append(blocking, gitBlockingTask{
				ID:     task.ID.String(),
				Title:  task.Title,
				Status: string(task.Status),
			})
		}
	}
	return blocking, nil
}

// refuseIfTasksDepend answers the request when tasks still need the folder's
// git state as it is, and reports whether it did.
func (h *Handler) refuseIfTasksDepend(w http.ResponseWriter, r *http.Request, folder string) bool {
	s, ok := h.requireStore(w, r)
	if !ok {
		return true
	}
	blocking, err := workspaceMutationBlockingTasks(r.Context(), s, folder)
	if err != nil {
		fail(w, r, failInternal, err)
		return true
	}
	if len(blocking) == 0 {
		return false
	}
	failWith(w, r, failGitTasksDepend, nil, map[string]any{
		"workspace":      folder,
		"blocking_tasks": blocking,
	})
	return true
}

// GitStatus returns git status for every workspace visible to the caller.
func (h *Handler) GitStatus(w http.ResponseWriter, r *http.Request) {
	httpjson.Write(w, http.StatusOK, collectWorkspaceStatuses(h.visibleWorkspaces(r.Context())))
}

// GitStatusStream streams git status for all workspaces as SSE (5-second poll).
func (h *Handler) GitStatusStream(w http.ResponseWriter, r *http.Request) {
	stream := sse.NewWriter(w)
	if stream == nil {
		return
	}

	collect := func(ctx context.Context) []gitutil.WorkspaceGitStatus {
		return collectWorkspaceStatuses(h.visibleWorkspaces(ctx))
	}

	send := func(statuses []gitutil.WorkspaceGitStatus) bool {
		data, err := json.Marshal(statuses, jsonopt.Write)
		if err != nil {
			return false
		}
		// Default (unnamed) "message" event — the frontend listens on
		// EventSource.onmessage for git status updates.
		if err := stream.Message(data); err != nil {
			return false
		}
		return true
	}

	current := collect(r.Context())
	if !send(current) {
		return
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			next := collect(r.Context())
			nextData, nextErr := json.Marshal(next, jsonopt.Write)
			curData, curErr := json.Marshal(current, jsonopt.Write)
			if nextErr != nil || curErr != nil {
				logger.Git.Warn("git status marshal error", "next_err", nextErr, "cur_err", curErr)
				if !send(next) {
					return
				}
				current = next
				continue
			}
			if string(nextData) != string(curData) {
				if !send(next) {
					return
				}
				current = next
			}
		}
	}
}

// requireGitFolder checks that a request may run git in a folder, and answers
// it when it may not.
func (h *Handler) requireGitFolder(w http.ResponseWriter, r *http.Request, folder string) bool {
	if !h.isAllowedWorkspace(r.Context(), folder) {
		fail(w, r, failGitFolder, nil)
		return false
	}
	if !gitutil.IsGitRepo(folder) {
		fail(w, r, failGitNoRepository, nil)
		return false
	}
	return true
}

// refuseIfUnfinished answers the request when a git operation waits in the
// folder for the user to finish it, and reports whether it did.
func refuseIfUnfinished(w http.ResponseWriter, r *http.Request, folder string) bool {
	unfinished, err := unfinishedGitOperation(r.Context(), folder)
	if err != nil {
		fail(w, r, failInternal, err)
		return true
	}
	if unfinished {
		fail(w, r, failGitUnfinished, nil)
	}
	return unfinished
}

// unfinishedGitOperation reports whether a rebase, merge, cherry-pick or revert
// has stopped in a repository or worktree and waits to be continued.
func unfinishedGitOperation(ctx context.Context, folder string) (bool, error) {
	out, err := cmdexec.Git(folder, "rev-parse",
		"--git-path", "rebase-merge", "--git-path", "rebase-apply").WithContext(ctx).Output()
	if err != nil {
		return false, fmt.Errorf("locate the rebase state of %s: %w", folder, err)
	}
	for dir := range strings.Lines(out) {
		dir = strings.TrimSpace(dir)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(folder, dir)
		}
		if _, err := os.Stat(dir); err == nil {
			return true, nil
		}
	}
	for _, ref := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		if cmdexec.Git(folder, "rev-parse", "-q", "--verify", ref).WithContext(ctx).Run() == nil {
			return true, nil
		}
	}
	return false, nil
}

// failGit answers a request with f and with what git printed.
func failGit(w http.ResponseWriter, r *http.Request, f failure, err error, output string) {
	failWith(w, r, f, err, map[string]any{"output": strings.TrimSpace(output)})
}

// GitPush runs `git push` for the requested workspace.
func (h *Handler) GitPush(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
	}](w, r)
	if !ok || !h.requireGitFolder(w, r, req.Workspace) {
		return
	}

	logger.Git.Info("push", "workspace", req.Workspace)
	out, err := cmdexec.Git(req.Workspace, "push").WithContext(r.Context()).Combined()
	if err != nil {
		failGit(w, r, failGitPush, err, out)
		return
	}
	httpjson.Write(w, http.StatusOK, gitReport{out})
}

// GitSyncWorkspace fetches from remote and rebases the current branch onto its upstream.
func (h *Handler) GitSyncWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
	}](w, r)
	if !ok || !h.requireGitFolder(w, r, req.Workspace) {
		return
	}
	h.rebaseFolder(w, r, req.Workspace, "@{u}")
}

// GitRebaseOnMain fetches the remote default branch and rebases the current branch onto it.
func (h *Handler) GitRebaseOnMain(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
	}](w, r)
	if !ok || !h.requireGitFolder(w, r, req.Workspace) {
		return
	}
	mainBranch := gitutil.RemoteDefaultBranch(req.Workspace)
	h.rebaseFolder(w, r, req.Workspace, "origin/"+mainBranch, "origin", mainBranch)
}

// rebaseFolder fetches what fetchArgs name, rebases the folder's branch onto
// upstream, and answers the request. A rebase that fails is undone.
func (h *Handler) rebaseFolder(w http.ResponseWriter, r *http.Request, folder, upstream string, fetchArgs ...string) {
	if refuseIfUnfinished(w, r, folder) || h.refuseIfTasksDepend(w, r, folder) {
		return
	}
	logger.Git.Info("rebase workspace", "workspace", folder, "upstream", upstream)

	fetch := append([]string{"fetch"}, fetchArgs...)
	if out, err := cmdexec.Git(folder, fetch...).WithContext(r.Context()).Combined(); err != nil {
		failGit(w, r, failGitFetch, err, out)
		return
	}
	out, err := cmdexec.Git(folder, "rebase", upstream).WithContext(r.Context()).Combined()
	if err != nil {
		f := failGitRebase
		if rebaseLeftConflicts(folder, out) {
			f = failGitConflict
		}
		undoRebase(folder)
		failGit(w, r, f, err, out)
		return
	}
	httpjson.Write(w, http.StatusOK, gitReport{out})
}

// undoRebase aborts a rebase that this server has started in the folder. It
// outlives the request that started it: a client that goes away must not leave
// the folder in the middle of a rebase.
func undoRebase(folder string) {
	unfinished, err := unfinishedGitOperation(context.Background(), folder)
	if err == nil && !unfinished {
		return // git refused before it began
	}
	if err := cmdexec.Git(folder, "rebase", "--abort").Run(); err != nil {
		logger.Git.Error("rebase abort failed", "workspace", folder, "error", err)
	}
}

// rebaseLeftConflicts reports whether a failed rebase stopped on a merge
// conflict, as opposed to failing for any other reason (dirty worktree,
// untracked files in the way, bad ref). It must be called before
// `rebase --abort`, which clears the unmerged index entries it inspects.
//
// The index is authoritative; git's output text is only a fallback for the case
// where the status read itself fails.
func rebaseLeftConflicts(workspace, out string) bool {
	hasConflicts, err := gitutil.HasConflicts(workspace)
	if err != nil {
		logger.Git.Warn("conflict status check failed", "workspace", workspace, "error", err)
		return gitutil.IsConflictOutput(out)
	}
	return hasConflicts
}

// diffWithUntracked computes a git diff against baseRef and appends diffs for
// untracked files. The optional excludes are passed as pathspec negations to
// both git-diff and ls-files (e.g. ":!AGENTS.md"). Output is newline-separated
// so each file's "diff --git" header starts on its own line.
func diffWithUntracked(ctx context.Context, worktreePath, baseRef string, excludes ...string) string {
	args := append([]string{"diff", baseRef, "--", "."}, excludes...)
	out, _ := cmdexec.Git(worktreePath, args...).WithContext(ctx).Output()

	lsArgs := append([]string{"ls-files", "--others", "--exclude-standard", "--", "."}, excludes...)
	untrackedRaw, err := cmdexec.Git(worktreePath, lsArgs...).WithContext(ctx).Output()
	if err == nil {
		for file := range strings.SplitSeq(untrackedRaw, "\n") {
			if file == "" {
				continue
			}
			fd, _ := cmdexec.Git(worktreePath,
				"diff", "--no-index", "/dev/null", file).WithContext(ctx).Output()
			if fd != "" {
				if out != "" {
					out += "\n"
				}
				out += fd
			}
		}
	}
	return out
}

// diffFromStoredRefs reconstructs a diff from stored commit hashes or branch
// names when the worktree directory no longer exists (cleaned up after done/cancel).
// Priority: base..commit hash > git show commit > merge-base..branch > default..branch.
func diffFromStoredRefs(ctx context.Context, repoPath string, task *store.Task) string {
	commitHash := task.CommitHashes[repoPath]
	if commitHash != "" {
		if baseHash := task.BaseCommitHashes[repoPath]; baseHash != "" {
			out, gitErr := cmdexec.Git(repoPath, "diff", baseHash, commitHash).WithContext(ctx).Output()
			if gitErr != nil {
				logger.Git.Debug("git diff base..commit failed", "repo", repoPath, "error", gitErr)
			}
			return out
		}
		out, gitErr := cmdexec.Git(repoPath, "show", commitHash).WithContext(ctx).Output()
		if gitErr != nil {
			logger.Git.Debug("git show commit failed", "repo", repoPath, "error", gitErr)
		}
		return out
	}
	if task.BranchName == "" {
		return ""
	}
	defBranch, err := gitutil.DefaultBranch(repoPath)
	if err != nil {
		return ""
	}
	// Use merge-base so we only see changes introduced on the task
	// branch, not the inverse of commits that advanced main.
	if base, mbErr := gitutil.MergeBase(repoPath, defBranch, task.BranchName); mbErr == nil {
		out, gitErr := cmdexec.Git(repoPath, "diff", base, task.BranchName).WithContext(ctx).Output()
		if gitErr != nil {
			logger.Git.Debug("git diff merge-base..branch failed", "repo", repoPath, "error", gitErr)
		}
		return out
	}
	out, gitErr := cmdexec.Git(repoPath, "diff", defBranch+".."+task.BranchName).WithContext(ctx).Output()
	if gitErr != nil {
		logger.Git.Debug("git diff default..branch failed", "repo", repoPath, "error", gitErr)
	}
	return out
}

// appendWorkspaceDiff appends a diff section to the combined builder, prepending
// a workspace separator line when there are multiple workspaces.
func appendWorkspaceDiff(combined *strings.Builder, multiWS bool, repoPath, diff string) {
	if diff == "" {
		return
	}
	if multiWS {
		fmt.Fprintf(combined, "=== %s ===\n", filepath.Base(repoPath))
	}
	combined.WriteString(diff)
}

// taskDiff is what a task changed, as one patch over all its repositories.
//
//ts:export TaskDiff
type taskDiff struct {
	Diff string `json:"diff"`
	// BehindCounts is the number of commits each repository's task branch is
	// behind the default branch, by the name of the folder. Those up to date are
	// left out.
	BehindCounts map[string]int `json:"behind_counts"`
}

// TaskDiff returns the git diff for a task's worktrees versus the default branch.
// Responses are cached: terminal tasks (done/cancelled/archived) are cached
// indefinitely; active tasks are cached for constants.DiffCacheTTL (10 s). ETag and
// Cache-Control headers are set so browsers can issue conditional requests.
func (h *Handler) TaskDiff(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, err)
		return
	}
	if len(task.WorktreePaths) == 0 {
		httpjson.Write(w, http.StatusOK, taskDiff{BehindCounts: map[string]int{}})
		return
	}

	// Serve from cache when available.
	if entry, ok := h.diffCache.get(id); ok {
		cacheControl := "no-cache"
		if entry.immutable {
			cacheControl = "immutable"
		}
		w.Header().Set("ETag", `"`+entry.etag+`"`)
		w.Header().Set("Cache-Control", cacheControl)
		if r.Header.Get("If-None-Match") == `"`+entry.etag+`"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(entry.payload); err != nil {
			logger.Handler.Debug("diff response write failed", "task", id, "error", err)
		}
		return
	}

	multiWS := len(task.WorktreePaths) > 1
	var combined strings.Builder
	behindCounts := make(map[string]int)

	for repoPath, worktreePath := range task.WorktreePaths {
		if !gitutil.IsGitRepo(repoPath) {
			// Non-git workspace: try live snapshot first, then stored diff.
			if _, statErr := os.Stat(worktreePath); statErr == nil && gitutil.IsGitRepo(worktreePath) {
				// Active task: compute diff from snapshot (initial commit → HEAD).
				out := diffWithUntracked(r.Context(), worktreePath, "HEAD~1")
				appendWorkspaceDiff(&combined, multiWS, repoPath, out)
			} else if task.SnapshotDiffs[repoPath] != "" {
				// Terminal task: use stored diff captured at commit time.
				appendWorkspaceDiff(&combined, multiWS, repoPath, task.SnapshotDiffs[repoPath])
			}
			continue
		}
		// If the worktree directory no longer exists (cleaned up after done/cancel),
		// fall back to stored commit hashes or branch names to reconstruct the diff.
		// Priority: base..commit hash > git show commit > merge-base..branch > default..branch.
		if _, statErr := os.Stat(worktreePath); statErr != nil {
			out := diffFromStoredRefs(r.Context(), repoPath, task)
			appendWorkspaceDiff(&combined, multiWS, repoPath, out)
			continue
		}

		defBranch, err := gitutil.DefaultBranch(repoPath)
		if err != nil {
			continue
		}
		// Use merge-base to diff only this task's changes since it diverged,
		// ignoring any commits that advanced the default branch from other tasks.
		// Fall back to diffing against the default branch tip if merge-base fails.
		base, err := gitutil.MergeBase(worktreePath, "HEAD", defBranch)
		if err != nil {
			base = defBranch
		}
		// Exclude instructions files (CLAUDE.md / AGENTS.md) from the diff.
		// Podman leaves empty mount-point files in the worktree when a file
		// is bind-mounted into a directory that is itself a bind mount; these
		// are not real changes and should not appear in task diffs.
		out := diffWithUntracked(r.Context(), worktreePath, base,
			":!"+prompts.ClaudeInstructionsFilename, ":!"+prompts.CodexInstructionsFilename)
		appendWorkspaceDiff(&combined, multiWS, repoPath, out)
		if n, err := gitutil.CommitsBehind(repoPath, worktreePath); err == nil && n > 0 {
			behindCounts[filepath.Base(repoPath)] = n
		}
	}

	// Serialize, cache, and write the response.
	payload, err := json.Marshal(taskDiff{Diff: combined.String(), BehindCounts: behindCounts}, jsonopt.Write)
	if err != nil {
		fail(w, r, failInternal, err)
		return
	}

	etag := diffETag(payload)
	immutable := (task.Status == store.TaskStatusDone || task.Status == store.TaskStatusCancelled) || task.Archived
	// Don't cache diff results for in_progress tasks: their worktrees are
	// actively being modified (sync, execution) so the computed diff/behind
	// counts are ephemeral and would become stale when the operation finishes.
	if task.Status != store.TaskStatusInProgress {
		entry := diffCacheEntry{
			payload:   payload,
			etag:      etag,
			immutable: immutable,
		}
		h.diffCache.set(id, entry)
	}

	// Terminal tasks are immutable — browsers can cache forever. Active
	// tasks use no-cache so the browser always revalidates via ETag; the
	// server's in-memory diffCache handles repeat-request efficiency.
	// Using max-age for active tasks would let the browser serve stale
	// behind_counts after sync completes.
	cacheControl := "no-cache"
	if immutable {
		cacheControl = "immutable"
	}
	w.Header().Set("ETag", `"`+etag+`"`)
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(payload); err != nil {
		logger.Handler.Debug("diff response write failed", "task", id, "error", err)
	}
}

// GitBranches returns the list of local branches for a workspace.
func (h *Handler) GitBranches(w http.ResponseWriter, r *http.Request) {
	folder := r.URL.Query().Get("workspace")
	if !h.requireGitFolder(w, r, folder) {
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
	httpjson.Write(w, http.StatusOK, resp)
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
func (h *Handler) GitCheckout(w http.ResponseWriter, r *http.Request) {
	h.switchBranch(w, r, failGitCheckout, "checkout")
}

// GitCreateBranch creates a new branch in the workspace and checks it out.
func (h *Handler) GitCreateBranch(w http.ResponseWriter, r *http.Request) {
	h.switchBranch(w, r, failGitCreateBranch, "checkout", "-b")
}

// switchBranch runs a git command that ends on the requested branch, and
// answers with f when git refuses.
func (h *Handler) switchBranch(w http.ResponseWriter, r *http.Request, f failure, args ...string) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
		Branch    string `json:"branch"`
	}](w, r)
	if !ok || !h.requireGitFolder(w, r, req.Workspace) {
		return
	}
	if !isValidBranchName(req.Branch) {
		fail(w, r, failGitBranchName, nil)
		return
	}
	if refuseIfUnfinished(w, r, req.Workspace) || h.refuseIfTasksDepend(w, r, req.Workspace) {
		return
	}
	args = append(args, req.Branch)
	logger.Git.Info("switch branch", "workspace", req.Workspace, "args", args)
	out, err := cmdexec.Git(req.Workspace, args...).WithContext(r.Context()).Combined()
	if err != nil {
		failGit(w, r, f, err, out)
		return
	}
	httpjson.Write(w, http.StatusOK, gitBranch{req.Branch})
}

// OpenFolder opens a workspace directory in the OS file manager (Finder on macOS, xdg-open on Linux).
func (h *Handler) OpenFolder(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeBody[struct {
		Workspace string `json:"workspace"`
		Path      string `json:"path"` // the older name of workspace
	}](w, r)
	if !ok {
		return
	}
	folder := cmp.Or(req.Workspace, req.Path)
	if !h.isAllowedWorkspace(r.Context(), folder) {
		fail(w, r, failGitFolder, nil)
		return
	}

	var cmd *cmdexec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = cmdexec.New("open", folder).WithContext(r.Context())
	case "windows":
		cmd = cmdexec.New("explorer", folder).WithContext(r.Context())
	default:
		cmd = cmdexec.New("xdg-open", folder).WithContext(r.Context())
	}

	if err := cmd.Run(); err != nil {
		fail(w, r, failGitOpenFolder, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]string{"status": "ok"})
}

// isAllowedWorkspace checks that the workspace path is one the server was
// started with AND is visible to the request's principal. The visibility
// check keeps an org-scoped workspace from being read or mutated through a
// session that config.go reports as having "no workspace".
func (h *Handler) isAllowedWorkspace(ctx context.Context, ws string) bool {
	return slices.Contains(h.visibleWorkspaces(ctx), ws)
}
