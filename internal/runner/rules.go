// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"fmt"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitorigin"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// Computer returns what decides which models agents can use, as the settings are now. For
// work in some folders it has only the accounts that the organization lets read them.
func (r *Runner) Computer(folders ...string) harness.Computer {
	c := r.settings().Computer()
	c.Only = r.rules.Of(folders...).Accounts
	return c
}

// computerFor is Computer for the work on a task.
func (r *Runner) computerFor(task *store.Task) harness.Computer {
	return r.Computer(task.Folders(r.homeOf(task.ID).folders)...)
}

// rulesOf returns the rules that hold for a task.
func (r *Runner) rulesOf(task *store.Task) rules.Rules {
	return task.Under(r.rules, r.homeOf(task.ID).folders)
}

// foldersOf returns those that a task works in, or the folders of its workspace when it is
// gone.
func (r *Runner) foldersOf(t taskRecord) []string {
	folders := r.homeOf(t.id).folders
	if task, err := t.read(); err == nil {
		folders = task.Folders(folders)
	}
	return folders
}

// wantReview hands work to its person that agents have to look at before it lands. What is
// in a pull request already is looked at there.
func (l *landing) wantReview(task *store.Task) error {
	if l.onHost || !task.LacksReview(l.r.rulesOf(task), !task.Landing.ByAutomation) {
		return nil
	}
	return forPerson(store.ProblemReview, nil, "%s requires a review by an agent before the merge. Start a review, then accept the work again.",
		l.r.rules.From(task.Folders(l.home.folders)...).Organization)
}

// tellInstead says that an account does the work of a task in the place of the one that was
// chosen for it, when that is new.
func (r *Runner) tellInstead(t taskRecord, task *store.Task, on harness.Pick) {
	chosen := cmp.Or(ownChoice(task), r.settings().ChoiceFor(activityImplementation))
	from, instead := r.computerFor(task).Instead(chosen)
	if !instead || task.Environment != nil && task.Environment.Sandbox == on.Harness {
		return
	}
	t.note(fmt.Sprintf("The rules of %[2]s do not allow %[1]s for this code. %[3]s is used instead.",
		from.Label, r.rules.From(task.Folders(r.homeOf(task.ID).folders)...).Organization, on.Harness.Provider().Label))
}

// LandsBy returns how the work of a task in a folder gets to others: as it was chosen for the
// workspace, unless a rule of the organization says otherwise, and by a pull request when a
// person wants one for the task.
func LandsBy(ctx context.Context, book *rules.Book, choices workspace.Workspace, task *store.Task, folder string) shipchoice.Land {
	way := workspaceWay(ctx, book, choices, task, folder)
	if task.WantsPull(folder) && !way.ByPull() {
		return shipchoice.LandPull // which no rule is against: others see the work first
	}
	return way
}

// workspaceWay is LandsBy without what is wanted for the task. A repository without a remote
// has nobody to publish to.
func workspaceWay(ctx context.Context, book *rules.Book, choices workspace.Workspace, task *store.Task, folder string) shipchoice.Land {
	chosen := choices.ShippingFor(folder).Land
	if chosen == shipchoice.LandHere || !gitorigin.IsSet(ctx, folder) {
		return shipchoice.LandHere
	}
	target, err := Target(ctx, task, folder)
	if err != nil {
		logger.Runner.Warn("work lands as it was chosen: its branch is not known", "task", task.ID, "folder", folder, "error", err)
		return chosen
	}
	return book.Way(folder, chosen, task.Exceptions, func() bool { return gitbranch.IsMain(ctx, folder, target) })
}

// wayOf is LandsBy with what is chosen for the workspace of the task.
func (r *Runner) wayOf(ctx context.Context, h home, task *store.Task, folder string) shipchoice.Land {
	return LandsBy(ctx, r.rules, r.choicesOf(h), task, folder)
}
