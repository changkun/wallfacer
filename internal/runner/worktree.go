// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// errWorkLost is a recorded worktree whose folder is gone together with what
// it could be rebuilt from.
var errWorkLost = errors.New("the work of the task is gone")

// setupWorktrees creates the worktrees of a task that has none yet, one for
// each workspace, and returns them with the task's branch.
func (r *Runner) setupWorktrees(taskID uuid.UUID) (map[string]string, string, error) {
	return r.ensureTaskWorktrees(taskID, nil, "", true)
}

// EnsureTaskWorktrees makes the recorded worktrees of a task usable again. One
// that is in order stays as it is, one that lost its link to the repository is
// linked again with its files in place, and one whose folder is gone is
// checked out from the task's branch. When the branch is gone too, the work
// is lost, and that is an error rather than a fresh worktree.
func (r *Runner) EnsureTaskWorktrees(taskID uuid.UUID, existing map[string]string, branchName string) (map[string]string, string, error) {
	return r.ensureTaskWorktrees(taskID, existing, branchName, len(existing) == 0)
}

// ensureTaskWorktrees sets up or repairs the worktrees in existing, or one for
// each workspace when existing is empty. startOver allows a worktree whose
// folder and branch are both gone to begin again at the head of its
// repository, which is right for a task that runs from its first turn.
//
// When a workspace fails, the worktrees this call created are removed again
// and all others stay.
func (r *Runner) ensureTaskWorktrees(taskID uuid.UUID, existing map[string]string, branchName string, startOver bool) (map[string]string, string, error) {
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()

	if branchName == "" {
		branchName = "task/" + taskID.String()[:8]
	}
	planned := existing
	if len(planned) == 0 {
		planned = r.planWorktrees(taskID, r.homeOf(taskID).folders)
	}

	var created []func()
	for _, ws := range slices.Sorted(maps.Keys(planned)) {
		undo, err := ensureWorktree(ws, planned[ws], branchName, startOver)
		if err != nil {
			for _, undo := range created {
				undo()
			}
			return nil, "", err
		}
		if undo != nil {
			created = append(created, undo)
		}
	}
	return maps.Clone(planned), branchName, nil
}

// planWorktrees names a folder for the worktree of each workspace. Workspaces
// that share their last name are told apart by a number.
func (r *Runner) planWorktrees(taskID uuid.UUID, workspaces []string) map[string]string {
	planned := make(map[string]string, len(workspaces))
	taken := map[string]bool{}
	for _, ws := range workspaces {
		if _, again := planned[ws]; again {
			continue
		}
		name := filepath.Base(ws)
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s-%d", filepath.Base(ws), n)
		}
		taken[name] = true
		planned[ws] = filepath.Join(r.worktreesDir, taskID.String(), name)
	}
	return planned
}

// ensureWorktree makes worktree a usable checkout of the task's branch in ws.
// undo is set when it had to be created, and removes it.
func ensureWorktree(ws, worktree, branch string, startOver bool) (undo func(), err error) {
	if _, statErr := os.Stat(worktree); statErr == nil {
		if isWorktreeRoot(worktree) {
			return nil, nil
		}
		logger.Runner.Warn("worktree lost its link to the repository, linking it again", "workspace", ws, "path", worktree)
		return nil, relinkWorktree(ws, worktree, branch)
	} else if !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("the worktree of %s cannot be read: %w", ws, statErr)
	}

	repo := gitutil.IsGitRepo(ws) && gitutil.HasCommits(ws)
	hadBranch := repo && cmdexec.Git(ws, "rev-parse", "--verify", "-q", "refs/heads/"+branch).Run() == nil
	switch {
	case startOver || hadBranch:
	case repo:
		return nil, fmt.Errorf("%w: %s has neither the worktree nor the branch %s", errWorkLost, ws, branch)
	default:
		return nil, fmt.Errorf("%w: the copy of %s is not at %s", errWorkLost, ws, worktree)
	}
	if err := createWorktree(ws, worktree, branch, repo); err != nil {
		return nil, err
	}
	return func() {
		if repo {
			if out, err := cmdexec.Git(ws, "worktree", "remove", "--force", worktree).Combined(); err != nil {
				logger.Runner.Warn("remove worktree after a failed set-up", "repo", ws, "error", err, "output", out)
			}
			if !hadBranch {
				if out, err := cmdexec.Git(ws, "branch", "-D", branch).Combined(); err != nil {
					logger.Runner.Warn("remove branch after a failed set-up", "repo", ws, "error", err, "output", out)
				}
			}
		}
		if err := os.RemoveAll(worktree); err != nil {
			logger.Runner.Warn("remove worktree folder after a failed set-up", "path", worktree, "error", err)
		}
		// Only an empty folder of the task goes with it.
		_ = os.Remove(filepath.Dir(worktree))
	}, nil
}

