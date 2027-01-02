// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/store"
)

// hookEnd is what a hook has come to on the work of a task.
type hookEnd struct {
	store.HookEnd
	err error // why it has not passed
	// before is when it has failed on the same files the last time, or zero.
	before time.Time
}

// output is what a command has printed, or what an agent has answered.
func (e hookEnd) output() string { return strings.Join(e.Outputs, "\n\n") }

// hookRunOf returns the run of a hook at a moment on files. It has no folder when the hook is
// about all of the work.
func hookRunOf(hook hooks.Hook, at hooks.Moment, folder string, files trees) store.HookRun {
	return store.HookRun{Name: hook.Label(), Kind: hook.Kind(), Moment: at, Of: hook.Of(), Folder: folder, Trees: files}
}

// runHook runs the command of a hook on the work of a task and stores the run. What has passed
// on the same files is not run again. The error is about what is around the hook, and not about
// the hook.
func (r *Runner) runHook(ctx context.Context, t taskRecord, hook hooks.Hook, on hooks.Work) (hookEnd, error) {
	tree, err := gittree.Of(ctx, on.Copy)
	if err != nil {
		return hookEnd{}, err
	}
	run := hookRunOf(hook, on.Moment, on.Folder, trees{on.Folder: tree})
	task, err := t.read()
	if err != nil {
		return hookEnd{}, err
	}
	if task.HasPassed(run) {
		return hookEnd{Outcome: hooks.Passed}, nil
	}
	end, err := r.keepHook(t, run, func(live io.Writer) hookEnd { return r.execHook(ctx, hook, on, live) })
	end.before = failedBefore(task, run)
	return end, err
}

// failedBefore returns when a hook has failed on the same files the last time, or zero.
func failedBefore(task *store.Task, run store.HookRun) time.Time {
	if last, ran := task.HookOn(run); ran && last.Outcome == hooks.Failed {
		return last.Ended
	}
	return time.Time{}
}

// findOutWhy is what an agent is asked when a hook has failed. Without the second half it changes
// good work until it is told that it may stop.
const findOutWhy = "Find out why. If it is because of your work, change it so that it passes. " +
	"If it is because of something else, such as a server that does not answer, change nothing, and say what it is."

func (r *Runner) execHook(ctx context.Context, hook hooks.Hook, on hooks.Work, live io.Writer) hookEnd {
	var printed hooks.Output
	how, err := r.place.Check(ctx, hook, on, io.MultiWriter(&printed, live))
	return hookEnd{Outcome: how, Outputs: []string{printed.String()}, err: err}
}

// keepHook stores that a hook runs, has do run it, and stores what it has come to. What do
// writes can be read meanwhile, see [Runner.HookReader].
func (r *Runner) keepHook(t taskRecord, run store.HookRun, do func(live io.Writer) hookEnd) (hookEnd, error) {
	id, err := t.hookBegins(run)
	if err != nil {
		return hookEnd{}, err
	}
	live, leave := r.hooking.begin(id)
	defer leave()
	end := do(live)
	t.hookEnds(id, end)
	return end, nil
}

// notPossible says why a hook could not run on accepted work, which says nothing about the work.
// repository is the name of the one that the hook is about, or empty.
func notPossible(hook hooks.Hook, repository string, err error) string {
	tooLong := errors.Is(err, context.DeadlineExceeded)
	switch {
	case hook.Kind() == hooks.Review:
		return "The work could not be reviewed."
	case tooLong && repository != "":
		return fmt.Sprintf("The check `%s` took too long in %s and was stopped.", hook.Label(), repository)
	case tooLong:
		return fmt.Sprintf("The check `%s` took too long and was stopped.", hook.Label())
	case repository != "":
		return fmt.Sprintf("The check `%s` could not run in %s.", hook.Label(), repository)
	}
	return fmt.Sprintf("The check `%s` could not run.", hook.Label())
}

// howToRepeat is what an agent hears of a command that has failed, so that it can run it
// itself: where, the end of what it has printed, and the path of all of that.
func (f taskFolder) howToRepeat(hook hooks.Hook, output string) string {
	where := ""
	if hook.Within != "" {
		where = fmt.Sprintf(" in the folder `%s`", hook.Within)
	}
	return fmt.Sprintf("You can run the command yourself%s.%s It ended with:\n\n```\n%s\n```",
		where, f.whereAllIs(hook, output), lastPart(output, constants.HookOutputLimit))
}

// whereAllIs says where an agent finds all of the output of a hook.
func (f taskFolder) whereAllIs(hook hooks.Hook, output string) string {
	at, err := f.writeHookOutput(hook, output)
	if err != nil {
		logger.Runner.Warn("an agent gets only the end of the output of a hook", "hook", hook.Label(), "error", err)
		return ""
	}
	return fmt.Sprintf(" All of its output is in %s.", at)
}

var notInFileNames = regexp.MustCompile(`[^a-z0-9]+`)

// writeHookOutput writes the output of a hook to where the agent can read it, in place of
// what the hook put out the time before.
func (f taskFolder) writeHookOutput(hook hooks.Hook, output string) (path string, err error) {
	name := strings.Trim(notInFileNames.ReplaceAllString(strings.ToLower(hook.Label()), "-"), "-")
	path = filepath.Join(f.hooks(), cmp.Or(name[:min(len(name), 60)], "hook")+".log")
	if err := os.MkdirAll(f.hooks(), 0o755); err != nil {
		return "", err
	}
	return path, wholefile.Write(path, []byte(output), 0o644)
}
