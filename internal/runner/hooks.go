// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/gittree"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/store"
)

// hookEnd is how a hook has ended on the work of a task.
type hookEnd struct {
	how    hooks.Outcome
	err    error // why it has not passed
	output string
}

// runOf is a run of a hook on the files of a tree.
func runOf(hook hooks.Hook, on hooks.Work, tree string) store.HookRun {
	return store.HookRun{Name: hook.Label(), Moment: on.Moment, Of: hook.Of(), Folder: on.Folder, Trees: map[string]string{on.Folder: tree}}
}

// runHook runs a hook on the work of a task and stores the run. What has passed on the same
// files is not run again. The error is about what is around the hook, and not about the hook.
func (t taskRecord) runHook(ctx context.Context, hook hooks.Hook, on hooks.Work) (hookEnd, error) {
	tree, err := gittree.Of(ctx, on.Copy)
	if err != nil {
		return hookEnd{}, err
	}
	run := runOf(hook, on, tree)
	task, err := t.read()
	if err != nil {
		return hookEnd{}, err
	}
	if task.HasPassed(run) {
		return hookEnd{how: hooks.Passed}, nil
	}
	return t.execHook(ctx, hook, on, run, io.Discard)
}

// execHook runs a hook and stores the run. What it prints goes to beside as well, while it runs.
func (t taskRecord) execHook(ctx context.Context, hook hooks.Hook, on hooks.Work, run store.HookRun, beside io.Writer) (end hookEnd, err error) {
	if run.ID, err = t.store.BeginHook(t.ctx, t.id, run); err != nil {
		return hookEnd{}, err
	}
	var printed hooks.Output
	end.how, end.err = hook.Exec(ctx, on, io.MultiWriter(&printed, beside))
	end.output = printed.String()
	t.check("how a hook has ended", t.store.EndHook(t.ctx, t.id, run.ID, end.how, end.output))
	return end, nil
}

// howToRepeat is what an agent hears of a hook that has failed, so that it can run the command
// itself: where, the end of what it has printed, and the path of all of that.
func (f taskFolder) howToRepeat(hook hooks.Hook, output string) string {
	where, all := "", ""
	if hook.Within != "" {
		where = fmt.Sprintf(" in the folder `%s`", hook.Within)
	}
	if at, err := f.writeHookOutput(hook, output); err != nil {
		logger.Runner.Warn("an agent gets only the end of what a hook has printed", "hook", hook.Line(), "error", err)
	} else {
		all = fmt.Sprintf(" All of its output is in %s.", at)
	}
	return fmt.Sprintf("You can run the command yourself%s.%s It ended with:\n\n```\n%s\n```", where, all, lastPart(output, constants.LandingOutputLimit))
}

var notInFileNames = regexp.MustCompile(`[^a-z0-9]+`)

// writeHookOutput writes what a hook has printed to where the agent can read it, in place of
// what the hook printed the time before.
func (f taskFolder) writeHookOutput(hook hooks.Hook, output string) (path string, err error) {
	name := strings.Trim(notInFileNames.ReplaceAllString(strings.ToLower(hook.Label()), "-"), "-")
	path = filepath.Join(f.hooks(), cmp.Or(name[:min(len(name), 60)], "hook")+".log")
	if err := os.MkdirAll(f.hooks(), 0o755); err != nil {
		return "", err
	}
	return path, wholefile.Write(path, []byte(output), 0o644)
}