// createWorktree checks branch out at worktree, or copies ws there when it is
// no repository or has no commit to branch from.
func createWorktree(ws, worktree, branch string, repo bool) error {
	if err := os.MkdirAll(filepath.Dir(worktree), 0755); err != nil {
		return fmt.Errorf("mkdir worktree parent: %w", err)
	}
	if !repo {
		if err := setupNonGitSnapshot(ws, worktree); err != nil {
			return fmt.Errorf("snapshot for %s: %w", ws, err)
		}
		return nil
	}
	if err := gitutil.CreateWorktree(ws, worktree, branch); err != nil {
		return fmt.Errorf("createWorktree for %s: %w", ws, err)
	}
	return nil
}

// relinkWorktree turns a folder that lost its git link back into a checkout of
// branch without touching the files in it, so that what nobody committed shows
// up as changes. When the repository no longer knows the worktree either, a
// second one is made beside it and hands over its link.
func relinkWorktree(ws, worktree, branch string) error {
	failed := func(err error) error {
		return fmt.Errorf("the worktree of %s lost its link to the repository; its files are in %s: %w", ws, worktree, err)
	}
	repo := gitutil.IsGitRepo(ws) && gitutil.HasCommits(ws)
	if repo {
		// The exit code also covers other worktrees of the repository.
		_ = cmdexec.Git(ws, "worktree", "repair", worktree).Run()
		if isWorktreeRoot(worktree) {
			return nil
		}
	}

	donor, err := os.MkdirTemp(filepath.Dir(worktree), ".relink-")
	if err != nil {
		return failed(err)
	}
	defer func() { _ = os.RemoveAll(donor) }() // it holds a second copy at most
	if repo {
		out, err := cmdexec.Git(ws, "worktree", "add", "--force", "--no-checkout", donor, branch).Combined()
		if err != nil {
			return failed(gitFailure("git worktree add", ws, err, out))
		}
	} else if err := setupNonGitSnapshot(ws, donor); err != nil {
		return failed(err)
	}

	link := filepath.Join(worktree, ".git")
	if info, err := os.Lstat(link); err == nil && !info.IsDir() {
		if err := os.Remove(link); err != nil {
			return failed(err)
		}
	}
	if err := os.Rename(filepath.Join(donor, ".git"), link); err != nil {
		return failed(err)
	}
	if repo {
		if out, err := cmdexec.Git(ws, "worktree", "repair", worktree).Combined(); err != nil {
			return failed(gitFailure("git worktree repair", ws, err, out))
		}
	}
	// The index is that of an empty checkout; this fills it from the branch.
	if out, err := cmdexec.Git(worktree, "reset", "-q").Combined(); err != nil {
		return failed(gitFailure("git reset", ws, err, out))
	}
	return nil
}

// CleanupWorktrees is the exported variant of cleanupWorktrees for handler use.
func (r *Runner) CleanupWorktrees(taskID uuid.UUID, worktreePaths map[string]string, branchName string) {
	// Stop the per-task worker container before removing worktrees.
	// This is the final cleanup point — title/oversight/commit are done by now.
	r.StopTaskWorker(taskID)
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()
	r.cleanupWorktrees(taskID, worktreePaths, branchName)
}

// cleanupWorktrees removes all worktrees/snapshots for a task and the task's
// directory. Must be called with r.worktreeMu held (use CleanupWorktrees for
// the public API). Safe to call multiple times — errors are logged as warnings.
func (r *Runner) cleanupWorktrees(taskID uuid.UUID, worktreePaths map[string]string, branchName string) {
	bgCtx := r.shutdownCtx
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanStart, store.SpanData{Phase: "worktree_cleanup", Label: "worktree_cleanup"})

	for repoPath, wt := range worktreePaths {
		if !gitutil.IsGitRepo(repoPath) || !gitutil.HasCommits(repoPath) {
			// Non-git snapshots and empty-repo snapshots are cleaned by
			// os.RemoveAll below — they were never real git worktrees.
			continue
		}
		if err := gitutil.RemoveWorktree(repoPath, wt, branchName); err != nil {
			logger.Runner.Warn("remove worktree", "task", taskID, "repo", repoPath, "error", err)
		}
	}
	taskWorktreeDir := filepath.Join(r.worktreesDir, taskID.String())
	killWorktreeProcesses(taskWorktreeDir)
	if err := os.RemoveAll(taskWorktreeDir); err != nil && !os.IsNotExist(err) {
		logger.Runner.Warn("remove worktree dir", "task", taskID, "error", err)
	}
	_ = r.taskStore(taskID).InsertEvent(bgCtx, taskID, store.EventTypeSpanEnd, store.SpanData{Phase: "worktree_cleanup", Label: "worktree_cleanup"})

}

