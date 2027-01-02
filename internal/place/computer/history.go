// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitchanges"
	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/workcopy"
)

func (w work) Changed(ctx context.Context, folder string) ([]string, error) {
	c := workcopy.Copy{Folder: folder, Dir: w.task.WorktreePaths[folder]}
	base, err := w.builtOn(ctx, folder)
	if err != nil {
		return nil, fmt.Errorf("find what the work is built on: %w", err)
	}
	var changed gitchanges.Files
	if c.State() == workcopy.Away {
		content, err := c.Content(ctx)
		if err != nil {
			return nil, err
		}
		changed.Tracked, err = gitchanges.Between(ctx, workcopy.At(c.Dir), base, content)
		if err != nil {
			return nil, err
		}
	} else if changed, err = gitchanges.Since(ctx, c.Dir, base); err != nil {
		return nil, err
	}
	files := slices.DeleteFunc(slices.Concat(changed.Tracked, changed.Untracked), func(name string) bool {
		return strings.HasSuffix(name, "/") // a repository inside the copy
	})
	slices.Sort(files)
	return slices.Compact(files), nil
}

// Commits lists those of a plain copy from the first one on, which is the folder as it was.
func (w work) Commits(ctx context.Context, folder string, known ...string) ([]place.TaskCommit, error) {
	dir := workcopy.At(w.task.WorktreePaths[folder])
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, place.ErrLost
	} else if err != nil {
		return nil, err
	}
	base, err := w.before(ctx, folder, dir)
	if err != nil {
		return nil, err
	}
	commits, err := commitsSince(ctx, dir, base)
	if err != nil {
		return nil, err
	}
	for i := range commits {
		c := &commits[i]
		if slices.Contains(known, c.Hash) {
			continue
		}
		if c.Patch, c.Cut, err = gitpatch.Read(ctx, dir, "show", "--format=", "--first-parent", c.Hash, "--"); err != nil {
			return nil, fmt.Errorf("read commit patch: %w", err)
		}
	}
	return commits, nil
}

// before returns the commit before the first one of the work in a folder, whose history is at dir.
func (w work) before(ctx context.Context, folder, dir string) (string, error) {
	if !(workingCopy{at: workcopy.Copy{Folder: folder, Dir: w.task.WorktreePaths[folder]}}).Plain() {
		base, err := forkPoint(ctx, w.task, folder)
		if err != nil {
			return "", fmt.Errorf("commit history merge base: %w", err)
		}
		return base, nil
	}
	first, err := foldercopy.FirstCommits(ctx, dir)
	if err != nil {
		return "", fmt.Errorf("commit history snapshot root: %w", err)
	}
	if len(first) > 1 {
		return "", errors.New("commit history snapshot has multiple roots")
	}
	return first[0], nil
}

// commitsSince returns the commits at dir that base does not have, the first one first and without
// their patches.
func commitsSince(ctx context.Context, dir, base string) ([]place.TaskCommit, error) {
	head, err := gitref.Tip(ctx, dir, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("list task commits: %w", err)
	}
	if head == base {
		return nil, nil
	}
	list, err := gitpast.Ask(ctx, dir, "rev-list", "--reverse", "--format=%H%x00%s%x00%an%x00%aI", base+".."+head, "--")
	if err != nil {
		return nil, fmt.Errorf("list task commits: %w", err)
	}
	var commits []place.TaskCommit
	for line := range strings.Lines(list) {
		fields := strings.Split(strings.TrimSpace(line), "\x00")
		if len(fields) == 1 { // git puts a title above each
			continue
		}
		if len(fields) != 4 {
			return nil, errors.New("invalid commit metadata")
		}
		date, err := time.Parse(time.RFC3339, fields[3])
		if err != nil {
			return nil, fmt.Errorf("invalid commit date: %w", err)
		}
		commits = append(commits, place.TaskCommit{Hash: fields[0], Subject: fields[1], Author: fields[2], At: date})
	}
	return commits, nil
}

// Replaced counts a commit that git does not know as well: it may have deleted one that nothing leads
// to any more.
func (w work) Replaced(ctx context.Context, folder string, commits ...string) ([]string, error) {
	dir := workcopy.At(w.task.WorktreePaths[folder])
	var gone []string
	for _, commit := range commits {
		has, err := gitbranch.Has(ctx, dir, "HEAD", commit)
		if _, answered := errors.AsType[*exec.ExitError](err); err != nil && (!answered || ctx.Err() != nil) {
			return nil, fmt.Errorf("look for a commit of the task: %w", err)
		}
		if !has {
			gone = append(gone, commit)
		}
	}
	return gone, nil
}
