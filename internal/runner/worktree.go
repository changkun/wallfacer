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
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
)

// errWorkLost is a recorded worktree whose folder is gone together with what
// it could be rebuilt from.
var errWorkLost = errors.New("the work of the task is gone")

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
// folder and branch are both gone to begin again: at the head of the repository, or
// at the target of a task whose work has landed there. That is right for a task
// that runs from its first turn, and for one that goes on after a landing.
//
// When a workspace fails, the worktrees this call created are removed again
// and all others stay.
func (r *Runner) ensureTaskWorktrees(taskID uuid.UUID, existing map[string]string, branchName string, startOver bool) (map[string]string, string, error) {
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()

	if branchName == "" {
		branchName = branchOf(taskID)
	}
	planned := existing
	if len(planned) == 0 {
		planned = r.planWorktrees(taskID, r.homeOf(taskID).folders)
	}

	var created []func()
	undoAll := func(err error) (map[string]string, string, error) {
		for _, undo := range created {
			undo()
		}
		return nil, "", err
	}
	t := r.record(taskID)
	begins := map[string]beginning{}
	if len(existing) == 0 {
		var err error
		if begins, err = r.whereItLanded(t); err != nil {
			return nil, "", err
		}
	}
	targets := map[string]string{}
	for _, ws := range slices.Sorted(maps.Keys(planned)) {
		made, err := ensureWorktree(t.ctx, ws, planned[ws], branchName, begins[ws], startOver)
		if err != nil {
			return undoAll(err)
		}
		if made.undo != nil {
			created = append(created, made.undo)
		}
		if made.target != "" {
			targets[ws] = made.target
		}
	}
	if len(targets) > 0 {
		if err := t.store.SetTargets(t.ctx, taskID, targets); err != nil {
			return undoAll(fmt.Errorf("store the branches that the work goes back onto: %w", err))
		}
	}
	return maps.Clone(planned), branchName, nil
}

// branchOf returns the name of the branch that a new task works on.
func branchOf(taskID uuid.UUID) string { return "task/" + taskID.String()[:8] }

// A beginning is where new work starts, and the branch that it goes back onto. The
// zero value is what the person has checked out.
type beginning struct{ target, commit string }

// whereItLanded returns, by repository, where a task begins that goes on after its
// work has landed. That is a commit with this work, which only the remote has when the
// host has merged it and this computer is behind. There is none for any other task:
// when it starts anew, it begins at the branch that its person has checked out now.
func (r *Runner) whereItLanded(t taskRecord) (map[string]beginning, error) {
	task, err := t.read()
	if err != nil {
		return nil, fmt.Errorf("read where the work has landed: %w", err)
	}
	begins := map[string]beginning{}
	if len(task.Merges) == 0 {
		return begins, nil
	}
	h, landed := r.homeOf(t.id), task.LandedCommits()
	for repo, target := range task.Targets {
		commit, err := r.tipWith(t.ctx, h, task, repo, target, landed[repo])
		if err == nil && commit == "" {
			commit, err = gitbranch.Tip(t.ctx, repo, gitbranch.Local(target))
		}
		if err != nil {
			return nil, fmt.Errorf("find where the work has landed in %s: %w", repo, err)
		}
		if commit != "" {
			begins[repo] = beginning{target: target, commit: commit}
		}
	}
	return begins, nil
}

// worktreeMade is what ensureWorktree had to do.
type worktreeMade struct {
	undo   func() // removes the worktree again; nil when it was there
	target string // the branch that new work begins from; empty for work that goes on
}

