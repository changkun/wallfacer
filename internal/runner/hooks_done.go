// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/store"
)

// due is a hook with the folder that it runs for, which is empty for one that is about all of
// the work.
type due struct {
	hooks.Hook

	folder string
}

// mayChange reports whether an agent works on the files.
func (d due) mayChange() bool { return d.Kind() == hooks.Instruction && d.Changes }

// hooksOf returns what runs at a moment on the work of a task, for the folders that it has
// changed. Agents that change files come first and those that read come last, so that commands
// and readers see the files as they stay. A review is the last of them. It also runs when a rule
// asks for one, and not when the person has made an exception for the task. The error is a
// [*hookfile.Held] while the person has to answer to the file of one of the repositories.
func (r *Runner) hooksOf(ctx context.Context, task *store.Task, at hooks.Moment) ([]due, error) {
	h := r.homeOf(task.ID)
	var change, run, read, review []due
	asked := map[string]bool{string(hooks.Review): task.HasException(rules.RuleReview)} // several folders can have the same instruction
	wantsReview := at == hooks.Landing && task.WantsReview(r.rulesOf(task))
	changed := false
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		of, err := r.hooksFor(ctx, h, task, folder, at)
		if err == nil && len(of) == 0 && !wantsReview || !r.hasWork(ctx, task, folder) {
			continue
		}
		if err != nil {
			return nil, err
		}
		changed = true
		for _, hook := range of {
			switch {
			case hook.Kind() == hooks.Command:
				run = append(run, due{hook, folder})
			case asked[hook.Of()]:
			case hook.Changes:
				change = append(change, due{Hook: hook})
			case hook.Kind() == hooks.Review:
				review = append(review, due{Hook: hook})
			default:
				read = append(read, due{Hook: hook})
			}
			asked[hook.Of()] = true
		}
	}
	if wantsReview && changed && len(review) == 0 {
		hook, _ := hooks.ReviewIn(r.choicesOf(h).Hooks[at])
		review = append(review, due{Hook: hook})
	}
	return slices.Concat(change, run, read, review), nil
}

// hasWork reports whether a task has changed something in a folder. Where git cannot tell, it
// has, so that no hook is left out in silence.
func (r *Runner) hasWork(ctx context.Context, task *store.Task, folder string) bool {
	files, err := changedIn(ctx, task, folder)
	if err != nil {
		logger.Runner.Warn("a hook runs although it is not known whether files have changed", "task", task.ID, "folder", folder, "error", err)
	}
	return err != nil || len(files) > 0
}

// verdict is what the hooks have come to on work that was done. As an error it says what keeps
// the work from being ready.
type verdict struct {
	failures []string // in words for the agent
	// unchanged is how many of them the agent was told of before, and has left the files as they were.
	unchanged int
	open      bool // a hook has not passed, and nothing new is known about it
}

// holds reports whether the work is not ready.
func (v *verdict) holds() bool { return len(v.failures) > 0 || v.open }

func (v *verdict) Error() string {
	return fmt.Sprintf("%d hooks have failed", len(v.failures))
}

// atDone runs the hooks for the moment at which the agents are done. err is how the workflow has
// ended, and stays what it is unless the work is finished: then the error is a [*verdict] when a
// hook has not passed.
func (x *taskRun) atDone(ctx context.Context, err error) error {
	if err != nil || x.history != nil || x.broken != nil || x.shows.pauses != "" || x.isNeeded() {
		return err
	}
	return x.whileJoined(ctx, x.lookOver)
}

// byHooks is the part of a run without an agent of the task. The error is that of atDone.
func (x *taskRun) byHooks(ctx context.Context) error {
	switch {
	case x.task.IsPart(): // it was committed before the review began that goes on
		err := x.reviewPart(ctx)
		x.passed = err == nil
		return err
	case x.review == "":
		return x.atDone(ctx, nil)
	}
	return x.whileJoined(ctx, x.haveReviewed)
}

// haveReviewed has other agents review the work. The error is a [*verdict] unless it passes.
func (x *taskRun) haveReviewed(ctx context.Context) error {
	task, err := x.read()
	if err != nil {
		return err
	}
	hook, err := x.r.reviewBy(ctx, task, x.review)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, hook.Limit(hooks.Landing))
	defer cancel()
	end, err := x.r.review(ctx, x.taskRecord, task, hook, x.turns+1, x.meter)
	switch {
	case x.staysAsItIs():
		return errStopped
	case err != nil:
		return fmt.Errorf("review the work: %w", err)
	case end.Outcome == hooks.Failed:
		return &verdict{failures: []string{x.sayFailure(due{Hook: hook}, end)}}
	case end.Outcome != hooks.Passed:
		return &verdict{open: true}
	}
	return nil
}

