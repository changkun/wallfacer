// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// errNoRooms is why a computer that [New] has returned makes no working copies.
var errNoRooms = errors.New("working copies are not made here")

// removedPrefix begins the names of the folders in which files wait to be deleted.
const removedPrefix = ".removed-"

// Copy implements [place.Copies].
func (c computer) Copy(folder, dir string) place.Copy {
	return workingCopy{workcopy.Copy{Folder: folder, Dir: dir}, c.temporary}
}

// Plan implements [place.Copies]. Folders that share their last name are told apart by a number, and
// so is one that is called like what is beside the copies.
func (c computer) Plan(owner string, folders []string) (map[string]string, error) {
	if c.rooms == "" {
		return nil, errNoRooms
	}
	planned := make(map[string]string, len(folders))
	taken := map[string]bool{beside: true, workcopy.Repositories: true}
	has := map[string]bool{}
	for _, folder := range folders {
		if len(folders) > 1 {
			top := topOf(folder)
			if has[top] {
				continue
			}
			has[top] = true
		}
		name := filepath.Base(folder)
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s-%d", filepath.Base(folder), n)
		}
		taken[name] = true
		planned[folder] = filepath.Join(c.Room(owner), name)
	}
	return planned, nil
}

// topOf returns the folder that a working copy of a folder has all of: that of its repository,
// or the folder itself.
func topOf(folder string) string {
	if !gitref.HasCommit(folder) {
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

// Room implements [place.Copies].
func (c computer) Room(owner string) string { return filepath.Join(c.rooms, owner) }

// Has implements [place.Copies].
func (c computer) Has(owner string, copies map[string]string) bool {
	for _, dir := range copies {
		if hasCopy(dir) || hasCopy(filepath.Join(c.Room(owner), filepath.Base(dir))) {
			return true
		}
	}
	return false
}

// hasCopy reports whether something of a working copy is at dir.
func hasCopy(dir string) bool {
	return onDisk(dir) || (workcopy.Copy{Dir: dir}).State() != workcopy.Lost
}

// onDisk reports whether path is there. A path that cannot be looked at counts
// as there, so that nobody takes its content for lost.
func onDisk(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

// Close implements [place.Copies]. The room is out of the way at once, and its files are still to be
// deleted.
func (c computer) Close(ctx context.Context, owner string, copies map[string]string, branch string) (place.Leftover, error) {
	ctx = context.WithoutCancel(ctx) // half of it would stay for ever
	var problems []error
	for folder, dir := range copies {
		problems = append(problems, forget(ctx, workcopy.Copy{Folder: folder, Dir: dir}, branch))
	}
	left, err := c.clear(ctx, c.Room(owner))
	return left, errors.Join(append(problems, err)...)
}

// forget takes out of the repository of the person what is there of a working copy.
func forget(ctx context.Context, c workcopy.Copy, branch string) error {
	if gitfolder.InNone(c.Folder) {
		return nil
	}
	if err := c.Forget(ctx, branch); err != nil && gitfolder.IsIn(c.Folder) {
		return fmt.Errorf("%s keeps a trace of the working copy %s: %w", c.Folder, c.Dir, err)
	}
	return nil
}

// clear moves a room out of the way, or deletes it when something holds it: on Windows that does a
// program that works in there.
func (c computer) clear(ctx context.Context, room string) (place.Leftover, error) {
	if !onDisk(room) {
		return "", nil
	}
	if left, err := c.moveAside(room); err == nil {
		return left, nil
	}
	return "", deleteFolder(ctx, room)
}

// moveAside moves a folder into a new one beside the rooms.
func (c computer) moveAside(dir string) (place.Leftover, error) {
	to, err := os.MkdirTemp(c.rooms, removedPrefix)
	if err != nil {
		return "", err
	}
	if err := os.Rename(dir, filepath.Join(to, filepath.Base(dir))); err != nil {
		return "", errors.Join(err, os.Remove(to))
	}
	return place.Leftover(to), nil
}

// Delete implements [place.Copies].
func (computer) Delete(ctx context.Context, left place.Leftover) error {
	return deleteFolder(ctx, string(left))
}

// letGoWithin is how long a program that was told to end may still hold its folder on Windows.
const letGoWithin = 5 * time.Second

// deleteFolder deletes a folder after the programs have ended that work in it. Windows refuses
// it until the last of them has let go of the folder, which it does a moment after it was told
// to end.
func deleteFolder(ctx context.Context, dir string) error {
	endProgramsIn(ctx, dir)
	for end := time.Now().Add(letGoWithin); ; time.Sleep(50 * time.Millisecond) {
		err := os.RemoveAll(dir)
		if err == nil || runtime.GOOS != "windows" || time.Now().After(end) {
			return err
		}
	}
}

// Leftovers implements [place.Copies].
func (c computer) Leftovers(context.Context) ([]place.Leftover, error) {
	entries, err := folderlist.Read(c.rooms)
	var left []place.Leftover
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), removedPrefix) || strings.HasPrefix(entry.Name(), place.Passing) {
			left = append(left, place.Leftover(filepath.Join(c.rooms, entry.Name())))
		}
	}
	return left, err
}

