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
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// commitsOf returns the commits of a task as they are now: those of earlier attempts and of
// work that has landed before as they were saved, and those of the present work as its working
// copies have them. A rebase or an amend writes a commit anew, so what it has replaced goes.
func commitsOf(ctx context.Context, task *store.Task, turn int, saved []store.TaskCommit) ([]store.TaskCommit, error) {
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
		found, err := commitsIn(ctx, task, repo, wt)
		if err != nil {
			return nil, err
		}
		var gone []store.TaskCommit
		if commits, gone, err = split(ctx, task, repo, wt, commits, found); err != nil {
			return nil, err
		}
		for _, hash := range found {
			if slices.ContainsFunc(commits, func(c store.TaskCommit) bool { return c.Repository == repo && c.Hash == hash }) {
				continue
			}
			c, err := readCommit(ctx, wt, hash)
			if err != nil {
				return nil, err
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

// commitsIn returns the hashes of the commits that a working copy has on top of what the
// work builds on, the first one first.
func commitsIn(ctx context.Context, task *store.Task, repo, wt string) ([]string, error) {
	var base string
	var err error
	if isRepository(repo) {
		if base, err = ForkPoint(ctx, task, repo); err != nil {
			return nil, fmt.Errorf("commit history merge base: %w", err)
		}
	} else {
		if base, err = cmdexec.Git(wt, "rev-list", "--max-parents=0", "HEAD").WithContext(ctx).Output(); err != nil {
			return nil, fmt.Errorf("commit history snapshot root: %w", err)
		}
		if strings.Contains(base, "\n") {
			return nil, fmt.Errorf("commit history snapshot has multiple roots")
		}
	}
	hashes, err := cmdexec.Git(wt, "rev-list", "--reverse", base+"..HEAD", "--").WithContext(ctx).Output()
	if err != nil {
		return nil, fmt.Errorf("list task commits: %w", err)
	}
	return strings.Fields(hashes), nil
}

// split takes those commits out that belong to the present work in repo and are not in the
// history of its working copy any more. One that is there and not in found has reached the
// target already.
func split(ctx context.Context, task *store.Task, repo, wt string, commits []store.TaskCommit, found []string) (kept, gone []store.TaskCommit, err error) {
	for _, c := range commits {
		isPresent := c.Repository == repo && c.Attempt == task.ExecutionAttempt && c.Landing == len(task.Merges)
		if isPresent && !slices.Contains(found, c.Hash) {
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
	err := cmdexec.Git(wt, "merge-base", "--is-ancestor", hash, "HEAD").WithContext(ctx).Run()
	if _, answered := errors.AsType[*exec.ExitError](err); answered && ctx.Err() == nil {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for a commit of the task: %w", err)
	}
	return true, nil
}

func readCommit(ctx context.Context, wt, hash string) (store.TaskCommit, error) {
	metadata, err := cmdexec.Git(wt, "show", "-s", "--format=%s%x00%an%x00%aI", hash, "--").WithContext(ctx).Output()
	if err != nil {
		return store.TaskCommit{}, fmt.Errorf("read commit metadata: %w", err)
	}
	fields := strings.Split(metadata, "\x00")
	if len(fields) != 3 {
		return store.TaskCommit{}, fmt.Errorf("invalid commit metadata")
	}
	date, err := time.Parse(time.RFC3339, fields[2])
	if err != nil {
		return store.TaskCommit{}, fmt.Errorf("invalid commit date: %w", err)
	}
	patch, cut, err := gitpatch.Read(ctx, wt, "show", "--format=", "--first-parent", hash, "--")
	if err != nil {
		return store.TaskCommit{}, fmt.Errorf("read commit patch: %w", err)
	}
	return store.TaskCommit{Hash: hash, Subject: fields[0], Author: fields[1], AuthoredAt: date, Patch: patch, PatchTruncated: cut}, nil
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
	commits, err := commitsOf(ctx, task, turn, saved)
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
func TaskCommits(ctx context.Context, s *store.Store, id uuid.UUID) ([]store.TaskCommit, error) {
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	saved, err := s.GetTaskCommits(id)
	if err != nil {
		return nil, err
	}
	commits, err := commitsOf(ctx, task, task.Turns, saved)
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
	return failure{err: err, text: commitHistoryText(err), keep: true}
}

func commitHistoryText(err error) string {
	return "Could not preserve task commit history; worktrees were kept for retry. " + err.Error()
}
