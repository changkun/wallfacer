// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"latere.ai/x/wallfacer/internal/hooks"
)

// passPart has the work of a part that its agent has finished stand up to what is asked of it. err
// is how the workflow has ended, and stays what it is unless the work is finished. What a part has
// changed is committed and reviewed. An answer is judged by the lead, who has asked for it.
func (x *taskRun) passPart(ctx context.Context, err error) error {
	if err != nil || x.history != nil || x.broken != nil || x.shows.pauses != "" || x.isNeeded() {
		return err
	}
	if !x.onlyReads() {
		if err := x.commitPart(ctx); err != nil {
			return err
		}
		if err := x.reviewPart(ctx); err != nil {
			return err
		}
	}
	x.passed = true
	return nil
}

// commitPart commits what the agent of a part has changed, which is what gets merged. When that is
// not possible, the agent is told why and works again.
func (x *taskRun) commitPart(ctx context.Context) error {
	for try := 1; ; try++ {
		wrong, err := x.commit(ctx, "Your part is merged from its last commit, but %s")
		if err != nil || wrong == "" {
			return err
		}
		if try == mostTries {
			return &stuck{fmt.Sprintf("The work could not be committed %d times in a row.", try), wrong}
		}
		if err := x.workAgain(ctx, wrong); err != nil {
			return err
		}
	}
}

// commit commits what the agents of the run have changed. wrong is what they have to do before
// that is possible, in the place of the verb of say.
func (x *taskRun) commit(ctx context.Context, say string) (wrong string, err error) {
	defer x.r.copies.Lock(x.id)()
	task, err := x.read()
	if err != nil {
		return "", err
	}
	err = x.r.commitAll(ctx, task, "")
	if first, ok := errors.AsType[*unready](err); ok {
		x.note(first.note)
		return fmt.Sprintf(say, first.text), nil
	}
	if err != nil {
		return "", err
	}
	x.shows.heads = readHeads(ctx, x.r.place, x.worktrees)
	return "", nil
}

// reviewPart has other agents look at what a part has changed, if it has changed anything since
// they did. The error is a [*verdict] unless it passes.
func (x *taskRun) reviewPart(ctx context.Context) error {
	task, err := x.read()
	if err != nil {
		return err
	}
	changed := false
	for folder := range task.WorktreePaths {
		changed = changed || x.r.hasWork(ctx, task, folder)
	}
	by := hooks.Hook{Review: cmp.Or(task.Part.Review, hooks.OneReviewer)}
	if !changed || task.HasPassed(hookRunOf(by, hooks.Landing, "", readTrees(ctx, x.r.place, task.WorktreePaths))) {
		return nil
	}
	x.review = by.Review
	if err := x.whileJoined(ctx, x.haveReviewed); err != nil {
		return err
	}
	x.hooksPassed()
	return nil
}
