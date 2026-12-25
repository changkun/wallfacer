// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"html"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
)

// UpdateTaskWorktrees updates the worktree paths and branch name for a task.
func (s *Store) UpdateTaskWorktrees(_ context.Context, id uuid.UUID, worktreePaths map[string]string, branchName string) error {
	return s.mutateTask(id, func(t *Task) error {
		// Clone the caller's map: the store owns task state and hands out deep
		// clones on read (maps.Clone), so storing the caller's map by reference
		// would let a later caller mutation race a concurrent reader.
		t.WorktreePaths = maps.Clone(worktreePaths)
		t.BranchName = branchName
		return nil
	})
}

// UpdateTaskCommitHashes stores the post-merge commit hash per repo path.
func (s *Store) UpdateTaskCommitHashes(_ context.Context, id uuid.UUID, hashes map[string]string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.CommitHashes = maps.Clone(hashes)
		return nil
	})
}

// UpdateTaskTestRun sets the IsTestRun flag and LastTestResult on a task atomically.
// Call with isTestRun=true and empty lastTestResult to mark the start of a test run;
// call with isTestRun=false and a verdict ("pass"/"fail"/"") when the test completes.
func (s *Store) UpdateTaskTestRun(_ context.Context, id uuid.UUID, isTestRun bool, lastTestResult string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.IsTestRun = isTestRun
		t.LastTestResult = lastTestResult
		if isTestRun || lastTestResult != "fail" {
			t.PendingTestFeedback = ""
		}
		if isTestRun {
			// Record the current turn count so we know which turn files belong to
			// the implementation phase vs the test phase.
			t.TestRunStartTurn = t.Turns
		}
		return nil
	})
}

// UpdateTaskPendingTestFeedback stores or clears the pending feedback message
// generated from the latest failed test run.
func (s *Store) UpdateTaskPendingTestFeedback(_ context.Context, id uuid.UUID, message string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.PendingTestFeedback = message
		return nil
	})
}

// IncrementTestFailCount atomically increments the consecutive test failure
// counter for a task. Called by the runner when a test verdict is "fail".
func (s *Store) IncrementTestFailCount(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		t.TestFailCount++
		return nil
	})
}

// ResetTestFailCount resets the consecutive test failure counter to zero.
// Called when the user manually provides feedback or when a test passes,
// so the auto-resume cycle can start fresh.
func (s *Store) ResetTestFailCount(_ context.Context, id uuid.UUID) error {
	return s.mutateTask(id, func(t *Task) error {
		t.TestFailCount = 0
		return nil
	})
}

// SetTaskFailureCategory sets the failure_category field on a task.
// It is called immediately after a TaskStatusFailed transition to record
// the machine-readable root cause. The field is persisted atomically so
// the UI can display and filter by it.
func (s *Store) SetTaskFailureCategory(_ context.Context, id uuid.UUID, cat FailureCategory) error {
	return s.mutateTask(id, func(t *Task) error {
		t.FailureCategory = cat
		return nil
	})
}

// UpdateTaskCommitMessage persists the generated git commit message from the commit pipeline.
func (s *Store) UpdateTaskCommitMessage(_ context.Context, id uuid.UUID, msg string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.CommitMessage = msg
		return nil
	})
}

// UpdateTaskSnapshotDiffs stores the pre-computed diffs for non-git workspaces.
// These diffs are captured from the snapshot git repo before the snapshot is
// extracted back to the original workspace directory.
func (s *Store) UpdateTaskSnapshotDiffs(_ context.Context, id uuid.UUID, diffs map[string]string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.SnapshotDiffs = maps.Clone(diffs)
		return nil
	})
}

// UpdateTaskBaseCommitHashes stores the default-branch HEAD captured before merge.
func (s *Store) UpdateTaskBaseCommitHashes(_ context.Context, id uuid.UUID, hashes map[string]string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.BaseCommitHashes = maps.Clone(hashes)
		return nil
	})
}

