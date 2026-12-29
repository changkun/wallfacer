// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// repairsItself reports whether an agent is told by itself that checks have failed.
func (b *Board) repairsItself() bool { return b.repairs.Load() && b.lets("repair") }

// revisesItself reports whether an agent is told by itself what reviewers have written.
func (b *Board) revisesItself() bool { return b.revises.Load() && b.lets("revise") }

// startHostWatcher looks at regular intervals at what the hosts of the repositories
// say about the work of the tasks.
func (b *Board) startHostWatcher(ctx context.Context) {
	b.startWatcher(ctx, "host", watcher.Config{Interval: constants.HostInterval, Init: b.lookAtHost, Action: b.lookAtHost})
}

// lookAtHost follows the work that is in pull requests, whatever the switches say:
// it was accepted. It tells the person when a branch begins to fail, if they want to
// know. As far as the switches allow it, it also does by itself what a person
// does with "Fix it" and "Send to the agent". It leaves to the person what others
// have caused or written: a branch that fails without a task as a possible reason,
// and the reviews of strangers, whose text could tell the agent to do anything.
func (b *Board) lookAtHost(ctx context.Context) {
	if b.github == nil {
		return
	}
	tells := !b.breakers["host"].isOpen()
	repairs, revises := tells && b.repairsItself(), tells && b.revisesItself()
	follows := b.followsFailures()
	for _, folder := range b.Folders() {
		if !repairs && !revises && !follows && !hasOpenPull(b.store.ListTasks(ctx, false), folder) {
			continue
		}
		if remote := b.remoteOf(folder); remote != nil {
			b.lookAtRepository(ctx, shipping.Place{Repo: remote.Repo, Branch: shipping.BranchOf(ctx, folder)}, folder, repairs, revises)
		}
	}
}

func (b *Board) lookAtRepository(ctx context.Context, place shipping.Place, folder string, repairs, revises bool) {
	b.telling.Lock()
	defer b.telling.Unlock()
	tasks := b.store.ListTasks(ctx, true)
	broken, fails := b.brokenBranch(ctx, place, folder, tasks)
	if b.followsFailures() {
		b.tellOfFailure(ctx, folder, broken, fails)
	}
	// The pull request of a task that is somebody else's now is theirs too.
	mine := slices.DeleteFunc(slices.Clone(tasks), func(t store.Task) bool { return t.HasLeft() })
	b.followPulls(ctx, []shipping.Source{broken.source}, mine)
	b.mergePulls(ctx, place, broken.source, mine)
	if fails && repairs {
		b.repairByItself(ctx, broken, tasks)
	}
	for _, pull := range broken.source.Known.State.Pulls {
		if task, ok := taskOf(mine, folder, pull); ok {
			_, refused := b.tellOf(ctx, place, newsAllowed(pull, repairs, revises), task, store.FromWallfacer)
			b.afterTelling(ctx, task.ID, refused)
		}
	}
}

// newsAllowed returns the pull request without what the agent is not told by
// itself.
func newsAllowed(p github.Pull, repairs, revises bool) github.Pull {
	if !repairs {
		p.Checks, p.Conflict = github.Checks{}, false
	}
	p.Reviews = slices.DeleteFunc(slices.Clone(p.Reviews), func(r github.ReviewMark) bool { return !revises || !r.Known })
	return p
}

// repairByItself does so once for each failure. When a repair did not help, a
// person decides what is next.
func (b *Board) repairByItself(ctx context.Context, broken brokenBranch, tasks []store.Task) {
	news := shipping.NewsOfFailure(broken.failure)
	if len(broken.note.Tasks) == 0 || slices.ContainsFunc(tasks, func(t store.Task) bool { return slices.Contains(t.Told, news) }) {
		return
	}
	// The new task belongs to whom the work belongs to.
	reason := broken.note.Tasks[0].ID
	var owner store.TaskCreateOptions
	if i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.ID == reason }); i >= 0 {
		owner.CreatedBy, owner.OrgID, owner.Project = tasks[i].CreatedBy, tasks[i].OrgID, b.projectAfter(tasks[i].Project)
	}
	_, _, refused := b.repair(ctx, broken, store.FromWallfacer, owner)
	b.afterTelling(ctx, reason, refused)
}

// afterTelling pauses the watcher when an agent could not be told. That there was
// nothing to say, or nobody who listens, is as it should be.
func (b *Board) afterTelling(ctx context.Context, id uuid.UUID, refused *refusal) {
	switch {
	case refused == nil:
		b.breakers["host"].recordSuccess()
		b.incAutoimplementAction("host", "told")
	case refused.failure != failNothingToTell && refused.failure != failTaskReadsNothing:
		logger.Handler.WarnContext(ctx, "an agent was not told what the host says", "task", id, "error", refused.cause)
		b.breakers["host"].recordFailure(&id, refused.failure.Message())
	}
}