// PruneUnknownWorktrees scans worktreesDir for directories whose task is in a
// terminal state (archived or deleted) and removes them. Directories whose
// task UUID is not found in the current store are left alone — they may belong
// to a different workspace scope and must not be destroyed.
func (r *Runner) PruneUnknownWorktrees() {
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()

	entries, err := os.ReadDir(r.worktreesDir)
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Runner.Warn("read worktrees dir", "error", err)
		}
		return
	}

	s := r.shown().store
	if s == nil {
		return
	}

	ctx := r.shutdownCtx

	// Build a map of task IDs to their pruning eligibility.
	// Only tasks that are archived or deleted (tombstoned) should have
	// their worktrees removed. Tasks not in the store are left alone
	// because they may belong to a different workspace scope.
	pruneIDs := map[string]bool{}
	tasks, _ := s.ListTasks(ctx, true)
	for _, t := range tasks {
		if t.Archived ||
			t.Status == store.TaskStatusDone ||
			t.Status == store.TaskStatusCancelled {
			pruneIDs[t.ID.String()] = true
		}
	}
	// Also include soft-deleted (tombstoned) tasks.
	deleted, _ := s.ListDeletedTasks(ctx)
	for _, t := range deleted {
		pruneIDs[t.ID.String()] = true
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !pruneIDs[entry.Name()] {
			continue
		}
		orphanDir := filepath.Join(r.worktreesDir, entry.Name())
		logger.Runner.Warn("pruning orphaned worktree dir", "dir", orphanDir)
		_ = os.RemoveAll(orphanDir)
	}

	// NOTE: do NOT run `git worktree prune` here. Pruning removes
	// .git/worktrees/<name>/ entries whose linked directories were just
	// deleted above (orphan removal). However, an active task's worktree
	// may share the same entry name (e.g. "wallfacer") if the entry was
	// reused after a previous task completed. Pruning that entry breaks
	// the active worktree's .git file (which references the now-deleted
	// .git/worktrees/<name>/), causing the health watcher to detect a
	// broken repo, delete the directory, and recreate the worktree from
	// HEAD — destroying all committed work on the task branch.
	//
	// Stale worktree entries are cleaned up by the periodic GC
	// (StartWorktreeGC) and by RemoveWorktree during normal task cleanup.
}

// cwdInDir reports whether cwdPath is dir itself or a path strictly inside dir.
// It uses a separator-aware boundary so a sibling directory that merely shares
// dir as a leading string (e.g. dir=".../<id>", cwd=".../<id>-backup") is NOT
// treated as inside the worktree.
func cwdInDir(cwdPath, dir string) bool {
	return cwdPath == dir || strings.HasPrefix(cwdPath, dir+string(os.PathSeparator))
}

// killWorktreeProcesses sends SIGTERM (then SIGKILL after 3 s) to any host
// processes whose working directory is inside dir. This cleans up servers and
// watchers started during interactive Claude Code sessions before the worktree
// directory is deleted.
//
// On systems without lsof, or if lsof returns an error, the function is a
// silent no-op. The self-PID guard prevents wallfacer from killing itself.
//
// It takes no context: it runs before a worktree is deleted, on paths where
// the caller's deadline may already have passed, and bounds its own lsof call.
//
//nolint:contextcheck // a cleanup that bounds itself and must run after a caller's deadline
func killWorktreeProcesses(dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// lsof -a -d cwd -F pn: list only the cwd file descriptor for each
	// process, in field format (p<pid>, n<path>).
	out, err := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-F", "pn").Output()
	if err != nil {
		return
	}

	var pids []int
	var curPID int
	for line := range strings.SplitSeq(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, err := strconv.Atoi(strings.TrimPrefix(line, "p"))
			if err == nil {
				curPID = pid
			}
		case strings.HasPrefix(line, "n"):
			cwdPath := strings.TrimPrefix(line, "n")
			if cwdInDir(cwdPath, dir) && curPID != 0 && curPID != os.Getpid() {
				pids = append(pids, curPID)
			}
		}
	}

	if len(pids) == 0 {
		return
	}

	logger.Runner.Info("killing orphaned host processes in worktree", "dir", dir, "pids", pids)

	for _, pid := range pids {
		if proc, err := os.FindProcess(pid); err == nil {
			_ = proc.Signal(syscall.SIGTERM)
		}
	}

	// Give processes 3 s to exit gracefully before force-killing.
	time.Sleep(3 * time.Second)

	for _, pid := range pids {
		if proc, err := os.FindProcess(pid); err == nil {
			_ = proc.Signal(syscall.SIGKILL)
		}
	}
}