// Kept implements [place.Copies].
func (c computer) Kept(context.Context) ([]uuid.UUID, error) {
	entries, err := folderlist.Read(c.rooms)
	var tasks []uuid.UUID
	for _, entry := range entries {
		if id, err := uuid.Parse(entry.Name()); err == nil && entry.IsDir() {
			tasks = append(tasks, id)
		}
	}
	return tasks, err
}

// Sizes implements [place.Copies].
func (c computer) Sizes(ctx context.Context) (tasks map[uuid.UUID]int64, others int64, err error) {
	entries, err := folderlist.Read(c.rooms)
	if err != nil {
		return nil, 0, err
	}
	sizes := make([]int64, len(entries))
	var reads errgroup.Group
	reads.SetLimit(8) // as many as a disk answers well
	for i, entry := range entries {
		reads.Go(func() (err error) {
			sizes[i], err = sizeOf(ctx, filepath.Join(c.rooms, entry.Name()))
			return err
		})
	}
	if err := reads.Wait(); err != nil {
		return nil, 0, err
	}
	tasks = map[uuid.UUID]int64{}
	for i, entry := range entries {
		if id, err := uuid.Parse(entry.Name()); err == nil {
			tasks[id] = sizes[i]
		} else {
			others += sizes[i]
		}
	}
	return tasks, others, nil
}

// sizeOf adds up the files below a folder. One that goes meanwhile or cannot be read does not
// count.
func sizeOf(ctx context.Context, dir string) (int64, error) {
	var bytes int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var info fs.FileInfo
		if err == nil && !d.IsDir() {
			info, err = d.Info()
		}
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return nil
		}
		if info != nil {
			bytes += info.Size()
		}
		return err
	})
	return bytes, err
}

// DropBranches implements [place.Copies].
func (computer) DropBranches(ctx context.Context, folder string) (stay []string, err error) {
	if !gitref.HasCommit(folder) {
		return nil, nil
	}
	return workcopy.DropBranches(ctx, folder)
}

// cwdInDir reports whether cwdPath is dir itself or a path strictly inside dir.
// It uses a separator-aware boundary so a sibling directory that merely shares
// dir as a leading string (e.g. dir=".../<id>", cwd=".../<id>-backup") is NOT
// treated as inside the worktree.
func cwdInDir(cwdPath, dir string) bool {
	return cwdPath == dir || strings.HasPrefix(cwdPath, dir+string(os.PathSeparator))
}

// endProgramsIn sends SIGTERM (then SIGKILL after 3 s) to any host
// processes whose working directory is inside dir. This cleans up servers and
// watchers started during interactive Claude Code sessions before the worktree
// directory is deleted.
//
// On systems without lsof the function is a silent no-op, and what lsof tells
// before it fails counts. The self-PID guard prevents wallfacer from killing itself.
func endProgramsIn(ctx context.Context, dir string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// lsof -a -d cwd -F pn: list only the cwd file descriptor for each
	// process, in field format (p<pid>, n<path>).
	out, err := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-F", "pn").Output()
	if err != nil {
		logger.Runner.Debug("list the programs in a worktree", "dir", dir, "error", err)
	}
	// lsof names a folder without the links in its path, such as /private/var for /var on a Mac.
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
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
