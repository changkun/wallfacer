// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/store"
)

// followInstructions has agents follow the instructions for the landing. They look at the work as
// it was accepted and committed, before the task has its turn, so that others land meanwhile.
func (l *landing) followInstructions() error {
	if l.byMerge || l.arrived {
		return nil // others have the work already
	}
	task, err := l.read()
	if err != nil {
		return err
	}
	all, err := l.r.hooksOf(l.ctx, task, hooks.Landing)
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(d due) bool { return d.Kind() != hooks.Instruction })
	if len(all) == 0 {
		return nil
	}
	l.r.line.yield(l, true)
	defer l.r.line.yield(l, false)
	for _, d := range all {
		if err := l.step(store.StepCheck, d.Limit(hooks.Landing), func(ctx context.Context) error { return l.followInstruction(ctx, d.Hook) }); err != nil {
			return err
		}
	}
	return nil
}

func (l *landing) followInstruction(ctx context.Context, hook hooks.Hook) error {
	task, err := l.read()
	if err != nil {
		return err
	}
	run := hookRunOf(hook, hooks.Landing, "", readTrees(ctx, task.WorktreePaths))
	if run.Trees != nil && task.HasPassed(run) {
		return nil
	}
	was, err := lookBefore(ctx, task.WorktreePaths, run.Trees)
	if err != nil {
		return err
	}
	i := &instruction{taskRecord: l.taskRecord, r: l.r, task: task, hook: hook, turn: task.Turns + 1, meter: &meter{task: l.taskRecord}}
	run.Answers = []store.HookAnswer{{Turn: i.turn}}
	end, err := l.r.keepHook(l.taskRecord, run, func(live io.Writer) hookEnd { return i.follow(ctx, live) })
	if err := errors.Join(err, was.putBack(l.taskRecord.ctx)); err != nil {
		return err
	}
	switch end.Outcome {
	case hooks.Passed:
		return nil
	case hooks.Stopped:
		return end.err
	case hooks.Impossible:
		return forPerson(store.ProblemCheck, errors.New(end.output()), "%s", notPossible(hook, "", end.err))
	}
	return &toAgent{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutCheck,
		Text: "Your work was accepted, but it is not merged yet. Put right what follows. " +
			l.r.folderOf(l.id).howToPutRight(hook, end.output()),
		note:   fmt.Sprintf("The work does not pass `%s`.", hook.Label()),
		detail: lastPart(end.output(), constants.HookOutputLimit),
	}
}
