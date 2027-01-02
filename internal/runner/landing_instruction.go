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

// askAgents has agents follow the instructions for the landing and review the work. They look at it
// as it was accepted and committed, before the task has its turn, so that others land meanwhile.
func (l *landing) askAgents() error {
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
	all = slices.DeleteFunc(all, func(d due) bool { return d.Kind() == hooks.Command || d.Kind() == hooks.Review && l.onHost })
	if len(all) == 0 {
		return nil
	}
	l.r.line.yield(l, true)
	defer l.r.line.yield(l, false)
	for _, d := range all {
		ask := l.followInstruction
		if d.Kind() == hooks.Review {
			ask = l.review
		}
		if err := l.step(store.StepCheck, d.Limit(hooks.Landing), func(ctx context.Context) error { return ask(ctx, d.Hook) }); err != nil {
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
	run := hookRunOf(hook, hooks.Landing, "", readTrees(ctx, l.r.place, task.WorktreePaths))
	if run.Trees != nil && task.HasPassed(run) {
		return nil
	}
	was, err := lookBefore(ctx, l.r.place, task.WorktreePaths, run.Trees)
	if err != nil {
		return err
	}
	i := &instruction{taskRecord: l.taskRecord, r: l.r, task: task, hook: hook, turn: task.Turns + 1, meter: &meter{task: l.taskRecord}}
	run.Answers = []store.HookAnswer{{Turn: i.turn}}
	end, err := l.r.keepHook(l.taskRecord, run, func(live io.Writer) hookEnd { return i.follow(ctx, live) })
	if err := errors.Join(err, l.putBack(was)); err != nil {
		return err
	}
	return l.follows(hook, end)
}

// review has other agents judge the work, unless that is known: it has passed as it is now, or a
// person has accepted it after a review had something against it. Theirs is the last word.
func (l *landing) review(ctx context.Context, hook hooks.Hook) error {
	task, err := l.read()
	if err != nil {
		return err
	}
	run := hookRunOf(hook, hooks.Landing, "", readTrees(ctx, l.r.place, task.WorktreePaths))
	if last, ran := task.HookOn(run); ran && run.Trees != nil {
		if last.Outcome == hooks.Passed || last.Outcome == hooks.Failed && !task.Landing.ByAutomation && last.Ended.Before(l.accepted) {
			return nil
		}
	}
	end, err := l.r.review(ctx, l.taskRecord, task, hook, task.Turns+1, &meter{task: l.taskRecord})
	if err != nil {
		return err
	}
	return l.follows(hook, end)
}

// follows returns what an agent has come to on accepted work as the end of the landing.
func (l *landing) follows(hook hooks.Hook, end hookEnd) error {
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
		Text:   "Your work was accepted, but it is not merged yet. Put right what follows. " + l.r.folderOf(l.id).howToPutRight(hook, end),
		note:   notPassedBy(hook),
		detail: lastPart(end.output(), constants.HookOutputLimit),
	}
}

func notPassedBy(hook hooks.Hook) string {
	if hook.Kind() == hooks.Review {
		return "The work does not pass the review."
	}
	return fmt.Sprintf("The work does not pass `%s`.", hook.Label())
}
