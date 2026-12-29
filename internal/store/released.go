// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// mostReleased is how many runs of hooks after a release a workspace keeps, the last ones.
const mostReleased = 50

// Released has the runs of the hooks after a release, which belong to no task. They are in
// released.json of the workspace, and what each has printed in the folder released.
type Released struct {
	dir string

	mu   sync.Mutex
	runs []HookRun // the oldest first
}

// Released returns the runs of the hooks after a release.
func (s *Store) Released() *Released { return s.released }

// openReleased reads the runs of a workspace. One whose end the server has not seen has
// stopped: nobody knows how far it came, and it does not run again by itself.
func openReleased(dir string) *Released {
	r := &Released{dir: dir}
	if dir == "" {
		return r
	}
	content, err := os.ReadFile(r.file())
	if err == nil {
		err = json.Unmarshal(content, &r.runs, jsonopt.Read)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Store.Error("the runs of the hooks after a release cannot be read", "file", r.file(), "error", err)
	}
	stopHooks(r.runs)
	return r
}

func (r *Released) file() string { return filepath.Join(r.dir, "released.json") }

func (r *Released) output(run string) string { return filepath.Join(r.dir, "released", run+".log") }

// Runs returns the runs, the oldest first.
func (r *Released) Runs() []HookRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.runs)
}

// change stores the runs as fn returns them, and deletes the output of those that are gone.
func (r *Released) change(fn func([]HookRun) ([]HookRun, error)) error {
	if r.dir == "" {
		return errors.New("this workspace has no folder for its data")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	next, err := fn(slices.Clone(r.runs))
	if err != nil {
		return err
	}
	if err := wholefile.WriteJSON(r.file(), next, 0o600); err != nil {
		return fmt.Errorf("save the runs of the hooks after a release: %w", err)
	}
	for _, old := range r.runs {
		if slices.ContainsFunc(next, func(n HookRun) bool { return n.ID == old.ID }) {
			continue
		}
		if err := os.Remove(r.output(old.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			logger.Store.Warn("the output of a hook after an earlier release is still there", "error", err)
		}
	}
	r.runs = next
	return nil
}

// Begin stores runs that are about to begin. Each takes the place of the same hook on the same
// release, and the oldest above the limit are forgotten.
func (r *Released) Begin(runs []HookRun) error {
	return r.change(func(all []HookRun) ([]HookRun, error) {
		for _, run := range runs {
			all = slices.DeleteFunc(all, func(old HookRun) bool { return old.repeats(run) && old.Version == run.Version })
		}
		all = append(all, runs...)
		return all[max(0, len(all)-mostReleased):], nil
	})
}

// StartHook stores that a run begins now.
func (r *Released) StartHook(_ context.Context, run string) error {
	return r.change(func(all []HookRun) ([]HookRun, error) { return all, startRun(all, run) })
}

// EndHook stores what a run has come to.
func (r *Released) EndHook(_ context.Context, run string, end HookEnd) error {
	if err := os.MkdirAll(filepath.Dir(r.output(run)), 0o755); err != nil {
		return err
	}
	for _, output := range end.Outputs { // a command has one
		if err := wholefile.Write(r.output(run), []byte(output), 0o600); err != nil {
			return fmt.Errorf("save the output of a hook: %w", err)
		}
	}
	return r.change(func(all []HookRun) ([]HookRun, error) { return all, endRun(all, run, end) })
}

// DropHooks forgets runs that never came to run.
func (r *Released) DropHooks(_ context.Context, runs []string) error {
	if len(runs) == 0 {
		return nil
	}
	return r.change(func(all []HookRun) ([]HookRun, error) { return withoutRuns(all, runs), nil })
}

// HookOutput returns what a run has printed once it has ended.
func (r *Released) HookOutput(run string) ([]byte, error) {
	if !slices.ContainsFunc(r.Runs(), func(h HookRun) bool { return h.ID == run }) {
		return nil, ErrHookRunNotFound
	}
	return wholefile.Read(r.output(run))
}

func startRun(all []HookRun, run string) error {
	at := slices.IndexFunc(all, func(r HookRun) bool { return r.ID == run })
	if at < 0 {
		return ErrHookRunNotFound
	}
	all[at].Started, all[at].Queued = time.Now().UTC(), false
	return nil
}

func endRun(all []HookRun, run string, end HookEnd) error {
	at := slices.IndexFunc(all, func(r HookRun) bool { return r.ID == run })
	if at < 0 {
		return ErrHookRunNotFound
	}
	r := &all[at]
	r.Ended, r.Outcome, r.Answers = time.Now().UTC(), end.Outcome, end.Answers
	if end.Trees != nil {
		r.Trees = end.Trees
	}
	if end.Verdict != nil {
		r.Problems = end.Verdict.Problems()
	}
	return nil
}

func withoutRuns(all []HookRun, runs []string) []HookRun {
	return slices.DeleteFunc(all, func(r HookRun) bool { return slices.Contains(runs, r.ID) })
}

// stopHooks ends the runs that the server has not seen the end of.
func stopHooks(all []HookRun) {
	for i := range all {
		if all[i].Outcome == "" {
			all[i].Outcome = hooks.Stopped
		}
	}
}
