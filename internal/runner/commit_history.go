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
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// commitsOf returns the commits of a task as they are now: those of earlier attempts and of
// work that has landed before as they were saved, and those of the present work as its working
// copies have them. A rebase or an amend writes a commit anew, so what it has replaced goes.
func commitsOf(ctx context.Context, code place.Place, task *store.Task, turn int, saved []store.TaskCommit) ([]store.TaskCommit, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	commits := slices.Clone(saved)
	for _, repo := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		wt := workcopy.At(task.WorktreePaths[repo])
		if _, err := os.Stat(wt); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		found, err := commitsIn(ctx, code, task, repo, wt)
		if err != nil {
			return nil, err
		}
		var gone []store.TaskCommit
		if commits, gone, err = split(ctx, task, repo, wt, commits, found); err != nil {
			return nil, err
		}
		for _, c := range found {
			if slices.ContainsFunc(commits, func(known store.TaskCommit) bool { return known.Repository == repo && known.Hash == c.Hash }) {
				continue
			}
			if c.Patch, c.PatchTruncated, err = gitpatch.Read(ctx, wt, "show", "--format=", "--first-parent", c.Hash, "--"); err != nil {
				return nil, fmt.Errorf("read commit patch: %w", err)
			}
			c.Repository, c.Attempt, c.Landing, c.Turn = repo, task.ExecutionAttempt, len(task.Merges), max(turn, 1)
			// A rebase keeps who has made a commit, and when.
			if was := slices.IndexFunc(gone, func(was store.TaskCommit) bool {
				return was.Author == c.Author && was.AuthoredAt.Equal(c.AuthoredAt) && was.Subject == c.Subject
			}); was >= 0 {
				c.Turn = gone[was].Turn
			}
			commits = append(commits, c)
		}
	}
	return commits, nil
}

// commitsIn returns the commits that a working copy has on top of what the work builds on, the
// first one first and without their patches.
func commitsIn(ctx context.Context, code place.Place, task *store.Task, repo, wt string) ([]store.TaskCommit, error) {
	var base string
	var err error
	if !code.Copy(repo, task.WorktreePaths[repo]).Plain() {
		if base, err = computer.ForkPoint(ctx, task, repo); err != nil {
			return nil, fmt.Errorf("commit history merge base: %w", err)
		}
	} else {
		first, err := foldercopy.FirstCommits(ctx, wt)
		if err != nil {
			return nil, fmt.Errorf("commit history snapshot root: %w", err)
		}
		if len(first) > 1 {
			return nil, fmt.Errorf("commit history snapshot has multiple roots")
		}
		base = first[0]
	}
	head, err := gitref.Tip(ctx, wt, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("list task commits: %w", err)
	}
	if head == base {
		return nil, nil
	}
	list, err := gitpast.Ask(ctx, wt, "rev-list", "--reverse", "--format=%H%x00%s%x00%an%x00%aI", base+".."+head, "--")
	if err != nil {
		return nil, fmt.Errorf("list task commits: %w", err)
	}
	var commits []store.TaskCommit
	for line := range strings.Lines(list) {
		fields := strings.Split(strings.TrimSpace(line), "\x00")
		if len(fields) == 1 { // git puts a title above each
			continue
		}
		if len(fields) != 4 {
			return nil, fmt.Errorf("invalid commit metadata")
		}
		date, err := time.Parse(time.RFC3339, fields[3])
		if err != nil {
			return nil, fmt.Errorf("invalid commit date: %w", err)
		}
		commits = append(commits, store.TaskCommit{Hash: fields[0], Subject: fields[1], Author: fields[2], AuthoredAt: date})
	}
	return commits, nil
}

// split takes those commits out that belong to the present work in repo and are not in the
// history of its working copy any more. One that is there and not in found has reached the
// target already.
func split(ctx context.Context, task *store.Task, repo, wt string, commits, found []store.TaskCommit) (kept, gone []store.TaskCommit, err error) {
	for _, c := range commits {
		isPresent := c.Repository == repo && c.Attempt == task.ExecutionAttempt && c.Landing == len(task.Merges)
		if isPresent && !slices.ContainsFunc(found, func(f store.TaskCommit) bool { return f.Hash == c.Hash }) {
			has, err := hasCommit(ctx, wt, c.Hash)
			if err != nil {
				return nil, nil, err
			}
			if !has {
				gone = append(gone, c)
				continue
			}
		}
		kept = append(kept, c)
	}
	return kept, gone, nil
}

// hasCommit reports whether a commit is in the history of a working copy. Git may have
// deleted one that nothing leads to any more, and then does not know it at all.
func hasCommit(ctx context.Context, wt, hash string) (bool, error) {
	has, err := gitbranch.Has(ctx, wt, "HEAD", hash)
	if _, answered := errors.AsType[*exec.ExitError](err); answered && ctx.Err() == nil {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for a commit of the task: %w", err)
	}
	return has, nil
}

// captureTaskCommits saves the commits of a task as they are now, before its working copies
// go or its work is written anew.
func (r *Runner) captureTaskCommits(ctx context.Context, id uuid.UUID, turn int) error {
	s := r.taskStore(id)
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return err
	}
	saved, err := s.GetTaskCommits(id)
	if err != nil {
		return err
	}
	commits, err := commitsOf(ctx, r.place, task, turn, saved)
	if err != nil {
		return err
	}
	if slices.EqualFunc(saved, commits, func(a, b store.TaskCommit) bool { return a.Repository == b.Repository && a.Hash == b.Hash }) {
		return nil
	}
	if err := s.SaveTaskCommits(id, commits); err != nil {
		return fmt.Errorf("save commit history: %w", err)
	}
	return nil
}

// TaskCommits returns the commits of a task without saving them.
func TaskCommits(ctx context.Context, code place.Place, s *store.Store, id uuid.UUID) ([]store.TaskCommit, error) {
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	saved, err := s.GetTaskCommits(id)
	if err != nil {
		return nil, err
	}
	commits, err := commitsOf(ctx, code, task, task.Turns, saved)
	if err == nil {
		return commits, nil
	}
	// A task that ends takes its working copies along, perhaps while git reads
	// them. What it leaves was saved before.
	if now, readErr := s.GetTask(ctx, id); readErr == nil && ending(now.Status) {
		return s.GetTaskCommits(id)
	}
	return nil, err
}

// ending reports whether the working copies of a task with this status are
// being removed or are gone.
func ending(status store.TaskStatus) bool {
	return status == store.TaskStatusCommitting || status == store.TaskStatusDone || status == store.TaskStatusCancelled
}

// commitHistoryFailure is a task whose commits cannot be recorded. Its answer
// and its worktrees stay.
func commitHistoryFailure(err error) failure {
	return failure{err: err, text: "The commits of the task could not be recorded. The working copies are kept, so that you can retry it.", detail: err.Error(), keep: true}
}