// SearchTasks returns the tasks that p may see and the text asks for, archived
// ones included, the last changed first and at most constants.MaxSearchResults.
// Each says where the first word of the text was found. A text that asks for
// nothing finds nothing.
func (s *Store) SearchTasks(_ context.Context, p *Principal, text string) ([]TaskSearchResult, error) {
	filter := parseTaskFilter(text)
	results := []TaskSearchResult{}
	if filter.empty() {
		return results, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for id, t := range s.tasks {
		if !p.Sees(t) {
			continue
		}
		if field, snippet, ok := filter.match(t, s.searchIndex[id]); ok {
			results = append(results, TaskSearchResult{Task: t, MatchedField: field, Snippet: snippet})
		}
	}
	slices.SortFunc(results, func(a, b TaskSearchResult) int { return placeInArchive(a.Task).compare(placeInArchive(b.Task)) })
	results = results[:min(len(results), constants.MaxSearchResults)]
	for i := range results {
		results[i].Task = copyTask(results[i].Task)
	}
	return results, nil
}

// findWord looks for a lower-case word in the texts of a task and at the start
// of its id. The snippet is taken from the text as it was written.
func findWord(t *Task, entry indexedTaskText, word string) (field, snippet string, ok bool) {
	for _, in := range []struct{ field, lower, original string }{
		{"title", entry.title, t.Title},
		{"prompt", entry.prompt, t.Prompt},
		{"tags", entry.tags, strings.Join(t.Tags, " ")},
		{"oversight", entry.oversight, entry.oversightRaw},
	} {
		if i := strings.Index(in.lower, word); i >= 0 {
			return in.field, buildSnippet(in.original, i, len(word)), true
		}
	}
	if id := t.ID.String(); strings.HasPrefix(id, word) {
		return "id", buildSnippet(id, 0, len(word)), true
	}
	return "", "", false
}

// buildSnippet returns an HTML-escaped substring of src centered on the match at
// [idx, idx+matchLen) with up to constants.SnippetPadding bytes of context on each side.
// Truncation points are adjusted to UTF-8 rune boundaries, and ellipsis markers
// are prepended/appended when the window is shorter than src.
func buildSnippet(src string, idx, matchLen int) string {
	idx = min(idx, len(src)) // the lower-case text it was found in may be longer
	start := idx - constants.SnippetPadding
	prefix := "…"
	if start <= 0 {
		start = 0
		prefix = ""
	}
	end := idx + matchLen + constants.SnippetPadding
	suffix := "…"
	if end >= len(src) {
		end = len(src)
		suffix = ""
	}
	// Align to UTF-8 rune boundaries so we don't split multi-byte characters
	// (e.g. CJK, emoji) at the snippet edges.
	for start > 0 && !utf8.RuneStart(src[start]) {
		start--
	}
	for end < len(src) && !utf8.RuneStart(src[end]) {
		end++
	}
	return html.EscapeString(prefix + src[start:end] + suffix)
}

// MarkTurnTruncated appends turn to the task's TruncatedTurns list, recording
// that the output file for that turn was truncated by the server-side size
// budget. It is called by SaveTurnOutput when truncation occurs.
func (s *Store) MarkTurnTruncated(_ context.Context, taskID uuid.UUID, turn int) error {
	return s.mutateTask(taskID, func(t *Task) error {
		t.TruncatedTurns = append(t.TruncatedTurns, turn)
		return nil
	})
}

// RecordFetchFailure sets LastFetchError and LastFetchErrorAt on a task to
// record the most recent git fetch failure. While a recent fetch failure is
// recorded the task is excluded from CommitsBehind checks and auto-submission
// until ClearFetchFailure is called or the failure timestamp becomes stale.
func (s *Store) RecordFetchFailure(_ context.Context, id uuid.UUID, msg string) error {
	return s.mutateTask(id, func(t *Task) error {
		now := time.Now()
		t.LastFetchError = msg
		t.LastFetchErrorAt = &now
		return nil
	})
}

// ClearFetchFailure clears a previously recorded fetch failure. Called after
// a successful git fetch so that CommitsBehind checks and auto-submission can
// proceed normally. It is a no-op (does not write to disk) when no failure
// is currently recorded.
func (s *Store) ClearFetchFailure(_ context.Context, id uuid.UUID) error {
	// Fast-path read lock: skip the write if no failure is recorded.
	// This avoids unnecessary disk writes on every successful fetch.
	s.mu.RLock()
	t, ok := s.tasks[id]
	if !ok || (t.LastFetchError == "" && t.LastFetchErrorAt == nil) {
		s.mu.RUnlock()
		return nil
	}
	s.mu.RUnlock()
	return s.mutateTask(id, func(t *Task) error {
		t.LastFetchError = ""
		t.LastFetchErrorAt = nil
		return nil
	})
}

// clampTimeout ensures timeout stays in [1, 1440] minutes with a default of 60.
func clampTimeout(v int) int {
	if v <= 0 {
		return 60
	}
	if v > 1440 {
		return 1440
	}
	return v
}
