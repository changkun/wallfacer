// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// making gets working copies of a task ready to work in, which is what the hooks of
// [hooks.Made] do.
type making struct {
	taskRecord
	r       *Runner
	folders []string  // whose copies; nil for all
	repeat  bool      // also what the copies have had
	inLine  bool      // it is the turn of the task to land, and so it waits for no place
	beside  io.Writer // gets what the hooks print, while they run
	// tidy takes back what a hook has done to the files of the work, which had the content of a
	// tree before. It is nil where others can change the files meanwhile: that would go too.
	tidy func(ctx context.Context, hook hooks.Hook, on hooks.Work, before string) error
}

// notReady is a hook that has not passed in a working copy, so that nobody can work there.
type notReady struct {
	hookEnd

	hook   hooks.Hook
	folder string
}

func (e *notReady) Error() string {
	if e.Outcome == hooks.Impossible {
		return fmt.Sprintf("`%s` did not finish in %s.", e.hook.Line(), filepath.Base(e.folder))
	}
	return fmt.Sprintf("`%s` failed in %s (%v).", e.hook.Line(), filepath.Base(e.folder), e.err)
}

func (e *notReady) Unwrap() error { return e.err }

// detail is what a person needs to see why.
func (e *notReady) detail() string {
	printed := lastPart(e.output(), constants.HookOutputLimit)
	if e.Outcome == hooks.Impossible {
		return paragraphs(printed, e.err.Error())
	}
	return printed
}

// MakeReady runs the hooks that get the working copies of a task ready, where they have not
// had them, for one who works there outside of a run. With repeat it runs all of them. What
// they print goes to beside as well.
func (r *Runner) MakeReady(ctx context.Context, taskID uuid.UUID, repeat bool, beside io.Writer) error {
	return making{taskRecord: r.record(taskID), r: r, repeat: repeat, beside: beside}.run(ctx)
}

// run runs the hooks that a copy has not had since its files were written, and those whose
// files of Again have changed. The first that does not pass ends it, with a [*notReady]. None
// runs while the person has to answer to the file of a repository, which is a [*hookfile.Held].
func (m making) run(ctx context.Context) error {
	// Of a run and a preview that begin at the same time the second finds it done.
	unlock, err := m.r.making.LockWithin(ctx, m.id)
	if err != nil {
		return err
	}
	defer unlock()
	task, err := m.read()
	if err != nil {
		return err
	}
	folders := m.folders
	if folders == nil {
		folders = slices.Sorted(maps.Keys(task.WorktreePaths))
	}
	h, of := m.r.homeOf(m.id), map[string][]hooks.Hook{}
	for _, folder := range folders {
		if of[folder], err = m.r.hooksFor(ctx, h, task, folder, hooks.Made); err != nil {
			return err
		}
	}
	for _, folder := range folders {
		for _, hook := range of[folder] {
			if err := m.have(ctx, task, folder, hook); err != nil {
				return err
			}
		}
	}
	return nil
}

// have sees to it that the copy of a folder has had a hook.
func (m making) have(ctx context.Context, task *store.Task, folder string, hook hooks.Hook) error {
	copied := task.WorktreePaths[folder]
	had, err := hadIn(ctx, copied)
	if err != nil {
		return err
	}
	seen, err := hook.Seen(copied)
	if err != nil {
		return &notReady{hook: hook, folder: folder, hookEnd: hookEnd{store.HookEnd{Outcome: hooks.Impossible}, err}}
	}
	if before, known := had[hook.Of()]; known && before == seen && !m.repeat {
		return nil
	} else if known {
		delete(had, hook.Of()) // one that ends halfway can leave less than there was
		if err := had.keepIn(ctx, copied); err != nil {
			return err
		}
	}
	end, err := m.exec(ctx, task, folder, hook)
	if err != nil {
		return err
	}
	if end.Outcome != hooks.Passed {
		return &notReady{hook: hook, folder: folder, hookEnd: end}
	}
	if seen, err = hook.Seen(copied); err != nil { // the hook can have written what was not there
		return err
	}
	had[hook.Of()] = seen
	return had.keepIn(ctx, copied)
}

// exec runs a hook in the copy of a folder.
func (m making) exec(ctx context.Context, task *store.Task, folder string, hook hooks.Hook) (hookEnd, error) {
	if !m.inLine {
		home := m.r.homeOf(m.id)
		giveBack, err := m.r.hooking.place(ctx, func() int { return m.r.mostHooks(home) })
		if err != nil {
			return hookEnd{}, err
		}
		defer giveBack()
	}
	defer m.span("hook", hook.Label())()
	copied := task.WorktreePaths[folder]
	before, err := gittree.Of(ctx, copied)
	if err != nil {
		return hookEnd{}, err
	}
	base, err := WorkBegins(ctx, task, folder)
	if err != nil { // few hooks ask for it
		logger.Runner.Warn("a hook does not hear where the work begins", "task", m.id, "folder", folder, "error", err)
	}
	on := hooks.Work{Task: m.id.String(), Moment: hooks.Made, Folder: folder, Copy: copied, Base: base}
	_, _ = fmt.Fprintf(m.beside, "$ %s\n", hook.Line()) // whoever reads along can have gone
	limited, cancel := context.WithTimeout(ctx, hook.Limit(hooks.Made))
	defer cancel()
	run := hookRunOf(hook, hooks.Made, folder, trees{folder: before})
	end, err := m.r.keepHook(m.taskRecord, run, func(live io.Writer) hookEnd { return execHook(limited, hook, on, io.MultiWriter(live, m.beside)) })
	if err != nil || m.tidy == nil {
		return end, err
	}
	return end, m.tidy(context.WithoutCancel(ctx), hook, on, before)
}

