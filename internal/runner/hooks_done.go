// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
)

// due is a hook with the folder that it runs for, which is empty for one that is about all of
// the work.
type due struct {
	hooks.Hook

	folder string
}

// hooksOf returns what runs at a moment on the work of a task, for the folders that it has
// changed. Agents that change files come first and those that read come last, so that commands
// and readers see the files as they stay.
func (r *Runner) hooksOf(ctx context.Context, task *store.Task, at hooks.Moment) []due {
	set := r.choicesOf(r.homeOf(task.ID))
	var change, run, read []due
	asked := map[string]bool{} // several folders can have the same instruction
	for _, folder := range slices.Sorted(maps.Keys(task.WorktreePaths)) {
		of := set.HooksAt(folder, at)
		if len(of) == 0 || !r.hasWork(ctx, task, folder) {
			continue
		}
		for _, hook := range of {
			switch {
			case hook.Kind() == hooks.Command:
				run = append(run, due{hook, folder})
			case asked[hook.Of()]:
			case hook.Changes:
				change = append(change, due{Hook: hook})
			default:
				read = append(read, due{Hook: hook})
			}
			asked[hook.Of()] = true
		}
	}
	return slices.Concat(change, run, read)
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
	failures []string // that nobody has heard of, in words for the agent
	open     bool     // a hook has not passed, and nothing new is known about it
}

func (v *verdict) Error() string {
	return fmt.Sprintf("%d hooks have failed", len(v.failures))
}