// planWorktrees names a folder for the worktree of each workspace. Workspaces
// that share their last name are told apart by a number, and so is one that is
// called like the folder of the task itself.
func (r *Runner) planWorktrees(taskID uuid.UUID, workspaces []string) map[string]string {
	planned := make(map[string]string, len(workspaces))
	taken := map[string]bool{taskFolderName: true}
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

// ensureWorktree makes worktree a usable checkout of the task's branch in ws, which
// begins at begin when it is new.
func ensureWorktree(ctx context.Context, ws, worktree, branch string, begin beginning, startOver bool) (made worktreeMade, err error) {
	if _, statErr := os.Stat(worktree); statErr == nil {
		if isWorktreeRoot(worktree) {
			return made, nil
		}
		logger.Runner.Warn("worktree lost its link to the repository, linking it again", "workspace", ws, "path", worktree)
		return made, relinkWorktree(ws, worktree, branch)
	} else if !os.IsNotExist(statErr) {
		return made, fmt.Errorf("the worktree of %s cannot be read: %w", ws, statErr)
	}

	repo := gitutil.IsGitRepo(ws) && gitutil.HasCommits(ws)
	hadBranch := repo && cmdexec.Git(ws, "rev-parse", "--verify", "-q", "refs/heads/"+branch).Run() == nil
	switch {
	case startOver || hadBranch:
	case repo:
		return made, fmt.Errorf("%w: %s has neither the worktree nor the branch %s", errWorkLost, ws, branch)
	default:
		return made, fmt.Errorf("%w: the copy of %s is not at %s", errWorkLost, ws, worktree)
	}
	if repo && !hadBranch {
		if made.target, err = beginBranch(ctx, ws, branch, begin); err != nil {
			return made, err
		}
	}
	if err := createWorktree(ws, worktree, branch, repo); err != nil {
		return made, err
	}
	made.undo = func() {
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
	}
	return made, nil
}

// beginBranch returns the branch that new work goes back onto. At a given commit the
// branch for the work is made here, and else together with its worktree.
func beginBranch(ctx context.Context, ws, branch string, begin beginning) (string, error) {
	if begin.commit != "" {
		return begin.target, gitbranch.Create(ctx, ws, branch, begin.commit)
	}
	head, err := gitutil.DefaultBranch(ws)
	if err != nil {
		return "", fmt.Errorf("find the branch that %s has checked out: %w", ws, err)
	}
	return head, nil
}

// createWorktree checks branch out at worktree, or copies ws there when it is
// no repository or has no commit to branch from.
func createWorktree(ws, worktree, branch string, repo bool) error {
	if err := os.MkdirAll(filepath.Dir(worktree), 0755); err != nil {
		return fmt.Errorf("mkdir worktree parent: %w", err)
	}
	if !repo {
		if err := foldercopy.Make(ws, worktree); err != nil {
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
	} else if err := foldercopy.Make(ws, donor); err != nil {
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

// CleanupWorktrees removes the worktrees and the branches of a task with
// whatever they hold. A repository that git refuses to clean up is logged.
func (r *Runner) CleanupWorktrees(taskID uuid.UUID, worktreePaths map[string]string, branchName string) {
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()
	r.cleanupWorktrees(r.record(taskID), worktreePaths, branchName)
}

// cleanupWorktrees is CleanupWorktrees for a caller that holds worktreeMu.
func (r *Runner) cleanupWorktrees(t taskRecord, worktreePaths map[string]string, branchName string) {
	if _, err := t.read(); err == nil { // one that was deleted, or not made after all, has no timeline
		defer t.span("worktree_cleanup", "worktree_cleanup")()
	}
	dir := filepath.Join(r.worktreesDir, t.id.String())
	// Before git deletes the first of them, which fails on Windows while a program is in it.
	r.previews.StopIn(dir)
	for repo, worktree := range worktreePaths {
		if !gitutil.IsGitRepo(repo) || !gitutil.HasCommits(repo) {
			continue // a copy, which goes with the folder below
		}
		if err := gitutil.RemoveWorktree(repo, worktree, branchName); err != nil {
			logger.Runner.Warn("remove worktree", "task", t.id, "repo", repo, "error", err)
		}
	}
	killWorktreeProcesses(dir)
	if err := os.RemoveAll(dir); err != nil {
		logger.Runner.Warn("remove worktree dir", "task", t.id, "error", err)
	}
}

// dropFolderWithoutWorktrees removes the folder of a task after a run in which its
// worktrees were removed: the task was cancelled, or deleted with its workspace.
// The run may have described the board there once more, which nobody would remove.
func (r *Runner) dropFolderWithoutWorktrees(task uuid.UUID, worktrees map[string]string) {
	r.worktreeMu.Lock()
	defer r.worktreeMu.Unlock()
	for _, worktree := range worktrees {
		if _, err := os.Stat(worktree); !os.IsNotExist(err) {
			return
		}
	}
	if err := os.RemoveAll(filepath.Join(r.worktreesDir, task.String())); err != nil {
		logger.Runner.Warn("remove what a run has left", "task", task, "error", err)
	}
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
