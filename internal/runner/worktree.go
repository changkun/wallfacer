// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// errWorkLost is a recorded working copy that is gone together with what it could be made from.
var errWorkLost = errors.New("the work of the task is gone")

// A task has a working copy of each folder of its workspace: a repository of its own when the
// folder is in one, see [workcopy], and else a copy of its files, see [foldercopy]. They are in
// one folder for each task. The lock of the task in r.copies is held while they are made,
// repaired or removed.

// isRepository reports whether a folder is in a repository that work can begin from.
func isRepository(folder string) bool { return gitref.HasCommit(folder) }

// isPlain reports whether a task works in a copy of the files of a folder, which is or was in no
// repository that work can begin from. A working copy of a repository tells that it is none by
// what is beside it.
func isPlain(c workcopy.Copy) bool {
	return c.State() == workcopy.Lost && (foldercopy.Is(c.Dir) || !isRepository(c.Folder))
}

// EnsureTaskWorktrees makes the recorded working copies of a task usable again. One that is
// in order stays as it is, one that lost its link to its repository is linked again with its
// files in place, and one whose files are gone gets them from its repository. When that is
// gone too, the work is lost, and that is an error rather than a fresh copy.
func (r *Runner) EnsureTaskWorktrees(taskID uuid.UUID, existing map[string]string, branchName string) (map[string]string, string, error) {
	return r.ensureTaskWorktrees(taskID, existing, branchName, len(existing) == 0)
}

// ensureTaskWorktrees sets up or repairs the working copies in existing, or one for each
// folder of the workspace when existing is empty. startOver allows a copy that is gone to
// begin again: at the head of the repository, or at the target of a task whose work has
// landed there. That is right for a task that runs from its first turn, and for one that goes
// on after a landing.
//
// When one fails, those that this call has made are removed again and all others stay.
func (r *Runner) ensureTaskWorktrees(taskID uuid.UUID, existing map[string]string, branchName string, startOver bool) (map[string]string, string, error) {
	defer r.copies.Lock(taskID)()

	if branchName == "" {
		branchName = branchOf(taskID)
	}
	planned, t := existing, r.record(taskID)
	folders, begins, err := r.whereItBegins(t, len(existing) == 0)
	if err != nil {
		return nil, "", err
	}
	if len(planned) == 0 {
		planned = r.planWorktrees(taskID, folders)
		// What is there was made and not recorded, so no agent has worked in it. It would
		// begin at the commit of that day.
		r.dropCopies(t.ctx, planned, branchName)
	}
	targets, made := map[string]string{}, map[string]string{}
	err = func() error {
		for _, folder := range slices.Sorted(maps.Keys(planned)) {
			is, err := r.ensureCopy(t, folder, planned[folder], branchName, begins[folder], startOver)
			if is.made {
				made[folder] = planned[folder]
			}
			if is.target != "" {
				targets[folder] = is.target
			}
			if err != nil {
				return err
			}
		}
		if len(targets) == 0 {
			return nil
		}
		if err := t.store.SetTargets(t.ctx, taskID, targets); err != nil {
			return fmt.Errorf("store the branches that the work goes back onto: %w", err)
		}
		return nil
	}()
	if err != nil {
		r.dropCopies(t.ctx, made, branchName)
		return nil, "", err
	}
	return maps.Clone(planned), branchName, nil
}

// branchOf returns the name of the branch that a new task works on.
func branchOf(taskID uuid.UUID) string { return "task/" + taskID.String()[:8] }

// A beginning is where new work starts, and the branch that it goes back onto. The
// zero value is what the person has checked out.
type beginning struct {
	target, commit string
	from           string // the copy whose files a folder without a repository begins with; empty: the folder
}

// whereItBegins returns the folders in which a task works, and where its work begins in those
// that are named. All of it is needed for new copies. A part needs it also to repair one, because
// it does not begin with what the person has.
func (r *Runner) whereItBegins(t taskRecord, isNew bool) (folders []string, begins map[string]beginning, err error) {
	task, err := t.read()
	switch {
	case err != nil:
		return nil, nil, fmt.Errorf("read where the work begins: %w", err)
	case task.IsPart():
		begins, err = r.whereItsLeadIs(t, task)
		return slices.Sorted(maps.Keys(begins)), begins, err
	case !isNew:
		return nil, nil, nil
	}
	if task.Syncs != nil {
		s := task.Syncs
		return []string{s.Folder}, map[string]beginning{s.Folder: {target: s.Branch, commit: s.Commit}}, nil
	}
	begins, err = r.whereItLanded(t, task)
	return r.homeOf(t.id).folders, begins, err
}

