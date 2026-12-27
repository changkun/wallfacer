// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"fmt"

	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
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

// heldBy returns why no agent may work on a task at present, or nil when one may.
func (r *Runner) heldBy(task *store.Task) *store.Held {
	return task.HeldBy(r.rules, r.homeOf(task.ID).folders)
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

// isHeld has a task wait that no agent may work on, and reports whether it does.
func (r *Runner) isHeld(t taskRecord) bool {
	task, err := t.read()
	if err != nil {
		return false // the run finds that out too
	}
	held := r.heldBy(task)
	switch {
	case held != nil:
		t.hold(*held)
		return true
	case task.Held != nil:
		t.release()
	}
	return false
}

func (t taskRecord) hold(why store.Held) {
	t.event(store.EventTypeSystem, map[string]string{"result": why.Text})
	t.check("that a rule holds the task", t.store.Hold(t.ctx, t.id, why))
}

func (t taskRecord) release() {
	t.check("that no rule holds the task", t.store.Release(t.ctx, t.id))
}

// RulesChanged releases the tasks that the rules as they are now do not hold any more. Those
// that were told something then go on with it.
func (r *Runner) RulesChanged(ctx context.Context) {
	for _, h := range r.homes() {
		for _, task := range h.store.ListTasks(ctx, false) {
			if task.Held != nil && r.heldBy(&task) == nil {
				r.recordIn(h.store, task.ID).release()
			}
		}
	}
}

// wantReview hands work to its person that agents have to look at before it lands. What is
// in a pull request already is looked at there.
func (l *landing) wantReview(task *store.Task) error {
	if l.onHost || !task.LacksReview(l.r.rulesOf(task), !task.Landing.ByAutomation) {
		return nil
	}
	return forPerson(store.ProblemReview, nil, "In %s agents look at work before it lands. Have it reviewed, and accept it again.", l.r.rules.Given().Organization)
}

// tellInstead says that an account does the work of a task in the place of the one that was
// chosen for it, when that is new.
func (r *Runner) tellInstead(t taskRecord, task *store.Task, on harness.Pick) {
	chosen := cmp.Or(ownChoice(task), r.settings().ChoiceFor(activityImplementation), r.settings().Computer().Default)
	from, instead := r.computerFor(task).Instead(chosen)
	if !instead || task.Environment != nil && task.Environment.Sandbox == on.Harness {
		return
	}
	t.note(fmt.Sprintf("%s was chosen, but in %s it may not read this code. %s does the work.",
		from.Label, r.rules.Given().Organization, on.Harness.Provider().Label))
}

// LandsBy returns how the work of a task in a folder gets to others: as it was chosen, unless
// a rule of the organization says otherwise. A repository without a remote has nobody to
// publish to.
func LandsBy(ctx context.Context, book *rules.Book, choices workspace.Workspace, task *store.Task, folder string) shipchoice.Land {
	chosen := choices.ShippingFor(folder).Land
	if chosen == shipchoice.LandHere || !gitutil.HasOriginRemote(folder) {
		return shipchoice.LandHere
	}
	target, err := Target(task, folder)
	if err != nil {
		logger.Runner.Warn("work lands as it was chosen: its branch is not known", "task", task.ID, "folder", folder, "error", err)
		return chosen
	}
	return book.Way(folder, gitbranch.Upstream(ctx, folder, target), chosen, task.Exceptions)
}

// wayOf is LandsBy with what is chosen for the workspace of the task.
func (r *Runner) wayOf(ctx context.Context, h home, task *store.Task, folder string) shipchoice.Land {
	return LandsBy(ctx, r.rules, r.choicesOf(h), task, folder)
}