// atDone runs the hooks for the moment at which the agents are done. err is how the workflow has
// ended, and stays what it is unless the work is finished: then the error is a [*verdict] when a
// hook has not passed.
func (x *taskRun) atDone(ctx context.Context, err error) error {
	if err != nil || x.history != nil || x.broken != nil || x.shows.pauses || x.isNeeded() {
		return err
	}
	// While hooks run, whoever stops the agents of the task stops them.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_, leave := x.r.working.join(x.id, &workingAgent{stop: cancel})
	defer leave()
	if x.r.isStopped(x.id) {
		return nil
	}

	task, err := x.read()
	if err != nil {
		return err
	}
	all := x.r.hooksOf(ctx, task, hooks.Done)
	x.forgetOthers(task, all)
	v, err := x.judge(ctx, all)
	switch {
	case err != nil:
		return err
	case len(v.failures) > 0 || v.open:
		return v
	case len(all) > 0 || task.HookRounds > 0:
		x.check("that the hooks have passed", x.store.HooksPassed(x.ctx, x.id))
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

// judge runs the hooks one after the other, all of them unless somebody stops one. The error is
// that the task is cancelled or the server ends: then the task stays as it is.
func (x *taskRun) judge(ctx context.Context, all []due) (*verdict, error) {
	v := &verdict{}
	for _, d := range all {
		end, err := x.runDue(ctx, d)
		if x.r.isCancelled(x.id) || x.r.shutdownCtx.Err() != nil {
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
		case end.Outcome != hooks.Passed:
			v.open = true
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
	before := readTrees(ctx, copies)
	run := hookRunOf(d.Hook, hooks.Done, d.folder, before)
	task, err := x.read()
	if err != nil {
		return hookEnd{}, err
	}
	if how, known := x.knows(task, run); known {
		return hookEnd{HookEnd: store.HookEnd{Outcome: how}}, nil
	}
	if d.Kind() == hooks.Instruction {
		return x.ask(ctx, task, d.Hook, run)
	}
	return x.command(ctx, task, d, run)
}

// knows returns what a hook has come to on the same files before. One that has failed runs again
// when the agent was told of it: it can have put right what is not among the files, such as a
// package that was missing.
func (x *taskRun) knows(task *store.Task, run store.HookRun) (hooks.Outcome, bool) {
	if x.anew || run.Trees == nil {
		return "", false
	}
	if task.HasPassed(run) {
		return hooks.Passed, true
	}
	last, ran := task.HookOn(run)
	told := slices.ContainsFunc(x.given, func(m store.Message) bool { return m.About == store.AboutCheck })
	return last.Outcome, ran && (last.Outcome == hooks.Impossible || last.Outcome == hooks.Failed && !told)
}

func (x *taskRun) command(ctx context.Context, task *store.Task, d due, run store.HookRun) (hookEnd, error) {
	base, err := WorkBegins(ctx, task, d.folder)
	if err != nil {
		return hookEnd{}, err
	}
	home := x.r.homeOf(x.id)
	giveBack, err := x.r.hooking.place(ctx, func() int { return x.r.mostHooks(home) })
	if err != nil {
		return hookEnd{HookEnd: store.HookEnd{Outcome: hooks.Stopped}}, nil
	}
	defer giveBack()
	return x.r.keepHook(x.taskRecord, run, func(live io.Writer) hookEnd {
		ctx, cancel := context.WithTimeout(ctx, d.Limit(hooks.Done))
		defer cancel()
		end := execHook(ctx, d.Hook, hooks.Work{
			Task: x.id.String(), Moment: hooks.Done, Folder: d.folder, Copy: x.worktrees[d.folder], Base: base,
		}, live)
		end.Trees = x.hookChanged(d.Hook, run.Trees)
		return end
	})
}

// ask has an agent follow an instruction. What one has changed that should only read is undone.
func (x *taskRun) ask(ctx context.Context, task *store.Task, hook hooks.Hook, run store.HookRun) (hookEnd, error) {
	was, err := lookBefore(ctx, x.worktrees, run.Trees)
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
			if err := was.putBack(x.ctx); err != nil {
				logger.Runner.Error("what an agent has changed that should only read stays", "task", x.id, "error", err)
			}
			return end
		}
		x.history = x.keepCommits(i.turn)
		if end.Trees = x.hookChanged(hook, run.Trees); trees(end.Trees).differ(run.Trees) {
			x.evidenceIsOld()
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
	now := readTrees(x.ctx, copies)
	if !now.differ(before) {
		return now
	}
	var files []string
	for _, folder := range slices.Sorted(maps.Keys(now)) {
		out, err := cmdexec.Git(copies[folder], "diff", "--name-only", "--no-renames", "-z", before[folder], now[folder]).WithContext(x.ctx).Output()
		if err != nil {
			logger.Runner.Warn("the history names not all files that a hook has changed", "task", x.id, "folder", folder, "error", err)
		}
		files = append(files, strings.FieldsFunc(out, func(r rune) bool { return r == 0 })...)
	}
	x.note(fmt.Sprintf("`%s` changed %s.", hook.Label(), few(files)))
	if x.judged != nil {
		x.workChanged()
		x.judged = nil
	}
	return now
}

// sayFailure is what the agent hears of a hook that has failed.
func (x *taskRun) sayFailure(d due, end hookEnd) string {
	folder := x.r.folderOf(x.id)
	if d.Kind() == hooks.Instruction {
		return folder.howToPutRight(d.Hook, end.output())
	}
	in := ""
	if len(x.worktrees) > 1 {
		in = " in " + x.worktrees[d.folder]
	}
	return fmt.Sprintf("`%s` fails%s (%v). %s", d.Line(), in, end.err, folder.howToRepeat(d.Hook, end.output()))
}

// hooksFailed has the agent go on with what the hooks have against its work, or hands the work to
// its person.
func (x *taskRun) hooksFailed(v *verdict) {
	if len(v.failures) == 0 {
		x.check("that the work does not land", x.store.GiveUpLanding(x.ctx, x.id))
		x.wait()
		return
	}
	report := paragraphs(append([]string{"Your work was checked, and it does not pass. Find out why, and change it so that it does."}, v.failures...)...)
	x.waitAfter(x.store.EndHooksFailed(x.ctx, x.id, report, constants.MaxHookRounds))
}
