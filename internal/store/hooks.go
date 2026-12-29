// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
)

// HookRun is one run of a hook for a task.
//
//ts:export
type HookRun struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"` // what the hook was called at that time
	Moment hooks.Moment `json:"moment"`
	Of     string       `json:"of"` // what ran, see [hooks.Hook.Of]
	Folder string       `json:"folder"`
	// Trees are the files that it ran on, as the tree of git, by folder.
	Trees   map[string]string `json:"trees"`
	Started time.Time         `json:"started"`
	Ended   time.Time         `json:"ended,omitzero"`
	// Outcome is empty while the hook runs.
	Outcome hooks.Outcome `json:"outcome,omitempty"`
}

// ErrHookRunNotFound is returned for a run that the task has not, or no more.
var ErrHookRunNotFound = errors.New("the task has no such run of a hook")

// mostHookRuns is how many runs a task keeps, the last ones.
const mostHookRuns = 40

const hookPrefix = "hooks/"

func hookKey(run string) string { return hookPrefix + run + ".log" }

// repeats reports whether r is an earlier run of the same hook at the same moment and place.
func (r HookRun) repeats(next HookRun) bool {
	return r.Moment == next.Moment && r.Of == next.Of && r.Folder == next.Folder
}

// HasPassed reports whether what run is about to do has passed on the same files already,
// at whatever moment that was.
func (t *Task) HasPassed(run HookRun) bool {
	return slices.ContainsFunc(t.Hooks, func(r HookRun) bool {
		return r.Outcome == hooks.Passed && r.Of == run.Of && r.Folder == run.Folder && maps.Equal(r.Trees, run.Trees)
	})
}

// BeginHook stores that a hook runs, in place of its last run in the same folder, and
// returns the ID of the run.
func (s *Store) BeginHook(_ context.Context, id uuid.UUID, run HookRun) (string, error) {
	run.ID, run.Started = uuid.NewString(), time.Now().UTC()
	var gone []HookRun
	err := s.mutateTask(id, func(t *Task) error {
		t.Hooks = slices.DeleteFunc(t.Hooks, func(r HookRun) bool {
			if r.repeats(run) {
				gone = append(gone, r)
			}
			return r.repeats(run)
		})
		t.Hooks = append(t.Hooks, run)
		if more := len(t.Hooks) - mostHookRuns; more > 0 {
			gone = append(gone, t.Hooks[:more]...)
			t.Hooks = slices.Delete(t.Hooks, 0, more)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	for _, r := range gone {
		if err := s.backend.DeleteBlob(id, hookKey(r.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			// Nothing reads it any more, and it goes with the task.
			logger.Store.Warn("the output of an earlier run is still there", "task", id, "error", err)
		}
	}
	return run.ID, nil
}

// EndHook stores how a run has ended and what it has printed.
func (s *Store) EndHook(_ context.Context, id uuid.UUID, run string, how hooks.Outcome, output string) error {
	if err := s.backend.SaveBlob(id, hookKey(run), []byte(output)); err != nil {
		return fmt.Errorf("save the output of a hook: %w", err)
	}
	return s.mutateTask(id, func(t *Task) error {
		at := slices.IndexFunc(t.Hooks, func(r HookRun) bool { return r.ID == run })
		if at < 0 {
			return ErrHookRunNotFound
		}
		t.Hooks[at].Ended, t.Hooks[at].Outcome = time.Now().UTC(), how
		return nil
	})
}

// HookOutput returns what a run has printed, once it has ended.
func (s *Store) HookOutput(ctx context.Context, id uuid.UUID, run string) ([]byte, error) {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(t.Hooks, func(r HookRun) bool { return r.ID == run }) {
		return nil, ErrHookRunNotFound
	}
	return s.backend.ReadBlob(id, hookKey(run))
}

// stopHooks ends the runs that the server has not seen the end of.
func (t *Task) stopHooks() {
	for i := range t.Hooks {
		if t.Hooks[i].Outcome == "" {
			t.Hooks[i].Outcome = hooks.Stopped
		}
	}
}
