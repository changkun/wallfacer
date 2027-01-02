// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// A tracker that does not read the commits has to be told that the work on an issue is done.
// What there is to tell is kept with the tasks: a task that has landed says that its issue is
// still open until it has an outcome. So nothing is lost when the server stops or the tracker
// cannot be reached, and it is told once for each landing.

// issueTakes is how long after a landing a board stays open for the issue. After that it is
// looked for again when somebody opens the workspace.
const issueTakes = 24 * time.Hour

func (b *Board) startIssueWatcher(ctx context.Context) {
	b.startWatcher(ctx, "issues", watcher.Config{Interval: constants.IssueInterval, Init: b.closeIssues, Action: b.closeIssues})
}

// waitsForIssue reports whether the issue of a task that has just landed is still to be
// closed.
func waitsForIssue(t *store.Task) bool {
	return t.LeavesIssueOpen() && !t.HasLeft() && time.Since(t.Merges[len(t.Merges)-1].At) < issueTakes
}

// closeIssues closes the issues of the tasks whose work others have by now, in each tracker
// that has to be told.
func (b *Board) closeIssues(ctx context.Context) {
	for _, place := range b.IssuePlaces() {
		closer, ok := place.Tracker.(issues.Closer)
		if !ok {
			continue
		}
		for _, t := range b.Store.ListTasksByStatus(ctx, store.TaskStatusDone) {
			if t.About.KeptIn() == place.Name && t.LeavesIssueOpen() && !t.HasLeft() && shipping.IsOnDefaultBranches(ctx, b.place, &t) {
				b.closeIssue(ctx, place, closer, &t)
			}
		}
	}
}

// closeIssue closes the issue of a task, and tells in the task what came of it. While the
// tracker may still do it nothing is told, and the next look asks again.
func (b *Board) closeIssue(ctx context.Context, place IssuePlace, closer issues.Closer, t *store.Task) {
	err := closer.Close(ctx, issues.Ref{Source: t.About.Source, ID: t.About.ID})
	if err != nil && !isRefusedForGood(err) {
		logger.Core.WarnContext(ctx, "the issue of a task could not be closed, and is tried again", "task", t.ID, "error", err)
		return
	}
	outcome, said := store.IssueOutcome{At: time.Now()}, fmt.Sprintf("The issue %s was closed", t.About.ID)
	if err != nil {
		outcome.Problem = place.Failure(err).Message()
		said = sentence.All(fmt.Sprintf("The issue %s was not closed.", t.About.ID), outcome.Problem)
	}
	if err = b.Store.SetIssueOutcome(ctx, t.ID, len(t.Merges), outcome); err != nil {
		logger.Core.WarnContext(ctx, "it is not stored what became of the issue of a task, and it is closed again", "task", t.ID, "error", err)
		return
	}
	b.InsertEventOrLog(ctx, b.Store, t.ID, store.EventTypeSystem, map[string]string{"result": said})
}

// isRefusedForGood reports whether asking a tracker again would not help before a person has
// done something about it.
func isRefusedForGood(err error) bool {
	return slices.ContainsFunc([]error{issues.ErrNotConnected, issues.ErrEnded, issues.ErrForbidden, issues.ErrNotFound, issues.ErrRefused},
		func(kind error) bool { return errors.Is(err, kind) })
}