// takeBack gives the files that a hook has changed the content that they had in a tree: that a
// lock file is written in another way is nothing that somebody wanted. New files stay, because
// the hook may be there to make them. The history names both.
func (t taskRecord) takeBack(ctx context.Context, hook hooks.Hook, on hooks.Work, before string) error {
	after, err := gittree.Of(ctx, on.Copy)
	if err != nil {
		return err
	}
	changed, added, err := gittree.Changes(ctx, on.Copy, before, after)
	if err != nil {
		return err
	}
	if err := gittree.Restore(ctx, on.Copy, before, changed); err != nil {
		return err
	}
	if len(changed) > 0 {
		t.note(fmt.Sprintf("`%s` changed files in %s: %s. The change was undone.", hook.Line(), filepath.Base(on.Folder), few(changed)))
	}
	if len(added) > 0 {
		t.note(fmt.Sprintf("`%s` created files in %s: %s. They become part of the changes.", hook.Line(), filepath.Base(on.Folder), few(added)))
	}
	return nil
}

// hadHooks are the hooks that a copy has had since its files were written, by [hooks.Hook.Of],
// with what [hooks.Hook.Seen] was then.
type hadHooks map[string]string

func hadIn(ctx context.Context, copied string) (hadHooks, error) {
	note, err := workcopy.Note(ctx, copied)
	if err != nil {
		return nil, err
	}
	had := hadHooks{}
	if note == nil {
		return had, nil
	}
	if err := json.Unmarshal(note, &had, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("read which hooks %s has had: %w", copied, err)
	}
	return had, nil
}

func (h hadHooks) keepIn(ctx context.Context, copied string) error {
	note, err := json.Marshal(h, jsonopt.Write)
	if err != nil {
		return err
	}
	return workcopy.SetNote(ctx, copied, note)
}

// makeReady gets the working copies ready before the agents work in them. When that fails and
// no agent has worked on the task yet, or none could mend it, the task fails, and makeReady
// reports false. Otherwise the agents hear of it. A person can stop it like an agent.
func (x *taskRun) makeReady(ctx context.Context) bool {
	if x.wasTold() && slices.ContainsFunc(x.task.Hooks, func(run store.HookRun) bool { return run.Moment == hooks.Made && run.Outcome == hooks.Failed }) {
		return true // it is what the agent is about to put right
	}
	err := x.whileJoined(ctx, making{taskRecord: x.taskRecord, r: x.r, tidy: x.takeBack, beside: io.Discard}.run)
	failed, ok := errors.AsType[*notReady](err)
	held, isHeld := errors.AsType[*hookfile.Held](err)
	switch {
	case err == nil:
		return true
	case isHeld:
		x.holdFor(held, hooks.Made)
	case x.brokeOff(err):
		x.broken = err
		x.breakOff()
	case ok && failed.Outcome == hooks.Failed && x.task.Turns > 0:
		x.note(failed.Error() + " The agent is told.")
		x.tellAll(x.sayNotReady(failed))
		return true
	case ok && failed.Outcome != hooks.Stopped:
		x.r.failTask(x.taskRecord, failure{err: err, category: store.FailureCategoryHook, detail: failed.detail(), keep: true})
	default:
		x.r.failTask(x.taskRecord, failure{err: err, category: store.FailureCategoryWorktree, keep: x.testing && x.task.Result != nil})
	}
	return false
}

// sayNotReady is what the agent hears of a hook that fails since it has worked.
func (x *taskRun) sayNotReady(failed *notReady) string {
	return fmt.Sprintf("`%s` gets the working copy of %s ready to work in, and it fails now (%v). Find out why, and change your work so that it passes. %s",
		failed.hook.Line(), filepath.Base(failed.folder), failed.err, x.r.folderOf(x.id).howToRepeat(failed.hook, failed.output()))
}

// whileJoined does something that is stopped with the agents of the task.
func (x *taskRun) whileJoined(ctx context.Context, do func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	one := &workingAgent{stop: cancel}
	_, leave := x.r.working.join(x.id, one)
	defer leave()
	if x.r.isCancelled(x.id) {
		return errStopped
	}
	err := do(ctx)
	if err != nil && one.wasStopped() {
		return fmt.Errorf("%w: %w", errStopped, err)
	}
	return err
}

// tellAll tells something to every agent of the run, whether or not it knows the conversation.
func (x *taskRun) tellAll(text string) {
	for _, about := range []*briefing{&x.first, &x.others} {
		about.news, about.all = paragraphs(about.news, text), paragraphs(about.all, text)
	}
	x.testPrompt = paragraphs(x.testPrompt, text)
}
