// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// commitsOf returns the commits of a task as they are now: those of earlier attempts and of
// work that has landed before as they were saved, and those of the present work as its working
// copies have them. A rebase or an amend writes a commit anew, so what it has replaced goes.
func commitsOf(ctx context.Context, code place.Place, task *store.Task, turn int, saved []store.TaskCommit) ([]store.TaskCommit, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	commits := slices.Clone(saved)
	work := code.Work(task)
	for _, repo := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		var known []string
		for _, c := range commits {
			if c.Repository == repo {
				known = append(known, c.Hash)
			}
		}
		found, err := work.Commits(ctx, repo, known...)
		if errors.Is(err, place.ErrLost) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var gone []store.TaskCommit
		if commits, gone, err = split(ctx, work, task, repo, commits, found); err != nil {
			return nil, err
		}
		for _, f := range found {
			if slices.Contains(known, f.Hash) {
				continue
			}
			c := store.TaskCommit{Hash: f.Hash, Subject: f.Subject, Author: f.Author, AuthoredAt: f.At, Patch: f.Patch, PatchTruncated: f.Cut}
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

// split takes those commits out that belong to the present work in repo and are not in the
// history of its working copy any more. One that is there and not in found has reached the
// target already.
func split(ctx context.Context, work place.Work, task *store.Task, repo string, commits []store.TaskCommit, found []place.TaskCommit) (kept, gone []store.TaskCommit, err error) {
	isPresent := func(c store.TaskCommit) bool {
		return c.Repository == repo && c.Attempt == task.ExecutionAttempt && c.Landing == len(task.Merges)
	}
	var missing []string
	for _, c := range commits {
		if isPresent(c) && !slices.ContainsFunc(found, func(f place.TaskCommit) bool { return f.Hash == c.Hash }) {
			missing = append(missing, c.Hash)
		}
	}
	replaced, err := work.Replaced(ctx, repo, missing...)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range commits {
		if isPresent(c) && slices.Contains(replaced, c.Hash) {
			gone = append(gone, c)
		} else {
			kept = append(kept, c)
		}
	}
	return kept, gone, nil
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