// lookOver runs the hooks. The error is a [*verdict] unless all have passed, or a
// [*hookfile.Held].
func (x *taskRun) lookOver(ctx context.Context) error {
	if x.r.isStopped(x.id) {
		return nil
	}
	task, err := x.read()
	if err != nil {
		return err
	}
	all, err := x.r.hooksOf(ctx, task, hooks.Done)
	if err != nil {
		return err
	}
	x.forgetOthers(task, all)
	if len(all) > 0 {
		v, err := x.getReady(ctx)
		if err == nil && !v.holds() {
			v, err = x.judge(ctx, all)
		}
		if err != nil {
			return err
		}
		if v.holds() {
			return v
		}
	}
	if len(all) > 0 || task.HookRounds > 0 {
		x.hooksPassed()
	}
	return nil
}

// forgetOthers takes the runs off the task that are of none of these hooks.
func (x *taskRun) forgetOthers(task *store.Task, these []due) {
	if len(task.Hooks) == 0 {
		return
	}
	keep := make([]store.HookRun, len(these))
	for i, d := range these {
		keep[i] = hookRunOf(d.Hook, hooks.Done, d.folder, nil)
	}
	x.check("which hooks there are", x.store.KeepHooks(x.ctx, x.id, hooks.Done, keep))
}

// getReady runs the hooks that make the working copies ready again whose files the agent has
// changed, such as the list of packages. The error is that the task stays as it is.
func (x *taskRun) getReady(ctx context.Context) (*verdict, error) {
	err := making{taskRecord: x.taskRecord, r: x.r, tidy: x.takeBack, beside: io.Discard}.run(ctx)
	if x.staysAsItIs() {
		return nil, errStopped
	}
	failed, ok := errors.AsType[*notReady](err)
	_, held := errors.AsType[*hookfile.Held](err)
	switch {
	case held:
		return nil, err
	case err == nil:
		return &verdict{}, nil
	case ok && failed.Outcome == hooks.Failed:
		return &verdict{failures: []string{x.sayNotReady(failed)}}, nil
	case ctx.Err() == nil:
		x.note(err.Error())
	}
	return &verdict{open: true}, nil
}

// staysAsItIs reports whether the task was cancelled or the server ends, so that nothing
// follows from what its hooks come to.
func (x *taskRun) staysAsItIs() bool {
	return x.r.isCancelled(x.id) || x.r.shutdownCtx.Err() != nil
}

// judge runs the hooks one after the other, all of them unless somebody stops one. After those
// that change the work its own agent shows again what it had checked before, so that the others
// see the files as they stay. The error is that the task is cancelled or the server ends: then
// the task stays as it is.
func (x *taskRun) judge(ctx context.Context, all []due) (*verdict, error) {
	v := &verdict{}
	for i, d := range all {
		end, err := x.runDue(ctx, d)
		if x.staysAsItIs() {
			return nil, errStopped
		}
		switch {
		case err != nil:
			logger.Runner.Error("a hook could not run", "task", x.id, "hook", d.Label(), "error", err)
			v.open = true
		case end.Outcome == hooks.Stopped:
			return &verdict{open: true}, nil // the person takes over, whatever has failed before
		case end.Outcome == hooks.Failed && end.err != nil:
			v.failures = append(v.failures, x.sayFailure(d, end))
			if x.wasTold() && !end.before.IsZero() {
				v.unchanged++
			}
		case end.Outcome != hooks.Passed:
			v.open = true
		}
		if last := i+1 == len(all) || !all[i+1].mayChange(); !d.mayChange() || !last || v.holds() {
			continue
		}
		if err := x.askForEvidence(ctx, nil); x.staysAsItIs() {
			return nil, errStopped
		} else if err != nil || x.broken != nil {
			return &verdict{open: true}, nil
		}
	}
	return v, nil
}

// runDue runs a hook on the files as they are, unless it is known what it comes to. Then the end
// has no error, also when the hook has failed.
func (x *taskRun) runDue(ctx context.Context, d due) (hookEnd, error) {
	copies := x.worktrees
	if d.folder != "" {
		copies = map[string]string{d.folder: x.worktrees[d.folder]}
	}
	before := readTrees(ctx, x.r.place, copies)
	run := hookRunOf(d.Hook, hooks.Done, d.folder, before)
	task, err := x.read()
	if err != nil {
		return hookEnd{}, err
	}
	if how, known := x.knows(task, run); known {
		return hookEnd{Outcome: how}, nil
	}
	var end hookEnd
	if d.Kind() == hooks.Instruction {
		end, err = x.ask(ctx, task, d.Hook, run)
	} else {
		end, err = x.command(ctx, task, d, run)
	}
	end.before = failedBefore(task, run)
	return end, err
}

// knows returns what a hook has come to on the same files before. One that has failed runs again
// when the agent was told of it: it can have put right what is not among the files, such as a
// package that was missing.
func (x *taskRun) knows(task *store.Task, run store.HookRun) (hooks.Outcome, bool) {
	if x.again == run.Of || run.Trees == nil {
		return "", false
	}
	if task.HasPassed(run) {
		return hooks.Passed, true
	}
	last, ran := task.HookOn(run)
	return last.Outcome, ran && (last.Outcome == hooks.Impossible || last.Outcome == hooks.Failed && !x.wasTold())
}