// whereItsLeadIs returns where a part begins in each folder: at the last commit that the task has
// there which it is a part of. The repository of the person gets to have that commit, because the
// copy of the part borrows from it.
func (r *Runner) whereItsLeadIs(t taskRecord, part *store.Task) (map[string]beginning, error) {
	lead, err := t.store.GetTask(t.ctx, part.Part.Lead)
	if err != nil {
		return nil, fmt.Errorf("read the task that the part is of: %w", err)
	}
	if len(lead.WorktreePaths) == 0 {
		return nil, fmt.Errorf("%w: the task that the part is of has no working copy", errWorkLost)
	}
	// Whoever holds the locks of both has taken that of the part first.
	defer r.copies.Lock(lead.ID)()
	begins := map[string]beginning{}
	for folder, dir := range lead.WorktreePaths {
		begin := beginning{target: lead.Targets[folder], from: dir}
		if c := (workcopy.Copy{Folder: folder, Dir: dir}); !isPlain(c) {
			if begin.commit, err = c.Deliver(t.ctx); err != nil {
				return nil, err
			}
		}
		begins[folder] = begin
	}
	return begins, nil
}

// whereItLanded returns, by repository, where a task begins that goes on after its
// work has landed. That is a commit with this work, which only the remote has when the
// host has merged it and this computer is behind. There is none for any other task:
// when it starts anew, it begins at the branch that its person has checked out now.
func (r *Runner) whereItLanded(t taskRecord, task *store.Task) (map[string]beginning, error) {
	begins := map[string]beginning{}
	if len(task.Merges) == 0 {
		return begins, nil
	}
	h, landed := r.homeOf(t.id), task.LandedCommits()
	for repo, target := range task.Targets {
		commit, err := r.tipWith(t.ctx, h, task, repo, target, landed[repo])
		if err == nil && commit == "" {
			commit, err = gitref.Tip(t.ctx, repo, gitbranch.Local(target))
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

// copyMade is what ensureCopy had to do.
type copyMade struct {
	made   bool   // it was not there, and is now, perhaps in part
	target string // the branch that new work begins from; empty for work that goes on
}

// planWorktrees names a folder for the working copy of each folder of a workspace. Folders
// that share their last name are told apart by a number, and so is one that is called like
// what is beside the copies. Folders of one repository get one copy, which has all of it and
// is that of the first.
func (r *Runner) planWorktrees(taskID uuid.UUID, workspaces []string) map[string]string {
	planned := make(map[string]string, len(workspaces))
	taken := map[string]bool{taskFolderName: true, workcopy.Repositories: true}
	has := map[string]bool{}
	for _, ws := range workspaces {
		if len(workspaces) > 1 {
			top := topOf(ws)
			if has[top] {
				continue
			}
			has[top] = true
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

// topOf returns the folder that a working copy of a folder has all of: that of its repository,
// or the folder itself.
func topOf(folder string) string {
	if !isRepository(folder) {
		return folder
	}
	if _, ok := gitfolder.Top(folder); ok {
		if top, err := filepath.EvalSymlinks(folder); err == nil { // as git gives it
			return top
		}
	}
	top, err := cmdexec.Git(folder, "rev-parse", "--show-toplevel").Output()
	if err != nil || top == "" {
		return folder
	}
	return filepath.FromSlash(top)
}

// CopyOf returns which of the working copies of a task has the files of a folder, or "".
func CopyOf(folder string, copies map[string]string) string {
	if dir := copies[folder]; dir != "" {
		return dir
	}
	top := topOf(folder)
	for other, dir := range copies {
		if topOf(other) == top {
			return dir
		}
	}
	return ""
}

// ensureCopy makes the copy of a folder at dir usable. A new one begins at begin.
func (r *Runner) ensureCopy(t taskRecord, folder, dir, branch string, begin beginning, startOver bool) (copyMade, error) {
	c := workcopy.Copy{Folder: folder, Dir: dir}
	if isPlain(c) {
		return ensureFolderCopy(t.ctx, folder, cmp.Or(begin.from, folder), dir, startOver)
	}
	err := c.Open(t.ctx)
	if errors.Is(err, workcopy.ErrLost) {
		if err = r.adopt(t, c, branch); err == nil {
			err = c.Open(t.ctx)
		}
	}
	if errors.Is(err, workcopy.ErrLost) {
		if err = c.Rebuild(t.ctx, branch); err == nil {
			logger.Runner.Warn("a working copy lost its repository, which is made again; its commits are changes now", "task", t.id, "path", dir)
		}
	}
	switch {
	case !errors.Is(err, workcopy.ErrLost):
		return copyMade{}, err
	case !startOver:
		return copyMade{}, fmt.Errorf("%w: %s has nothing of the working copy %s", errWorkLost, folder, dir)
	}
	return newCopy(t.ctx, folder, dir, branch, begin)
}

// newCopy makes a working copy of a repository where there is none.
func newCopy(ctx context.Context, folder, dir, branch string, begin beginning) (made copyMade, err error) {
	if begin.commit == "" {
		if begin.target, err = gitbranch.CheckedOut(ctx, folder); err != nil {
			return made, fmt.Errorf("find the branch that %s has checked out: %w", folder, err)
		}
		if begin.commit, err = gitref.Tip(ctx, folder, "HEAD"); err != nil {
			return made, err
		}
	}
	return copyMade{made: true, target: begin.target}, workcopy.Copy{Folder: folder, Dir: dir}.Make(ctx, branch, begin.commit)
}

// ensureFolderCopy is ensureCopy for a folder that is in no repository. A new copy has the files
// that are at from.
func ensureFolderCopy(ctx context.Context, folder, from, dir string, startOver bool) (copyMade, error) {
	_, err := os.Stat(dir)
	switch {
	case err == nil && gitfolder.IsTop(ctx, dir):
		return copyMade{}, nil
	case err == nil:
		logger.Runner.Warn("the copy of a folder lost its history, which is made again", "folder", folder, "path", dir)
		return copyMade{}, relinkFolderCopy(from, dir)
	case !os.IsNotExist(err):
		return copyMade{}, fmt.Errorf("the copy of %s cannot be read: %w", folder, err)
	case !startOver:
		return copyMade{}, fmt.Errorf("%w: the copy of %s is not at %s", errWorkLost, folder, dir)
	}
	if err := makeFolderCopy(from, dir); err != nil {
		return copyMade{made: true}, fmt.Errorf("copy %s: %w", folder, err)
	}
	return copyMade{made: true}, nil
}

// makeFolderCopy makes a copy that is at dir only when it is complete.
func makeFolderCopy(folder, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	making, err := os.MkdirTemp(filepath.Dir(dir), ".making-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(making) }() // what stays goes with the folder of the task
	next := filepath.Join(making, "copy")
	if err := foldercopy.Make(folder, next); err != nil {
		return err
	}
	return wholefile.Rename(next, dir)
}

// relinkFolderCopy gives the copy of a folder a history again without touching its files, so
// that what the work has changed shows up as changes.
func relinkFolderCopy(folder, dir string) error {
	failed := func(err error) error {
		return fmt.Errorf("the copy of %s lost its history; its files are in %s: %w", folder, dir, err)
	}
	donor, err := os.MkdirTemp(filepath.Dir(dir), ".making-")
	if err != nil {
		return failed(err)
	}
	defer func() { _ = os.RemoveAll(donor) }() // it holds a second copy at most
	if err := foldercopy.Make(folder, donor); err != nil {
		return failed(err)
	}
	link := filepath.Join(dir, ".git")
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return failed(err)
	}
	if err := wholefile.Rename(filepath.Join(donor, ".git"), link); err != nil {
		return failed(err)
	}
	return nil
}

// refreshCopy readies a copy in which nothing works for what comes next: locks that a killed git
// has left go, its files are there, and it hears what is new in the folder of the person.
func (r *Runner) refreshCopy(t taskRecord, task *store.Task, folder string) error {
	defer r.copies.Lock(t.id)()
	return r.readyCopy(t, task, folder)
}

// readyCopy is refreshCopy for a caller that holds the lock of the task.
func (r *Runner) readyCopy(t taskRecord, task *store.Task, folder string) error {
	c := workcopy.Copy{Folder: folder, Dir: task.WorktreePaths[folder]}
	if isPlain(c) {
		return workcopy.Unlock(t.ctx, c.Dir)
	}
	if c.State() == workcopy.Lost {
		if err := r.adopt(t, c, task.BranchName); err != nil {
			return err
		}
	}
	if err := c.Open(t.ctx); err != nil {
		return err
	}
	return c.Refresh(t.ctx)
}

// adopt makes a working copy of the worktree that a task of an earlier version has. It
// returns [workcopy.ErrLost] when there is none.
func (r *Runner) adopt(t taskRecord, c workcopy.Copy, branch string) error {
	at, err := gitref.Tip(t.ctx, c.Folder, gitbranch.Local(branch))
	if err != nil {
		return err
	}
	if at == "" {
		return workcopy.ErrLost
	}
	task, err := t.read()
	if err != nil {
		return err
	}
	target, err := computer.Target(t.ctx, task, c.Folder)
	if err != nil {
		return err
	}
	tips, err := computer.TipsOf(t.ctx, c.Folder, target)
	if err != nil {
		return err
	}
	start := at // without a target there is nothing to land on, and nothing to tell apart
	if on := tips.On(shipchoice.LandPush); len(on) > 0 {
		if start, err = gitbranch.Fork(t.ctx, c.Folder, at, on...); err != nil {
			return err
		}
	}
	return c.Adopt(t.ctx, branch, start)
}

// adoptWorktrees makes working copies of all worktrees that the tasks of a store have from an
// earlier version, before anything works with them. The branches that such a version has left
// in the same repositories go too, unless they have the only copy of something.
func (r *Runner) adoptWorktrees(ctx context.Context, s *store.Store) {
	folders := map[string]bool{}
	for _, task := range s.ListTasks(ctx, true) {
		for folder, dir := range task.WorktreePaths {
			folders[folder] = true
			c := workcopy.Copy{Folder: folder, Dir: dir}
			if task.BranchName == "" || c.State() != workcopy.Lost || isPlain(c) {
				continue
			}
			unlock := r.copies.Lock(task.ID)
			err := r.adopt(r.recordIn(s, task.ID), c, task.BranchName)
			unlock()
			if err != nil && !errors.Is(err, workcopy.ErrLost) {
				logger.Runner.Warn("a worktree of an earlier version stays as it is", "task", task.ID, "folder", folder, "error", err)
			}
		}
	}
	for folder := range folders {
		if !isRepository(folder) {
			continue
		}
		stay, err := workcopy.DropBranches(ctx, folder)
		if err != nil {
			logger.Runner.Warn("the branches of an earlier version stay", "folder", folder, "error", err)
		}
		if len(stay) > 0 {
			logger.Runner.Info("branches of an earlier version have work that is nowhere else, and stay", "folder", folder, "branches", stay)
		}
	}
}

// removedPrefix begins the names of the folders in which files wait to be deleted.
const removedPrefix = ".removed-"

// CleanupWorktrees removes the working copies of a task with whatever they hold. A repository
// that git refuses to clean up is logged.
func (r *Runner) CleanupWorktrees(taskID uuid.UUID, worktreePaths map[string]string, branchName string) {
	defer r.copies.Lock(taskID)()
	r.cleanupWorktrees(r.record(taskID), worktreePaths, branchName)
}

// cleanupWorktrees is CleanupWorktrees for a caller that holds the lock of the task.
func (r *Runner) cleanupWorktrees(t taskRecord, worktreePaths map[string]string, branchName string) {
	if _, err := t.read(); err == nil { // one that was deleted, or not made after all, has no timeline
		defer t.span("worktree_cleanup", "worktree_cleanup")()
	}
	dir := r.copiesOf(t.id)
	// Before its files go, which fails on Windows while a program is in it.
	r.previews.StopIn(dir)
	forget(t.ctx, worktreePaths, branchName)
	r.removeFolder(dir)
}

// forget takes out of the repositories of the person what is there of working copies.
func forget(ctx context.Context, copies map[string]string, branch string) {
	ctx = context.WithoutCancel(ctx)
	for folder, dir := range copies {
		if gitfolder.InNone(folder) {
			continue
		}
		if err := (workcopy.Copy{Folder: folder, Dir: dir}).Forget(ctx, branch); err != nil && gitfolder.IsIn(folder) {
			logger.Runner.Warn("a repository keeps a trace of a working copy", "folder", folder, "copy", dir, "error", err)
		}
	}
}

// dropCopies removes some of the working copies of a task, whose others stay.
func (r *Runner) dropCopies(ctx context.Context, copies map[string]string, branch string) {
	for folder, dir := range copies {
		if hasCopy(dir) {
			forget(ctx, map[string]string{folder: dir}, branch)
		}
		if err := workcopy.Remove(dir); err != nil {
			logger.Runner.Warn("remove a working copy", "path", dir, "error", err)
		}
		// Only an empty folder of the task goes with it.
		_ = os.Remove(filepath.Dir(dir))
	}
}

// removeFolder takes the folder of a task out of the way at once. Its files are deleted in the
// background, which can take long, after the programs have ended that still work in it.
func (r *Runner) removeFolder(dir string) {
	if !onDisk(dir) {
		return
	}
	aside, err := moveAside(dir, r.worktreesDir)
	if err != nil { // on Windows a program that works in it holds the folder
		if err := deleteFolder(dir); err != nil {
			logger.Runner.Warn("remove the folder of a task", "folder", dir, "error", err)
		}
		return
	}
	r.deleteInBackground(aside)
}

// deleteInBackground deletes a folder that moveAside has made.
func (r *Runner) deleteInBackground(aside string) {
	const label = "remove-files"
	if !r.backgroundWg.Add(label) {
		return // the server stops, and the next start deletes them
	}
	go func() {
		defer r.backgroundWg.Done(label)
		deleteAside(aside)
	}()
}

// moveAside moves a folder into a new one in root, and returns that.
func moveAside(dir, root string) (string, error) {
	to, err := os.MkdirTemp(root, removedPrefix)
	if err != nil {
		return "", err
	}
	if err := os.Rename(dir, filepath.Join(to, filepath.Base(dir))); err != nil {
		return "", errors.Join(err, os.Remove(to))
	}
	return to, nil
}

func deleteAside(dir string) {
	if err := deleteFolder(dir); err != nil {
		logger.Runner.Warn("files of a working copy could not be deleted, which the next start tries again", "folder", dir, "error", err)
	}
}

// letGoWithin is how long a program that was told to end may still hold its folder on Windows.
const letGoWithin = 5 * time.Second

// deleteFolder deletes a folder after the programs have ended that work in it. Windows refuses
// it until the last of them has let go of the folder, which it does a moment after it was told
// to end.
func deleteFolder(dir string) error {
	killWorktreeProcesses(dir)
	for end := time.Now().Add(letGoWithin); ; time.Sleep(50 * time.Millisecond) {
		err := os.RemoveAll(dir)
		if err == nil || runtime.GOOS != "windows" || time.Now().After(end) {
			return err
		}
	}
}

// deleteRemoved deletes what a server has not come to before it stopped.
func (r *Runner) deleteRemoved() {
	entries, err := folderlist.Read(r.worktreesDir)
	if err != nil {
		logger.Runner.Warn("list the working copies that are to be deleted", "error", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), removedPrefix) || strings.HasPrefix(entry.Name(), afterPrefix) {
			deleteAside(filepath.Join(r.worktreesDir, entry.Name()))
		}
	}
}

// dropFolderWithoutWorktrees removes the folder of a task after a run in which its working
// copies were removed: the task was cancelled, or deleted with its workspace. The run may have
// described the board there once more, which nobody would remove.
func (r *Runner) dropFolderWithoutWorktrees(task uuid.UUID, worktrees map[string]string) {
	defer r.copies.Lock(task)()
	for _, dir := range worktrees {
		if r.hasCopyOf(task, dir) {
			return
		}
	}
	r.removeFolder(r.copiesOf(task))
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
// On systems without lsof the function is a silent no-op, and what lsof tells
// before it fails counts. The self-PID guard prevents wallfacer from killing itself.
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
		logger.Runner.Debug("list the programs in a worktree", "dir", dir, "error", err)
	}
	// lsof names a folder without the links in its path, such as /private/var for /var on a Mac.
	if place, err := filepath.EvalSymlinks(dir); err == nil {
		dir = place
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
