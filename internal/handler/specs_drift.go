// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
)

// runnerDriftTester has an agent judge the drift.
type runnerDriftTester struct{ r runner.Interface }

// NewDriftTester returns the tester of finished tasks, or nil when
// WALLFACER_DRIFT_TESTER does not ask for one.
func NewDriftTester(r runner.Interface) spec.DriftTester {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WALLFACER_DRIFT_TESTER"))) {
	case "1", "true", "yes", "on":
		return runnerDriftTester{r: r}
	}
	return nil
}

func (t runnerDriftTester) AssessDrift(ctx context.Context, in spec.DriftTestInput) (spec.DriftVerdict, error) {
	return t.r.AssessDrift(ctx, in.Folder, in.SpecBody, in.Affects, in.ChangedFiles, in.Diff)
}

// SpecCompletionHook returns a callback for store.OnDone that moves the source
// spec of a finished task on: to complete, or through a test of the drift when
// there is a tester.
func SpecCompletionHook(places func() []spec.Place, tester spec.DriftTester) func(store.Task) {
	return func(task store.Task) {
		// What a finished task does afterwards is more than its spec asked for.
		if task.SpecSourcePath == "" || len(task.Merges) > 1 {
			return
		}
		ctx := context.Background()
		f, found := findDispatched(places(), task)
		if !found {
			logger.Store.Warn("finished task: its spec was not found", "task", task.ID, "spec", task.SpecSourcePath)
			return
		}
		var err error
		if tester == nil {
			err = f.Complete(ctx)
		} else {
			base, tip := taskCommitRange(task, f.Folder)
			err = f.Assess(ctx, tester, base, tip)
		}
		if err != nil {
			logger.Store.Error("finished task: update its spec", "task", task.ID, "spec", task.SpecSourcePath, "error", err)
		}
	}
}

// findDispatched returns the spec that the task was made from. Two folders can
// have a spec at the same path; the one that names the task is meant.
func findDispatched(places []spec.Place, task store.Task) (spec.File, bool) {
	for _, place := range places {
		f, found := spec.Find([]spec.Place{place}, task.SpecSourcePath)
		if !found {
			continue
		}
		if s, err := f.Read(); err == nil && s.DispatchedTaskID != nil && *s.DispatchedTaskID == task.ID.String() {
			return f, true
		}
	}
	return spec.Find(places, task.SpecSourcePath)
}

// taskCommitRange resolves the base..tip commit range for the spec's workspace
// from the task's recorded commit hashes. Falls back to any single recorded
// repo when the workspace key does not match. Returns empty strings when no
// range is available.
func taskCommitRange(task store.Task, ws string) (base, tip string) {
	// Resolve base and tip from the SAME repo so a multi-repo task never pairs
	// one repo's base commit with another's tip. Prefer the requested workspace
	// key; otherwise pick a deterministic repo present in both maps (ranging the
	// maps independently could mismatch repos on Go's randomized iteration).
	if b, ok := task.BaseCommitHashes[ws]; ok {
		if t, ok := task.CommitHashes[ws]; ok {
			return b, t
		}
	}
	for _, k := range slices.Sorted(maps.Keys(task.BaseCommitHashes)) {
		if t, ok := task.CommitHashes[k]; ok {
			return task.BaseCommitHashes[k], t
		}
	}
	return "", ""
}
