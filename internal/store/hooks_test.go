// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/store"
)

func runOf(command, folder, tree string) store.HookRun {
	hook := hooks.Hook{Run: command}
	return store.HookRun{Name: hook.Label(), Moment: hooks.Landing, Of: hook.Of(), Folder: folder, Trees: map[string]string{folder: tree}}
}

// ran stores a run that has ended.
func (b *mailbox) ran(run store.HookRun, how hooks.Outcome, output string) (id string) {
	b.t.Helper()
	id, err := b.BeginHook(b.t.Context(), b.id, run)
	must(b.t, err, b.EndHook(b.t.Context(), b.id, id, how, output))
	return id
}

func (b *mailbox) wantOutput(run, want string) {
	b.t.Helper()
	if got, err := b.HookOutput(b.t.Context(), b.id, run); err != nil || string(got) != want {
		b.t.Errorf("the output is %q, %v, want %q", got, err, want)
	}
}

// outputs counts the files with what hooks have printed.
func (b *mailbox) outputs() int {
	b.t.Helper()
	files, err := filepath.Glob(filepath.Join(b.DataDir(), b.id.String(), "hooks", "*"))
	must(b.t, err)
	return len(files)
}

func TestHooks_TheLastRunOfEachIsKept(t *testing.T) {
	b := accepted(t)
	first := b.ran(runOf("make check", "/repo", "one"), hooks.Failed, "broken")
	other := b.ran(runOf("make check", "/other", "one"), hooks.Passed, "")
	b.wantOutput(first, "broken")
	last := b.ran(runOf("make check", "/repo", "two"), hooks.Passed, "fine")

	b.restart()
	runs := b.task().Hooks
	if len(runs) != 2 || runs[0].ID != other || runs[1].ID != last || runs[1].Outcome != hooks.Passed || runs[1].Name != "make check" || runs[1].Ended.IsZero() {
		t.Errorf("the runs are %+v", runs)
	}
	b.wantOutput(last, "fine")
	if _, err := b.HookOutput(t.Context(), b.id, first); !errors.Is(err, store.ErrHookRunNotFound) || b.outputs() != 2 {
		t.Errorf("the output of the run before: %v, %d files", err, b.outputs())
	}
	if _, err := b.HookOutput(t.Context(), b.id, "../task"); !errors.Is(err, store.ErrHookRunNotFound) {
		t.Errorf("another file of the task: %v", err)
	}

	for i := range 45 {
		b.ran(runOf(fmt.Sprintf("make %d", i), "/repo", "two"), hooks.Passed, "")
	}
	if runs := b.task().Hooks; len(runs) != 40 || runs[39].Name != "make 44" || b.outputs() != 40 {
		t.Errorf("%d runs with %d outputs, the last one %q", len(runs), b.outputs(), runs[len(runs)-1].Name)
	}
}

func TestHasPassed(t *testing.T) {
	b := accepted(t)
	b.ran(runOf("make check", "/repo", "one"), hooks.Passed, "")
	b.ran(runOf("make lint", "/repo", "one"), hooks.Failed, "")
	task := b.task()
	elsewhere := runOf("make check", "/repo", "one")
	elsewhere.Moment = "another"
	for _, c := range []struct {
		run  store.HookRun
		want bool
	}{
		{runOf("make check", "/repo", "one"), true},
		{elsewhere, true},
		{runOf("make check", "/repo", "two"), false},
		{runOf("make check", "/other", "one"), false},
		{runOf("make lint", "/repo", "one"), false},
		{runOf("make all", "/repo", "one"), false},
	} {
		if got := task.HasPassed(c.run); got != c.want {
			t.Errorf("%s of %v at %s: %t", c.run.Name, c.run.Trees, c.run.Moment, got)
		}
	}
}

// A run that the server has not seen the end of has said nothing.
func TestHooks_ThatRanWhenTheServerEnded(t *testing.T) {
	b := accepted(t)
	run, err := b.BeginHook(t.Context(), b.id, runOf("make check", "/repo", "one"))
	must(t, err)
	if _, err := b.HookOutput(t.Context(), b.id, run); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a run that has not ended has an output: %v", err)
	}
	if got := b.task().Hooks[0]; got.Outcome != "" || got.Started.IsZero() || !got.Ended.IsZero() {
		t.Errorf("while it runs: %+v", got)
	}
	b.restart()
	if got := b.task().Hooks[0]; got.Outcome != hooks.Stopped {
		t.Errorf("after a restart: %+v", got)
	}
}

func TestHooks_GoWithTheWorkThatIsGivenUp(t *testing.T) {
	b := newMailbox(t, store.TaskStatusWaiting)
	b.ran(runOf("make check", "/repo", "one"), hooks.Passed, "fine")
	must(t, b.ResetTaskForRetry(t.Context(), b.id, "again", false))
	if got := b.task().Hooks; len(got) != 0 || b.outputs() != 0 {
		t.Errorf("runs %+v, %d outputs", got, b.outputs())
	}
}
