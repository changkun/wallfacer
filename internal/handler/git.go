// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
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

// workspaceMutationBlockingTask is a lightweight task summary included in
// 409 Conflict responses when a git mutation (push, checkout, sync) is
// blocked by active tasks that hold worktrees in the affected workspace.
type workspaceMutationBlockingTask struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// workspaceMutationConflictResponse is the 409 Conflict response body
// returned when a workspace git operation is refused due to blocking tasks.
type workspaceMutationConflictResponse struct {
	Error         string                          `json:"error"`
	Workspace     string                          `json:"workspace"`
	BlockingTasks []workspaceMutationBlockingTask `json:"blocking_tasks"`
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
func workspaceMutationBlockingTasks(ctx context.Context, s *store.Store, workspace string) ([]workspaceMutationBlockingTask, error) {
	var blocking []workspaceMutationBlockingTask
	for _, status := range workspaceMutationGuardStatuses() {
		tasks, err := s.ListTasksByStatus(ctx, status)
		if err != nil {
			return nil, err
		}
		for _, task := range tasks {
			if !taskBlocksWorkspaceMutation(task, workspace) {
				continue
			}
			blocking = append(blocking, workspaceMutationBlockingTask{
				ID:     task.ID.String(),
				Title:  task.Title,
				Status: string(task.Status),
			})
		}
	}
	return blocking, nil
}

// refuseWorkspaceMutationIfBlocked checks for blocking tasks and writes a
// 409 Conflict response if any exist. Returns true when the mutation was
// refused and the caller should abort; false when it is safe to proceed.
func (h *Handler) refuseWorkspaceMutationIfBlocked(w http.ResponseWriter, r *http.Request, workspace, action string) bool {
	s, ok := h.currentStore()
	if !ok || s == nil {
		httpjson.Write(w, http.StatusServiceUnavailable, map[string]string{"error": "no workspaces configured"})
		return true
	}
	blocking, err := workspaceMutationBlockingTasks(r.Context(), s, workspace)
	if err != nil {
		httpjson.Write(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return true
	}
	if len(blocking) == 0 {
		return false
	}
	httpjson.Write(w, http.StatusConflict, workspaceMutationConflictResponse{
		Error:         fmt.Sprintf("cannot %s workspace while tasks still depend on its local git state", action),
		Workspace:     workspace,
		BlockingTasks: blocking,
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

// requireGitRepo checks that workspace is a git repository and writes a
// 400 error if it is not. Returns true when the caller should proceed.
func requireGitRepo(w http.ResponseWriter, workspace string) bool {
	if !gitutil.IsGitRepo(workspace) {
		httpjson.Write(w, http.StatusBadRequest, map[string]string{
			"error": filepath.Base(workspace) + " is not a git repository",
		})
		return false
	}
	return true
}

// GitPush runs `git push` for the requested workspace.
func (h *Handler) GitPush(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[struct {
		Workspace string `json:"workspace"`
	}](w, r)
	if !ok {
		return
	}

	if !h.isAllowedWorkspace(r.Context(), req.Workspace) {
		http.Error(w, "workspace not configured", http.StatusBadRequest)
		return
	}
	if !requireGitRepo(w, req.Workspace) {
		return
	}

	logger.Git.Info("push", "workspace", req.Workspace)
	out, err := cmdexec.Git(req.Workspace, "push").WithContext(r.Context()).Combined()
	if err != nil {
		logger.Git.Error("push failed", "workspace", req.Workspace, "error", err)
		http.Error(w, out, http.StatusInternalServerError)
		return
	}

	httpjson.Write(w, http.StatusOK, map[string]string{"output": out})
}

// GitSyncWorkspace fetches from remote and rebases the current branch onto its upstream.
func (h *Handler) GitSyncWorkspace(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[struct {
		Workspace string `json:"workspace"`
	}](w, r)
	if !ok {
		return
	}

	if !h.isAllowedWorkspace(r.Context(), req.Workspace) {
		http.Error(w, "workspace not configured", http.StatusBadRequest)
		return
	}
	if !requireGitRepo(w, req.Workspace) {
		return
	}
	if h.refuseWorkspaceMutationIfBlocked(w, r, req.Workspace, "sync") {
		return
	}

	logger.Git.Info("sync workspace", "workspace", req.Workspace)

	if out, err := cmdexec.Git(req.Workspace, "fetch").WithContext(r.Context()).Combined(); err != nil {
		logger.Git.Error("fetch failed", "workspace", req.Workspace, "error", err)
		http.Error(w, "fetch failed: "+out, http.StatusInternalServerError)
		return
	}

	out, err := cmdexec.Git(req.Workspace, "rebase", "@{u}").WithContext(r.Context()).Combined()
	if err != nil {
		conflicted := rebaseLeftConflicts(req.Workspace, out)
		if abortErr := cmdexec.Git(req.Workspace, "rebase", "--abort").Run(); abortErr != nil {
			logger.Git.Warn("rebase abort failed", "workspace", req.Workspace, "error", abortErr)
		}
		logger.Git.Error("sync rebase failed", "workspace", req.Workspace, "error", err)
		if conflicted {
			http.Error(w, "rebase conflict: resolve manually in "+req.Workspace, http.StatusConflict)
			return
		}
		http.Error(w, "rebase failed: "+out, http.StatusInternalServerError)
		return
	}

	httpjson.Write(w, http.StatusOK, map[string]string{"output": out})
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

// GitRebaseOnMain fetches the remote default branch and rebases the current branch onto it.
func (h *Handler) GitRebaseOnMain(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[struct {
		Workspace string `json:"workspace"`
	}](w, r)
	if !ok {
		return
	}

	if !h.isAllowedWorkspace(r.Context(), req.Workspace) {
		http.Error(w, "workspace not configured", http.StatusBadRequest)
		return
	}
	if !requireGitRepo(w, req.Workspace) {
		return
	}
	if h.refuseWorkspaceMutationIfBlocked(w, r, req.Workspace, "rebase") {
		return
	}

	mainBranch := gitutil.RemoteDefaultBranch(req.Workspace)
	logger.Git.Info("rebase-on-main", "workspace", req.Workspace, "main", mainBranch)

	// Fetch the remote default branch.
	if out, err := cmdexec.Git(req.Workspace, "fetch", "origin", mainBranch).WithContext(r.Context()).Combined(); err != nil {
		logger.Git.Error("fetch failed", "workspace", req.Workspace, "error", err)
		http.Error(w, "fetch failed: "+out, http.StatusInternalServerError)
		return
	}

	// Rebase onto origin/<main>.
	out, err := cmdexec.Git(req.Workspace, "rebase", "origin/"+mainBranch).WithContext(r.Context()).Combined()
	if err != nil {
		conflicted := rebaseLeftConflicts(req.Workspace, out)
		if abortErr := cmdexec.Git(req.Workspace, "rebase", "--abort").Run(); abortErr != nil {
			logger.Git.Warn("rebase abort failed", "workspace", req.Workspace, "error", abortErr)
		}
		logger.Git.Error("rebase-on-main failed", "workspace", req.Workspace, "error", err)
		if conflicted {
			http.Error(w, "rebase conflict: resolve manually in "+req.Workspace, http.StatusConflict)
			return
		}
		http.Error(w, "rebase failed: "+out, http.StatusInternalServerError)
		return
	}

	httpjson.Write(w, http.StatusOK, map[string]string{"output": out})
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

// TaskDiff returns the git diff for a task's worktrees versus the default branch.
// Responses are cached: terminal tasks (done/cancelled/archived) are cached
// indefinitely; active tasks are cached for constants.DiffCacheTTL (10 s). ETag and
// Cache-Control headers are set so browsers can issue conditional requests.
func (h *Handler) TaskDiff(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w)
	if !ok {
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if len(task.WorktreePaths) == 0 {
		httpjson.Write(w, http.StatusOK, map[string]any{"diff": "", "behind_counts": map[string]int{}})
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
	payload, err := json.Marshal(map[string]any{
		"diff":          combined.String(),
		"behind_counts": behindCounts,
	}, jsonopt.Write)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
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
	ws := r.URL.Query().Get("workspace")
	if ws == "" {
		http.Error(w, "workspace query param required", http.StatusBadRequest)
		return
	}
	if !h.isAllowedWorkspace(r.Context(), ws) {
		http.Error(w, "workspace not configured", http.StatusBadRequest)
		return
	}
	if !requireGitRepo(w, ws) {
		return
	}

	out, err := cmdexec.Git(ws, "branch", "--list", "--format=%(refname:short)").WithContext(r.Context()).Output()
	if err != nil {
		http.Error(w, "failed to list branches", http.StatusInternalServerError)
		return
	}

	var branches []string
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			branches = append(branches, line)
		}
	}

	current := ""
	if curOut, err := cmdexec.Git(ws, "branch", "--show-current").WithContext(r.Context()).Output(); err == nil {
		current = curOut
	}

	httpjson.Write(w, http.StatusOK, map[string]any{
		"branches": branches,
		"current":  current,
	})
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
	req, ok := httpjson.DecodeBody[struct {
		Workspace string `json:"workspace"`
		Branch    string `json:"branch"`
	}](w, r)
	if !ok {
		return
	}

	if !h.isAllowedWorkspace(r.Context(), req.Workspace) {
		http.Error(w, "workspace not configured", http.StatusBadRequest)
		return
	}
	if !requireGitRepo(w, req.Workspace) {
		return
	}

	if !isValidBranchName(req.Branch) {
		http.Error(w, "invalid branch name", http.StatusBadRequest)
		return
	}
	if h.refuseWorkspaceMutationIfBlocked(w, r, req.Workspace, "switch branches for") {
		return
	}

	logger.Git.Info("checkout", "workspace", req.Workspace, "branch", req.Branch)
	out, err := cmdexec.Git(req.Workspace, "checkout", req.Branch).WithContext(r.Context()).Combined()
	if err != nil {
		logger.Git.Error("checkout failed", "workspace", req.Workspace, "branch", req.Branch, "error", err)
		http.Error(w, out, http.StatusInternalServerError)
		return
	}

	httpjson.Write(w, http.StatusOK, map[string]string{"branch": req.Branch})
}

// GitCreateBranch creates a new branch in the workspace and checks it out.
func (h *Handler) GitCreateBranch(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[struct {
		Workspace string `json:"workspace"`
		Branch    string `json:"branch"`
	}](w, r)
	if !ok {
		return
	}

	if !h.isAllowedWorkspace(r.Context(), req.Workspace) {
		http.Error(w, "workspace not configured", http.StatusBadRequest)
		return
	}
	if !requireGitRepo(w, req.Workspace) {
		return
	}

	if !isValidBranchName(req.Branch) {
		http.Error(w, "invalid branch name", http.StatusBadRequest)
		return
	}
	if h.refuseWorkspaceMutationIfBlocked(w, r, req.Workspace, "create branches for") {
		return
	}

	logger.Git.Info("create-branch", "workspace", req.Workspace, "branch", req.Branch)
	out, err := cmdexec.Git(req.Workspace, "checkout", "-b", req.Branch).WithContext(r.Context()).Combined()
	if err != nil {
		logger.Git.Error("create-branch failed", "workspace", req.Workspace, "branch", req.Branch, "error", err)
		http.Error(w, out, http.StatusInternalServerError)
		return
	}

	httpjson.Write(w, http.StatusOK, map[string]string{"branch": req.Branch})
}

// OpenFolder opens a workspace directory in the OS file manager (Finder on macOS, xdg-open on Linux).
func (h *Handler) OpenFolder(w http.ResponseWriter, r *http.Request) {
	req, ok := httpjson.DecodeBody[struct {
		Path string `json:"path"`
	}](w, r)
	if !ok {
		return
	}

	if !h.isAllowedWorkspace(r.Context(), req.Path) {
		http.Error(w, "workspace not configured", http.StatusBadRequest)
		return
	}

	var cmd *cmdexec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = cmdexec.New("open", req.Path).WithContext(r.Context())
	case "windows":
		cmd = cmdexec.New("explorer", req.Path).WithContext(r.Context())
	default:
		cmd = cmdexec.New("xdg-open", req.Path).WithContext(r.Context())
	}

	if err := cmd.Run(); err != nil {
		http.Error(w, "failed to open folder: "+err.Error(), http.StatusInternalServerError)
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
