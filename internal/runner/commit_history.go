// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

func discoverTaskCommits(ctx context.Context, task *store.Task, turn int, saved []store.TaskCommit) ([]store.TaskCommit, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	known := make(map[string]bool, len(saved))
	for _, c := range saved {
		known[c.Repository+"\x00"+c.Hash] = true
	}
	commits := []store.TaskCommit{}
	for _, repo := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		wt := workcopy.At(task.WorktreePaths[repo])
		if _, err := os.Stat(wt); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		var base string
		if !isPlain(workcopy.Copy{Folder: repo, Dir: task.WorktreePaths[repo]}) {
			var err error
			if base, err = ForkPoint(ctx, task, repo); err != nil {
				return nil, fmt.Errorf("commit history merge base: %w", err)
			}
		} else {
			var err error
			base, err = cmdexec.Git(wt, "rev-list", "--max-parents=0", "HEAD").WithContext(ctx).Output()
			if err != nil {
				return nil, fmt.Errorf("commit history snapshot root: %w", err)
			}
			if strings.Contains(base, "\n") {
				return nil, fmt.Errorf("commit history snapshot has multiple roots")
			}
		}
		if head, err := gitref.Tip(ctx, wt, "HEAD"); err != nil {
			return nil, fmt.Errorf("list task commits: %w", err)
		} else if head == base {
			continue
		}
		list, err := cmdexec.Git(wt, "rev-list", "--reverse", "--format=%H%x00%s%x00%an%x00%aI", base+"..HEAD", "--").WithContext(ctx).Output()
		if err != nil {
			return nil, fmt.Errorf("list task commits: %w", err)
		}
		for line := range strings.Lines(list) {
			fields := strings.Split(strings.TrimSpace(line), "\x00")
			if len(fields) == 1 { // git puts a title above each
				continue
			}
			hash := fields[0]
			if known[repo+"\x00"+hash] {
				continue
			}
			if len(fields) != 4 {
				return nil, fmt.Errorf("invalid commit metadata")
			}
			date, err := time.Parse(time.RFC3339, fields[3])
			if err != nil {
				return nil, fmt.Errorf("invalid commit date: %w", err)
			}
			patch, cut, err := gitpatch.Read(ctx, wt, "show", "--format=", "--first-parent", hash, "--")
			if err != nil {
				return nil, fmt.Errorf("read commit patch: %w", err)
			}
			commits = append(commits, store.TaskCommit{Repository: repo, Hash: hash, Subject: fields[1], Author: fields[2], AuthoredAt: date, Attempt: task.ExecutionAttempt, Turn: max(turn, 1), Patch: patch, PatchTruncated: cut})
		}
	}
	return commits, nil
}

// captureTaskCommits saves the commits that are in the worktrees of a task and
// not on record yet.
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
	commits, err := discoverTaskCommits(ctx, task, turn, saved)
	if err != nil {
		return err
	}
	if err := s.AppendTaskCommits(id, commits); err != nil {
		return fmt.Errorf("save commit history: %w", err)
	}
	return nil
}

// TaskCommits adds read-only discovery to saved history while worktrees exist.
func TaskCommits(ctx context.Context, s *store.Store, id uuid.UUID) ([]store.TaskCommit, error) {
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	saved, err := s.GetTaskCommits(id)
	if err != nil {
		return nil, err
	}
	live, err := discoverTaskCommits(ctx, task, task.Turns, saved)
	if err == nil {
		return store.MergeTaskCommits(saved, live), nil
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