// wasTold reports whether the agent works on what hooks had against its work.
func (x *taskRun) wasTold() bool {
	return slices.ContainsFunc(x.given, func(m store.Message) bool { return m.About == store.AboutCheck })
}

func (x *taskRun) command(ctx context.Context, task *store.Task, d due, run store.HookRun) (hookEnd, error) {
	base, err := computer.WorkBegins(ctx, task, d.folder)
	if err != nil {
		return hookEnd{}, err
	}
	home := x.r.homeOf(x.id)
	giveBack, err := x.r.hooking.place(ctx, func() int { return x.r.mostHooks(home) })
	if err != nil {
		return hookEnd{Outcome: hooks.Stopped}, nil
	}
	defer giveBack()
	defer x.span("hook", d.Label())()
	return x.r.keepHook(x.taskRecord, run, func(live io.Writer) hookEnd {
		ctx, cancel := context.WithTimeout(ctx, d.Limit(hooks.Done))
		defer cancel()
		end := x.r.execHook(ctx, d.Hook, hooks.Work{
			Task: x.id.String(), Moment: hooks.Done, Folder: d.folder, Copy: x.worktrees[d.folder], Base: base,
		}, live)
		end.Trees = x.hookChanged(d.Hook, run.Trees)
		return end
	})
}

// ask has an agent follow an instruction. What one has changed that should only read is undone.
func (x *taskRun) ask(ctx context.Context, task *store.Task, hook hooks.Hook, run store.HookRun) (hookEnd, error) {
	was, err := lookBefore(ctx, x.r.place, x.worktrees, run.Trees)
	if err != nil {
		return hookEnd{}, err
	}
	x.turns++
	i := &instruction{taskRecord: x.taskRecord, r: x.r, task: task, hook: hook, turn: x.turns, meter: x.meter}
	run.Answers = []store.HookAnswer{{Turn: i.turn}}
	return x.r.keepHook(x.taskRecord, run, func(live io.Writer) hookEnd {
		ctx, cancel := context.WithTimeout(ctx, hook.Limit(hooks.Done))
		defer cancel()
		end := i.follow(ctx, live)
		if !hook.Changes {
			if err := x.putBack(was); err != nil {
				logger.Runner.Error("what an agent has changed that should only read stays", "task", x.id, "error", err)
			}
			return end
		}
		x.history = x.keepCommits(i.turn)
		if end.Trees = x.hookChanged(hook, run.Trees); trees(end.Trees).differ(run.Trees) {
			x.othersChanged(end.Trees)
		}
		return end
	})
}

// hookChanged returns the files as a hook has left them. What it has changed is part of the work:
// the history names it, and nobody has judged the work as it is now.
func (x *taskRun) hookChanged(hook hooks.Hook, before trees) trees {
	copies := map[string]string{}
	for folder := range before {
		copies[folder] = x.worktrees[folder]
	}
	now := readTrees(x.ctx, x.r.place, copies)
	if !now.differ(before) {
		return now
	}
	var files []string
	for _, folder := range slices.Sorted(maps.Keys(now)) {
		changed, added, err := x.r.place.Copy(folder, copies[folder]).Differ(x.ctx, before[folder], now[folder])
		if err != nil {
			logger.Runner.Warn("the history names not all files that a hook has changed", "task", x.id, "folder", folder, "error", err)
		}
		files = append(append(files, changed...), added...)
	}
	slices.Sort(files)
	x.note(fmt.Sprintf("`%s` changed %s.", hook.Label(), few(files)))
	return now
}

// sayFailure is what the agent hears of a hook that has failed.
func (x *taskRun) sayFailure(d due, end hookEnd) string {
	folder := x.r.folderOf(x.id)
	if d.Kind() != hooks.Command {
		return folder.howToPutRight(d.Hook, end)
	}
	in := ""
	if len(x.worktrees) > 1 {
		in = " in " + x.worktrees[d.folder]
	}
	return fmt.Sprintf("`%s` fails%s (%v). %s", d.Line(), in, end.err, folder.howToRepeat(d.Hook, end.output()))
}

// holdFor has the task wait at a moment until its person has answered to the hooks of a
// repository.
func (x *taskRun) holdFor(held *hookfile.Held, at hooks.Moment) {
	x.note(held.Error())
	x.goOnWith(x.store.HoldForHooks(x.ctx, x.id, store.HeldHooks{Moment: at, Folder: held.File.Folder}))
}

// hooksFailed has the agent go on with what the hooks have against its work, or hands the work to
// its person.
func (x *taskRun) hooksFailed(v *verdict) {
	if len(v.failures) == 0 {
		x.check("that the work does not land", x.store.GiveUpLanding(x.ctx, x.id))
		x.wait()
		return
	}
	report := paragraphs(append([]string{"Your work was checked, and it does not pass. " + findOutWhy}, v.failures...)...)
	most := constants.MaxHookRounds
	if v.unchanged == len(v.failures) {
		most = 1 // it has found nothing to change, and does not the next time
	}
	x.waitAfter(x.store.EndHooksFailed(x.ctx, x.id, report, most))
}
