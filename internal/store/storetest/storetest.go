// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package storetest provides constructors for [store.Store] in tests that
// register cleanup to drain background trace compaction.
//
// A terminal-state task transition schedules a background compaction goroutine
// that writes the task's traces/ directory. If a test creates its store under
// t.TempDir and returns without draining that goroutine, the testing package's
// RemoveAll races the compaction write and fails with "directory not empty".
// Always construct test stores through this package so the drain (store.Close,
// which blocks new compactions then waits for in-flight ones) is registered as
// a t.Cleanup. Because it is registered after the directory it runs before the
// RemoveAll (cleanups run LIFO), closing the race.
package storetest

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// NewFileStore is a drop-in replacement for [store.NewFileStore] that also
// registers tb.Cleanup(s.Close) so background compaction is drained before the
// temp directory is removed. It returns the same (store, error) pair so call
// sites need no other change.
func NewFileStore(tb testing.TB, dir string) (*store.Store, error) {
	tb.Helper()
	s, err := store.NewFileStore(dir)
	if err == nil {
		tb.Cleanup(s.Close)
	}
	return s, err
}

// NewStore is a drop-in replacement for [store.NewStore] with the same cleanup
// guarantee as [NewFileStore]. Use it for stores backed by a custom
// StorageBackend.
func NewStore(tb testing.TB, backend store.StorageBackend) (*store.Store, error) {
	tb.Helper()
	s, err := store.NewStore(backend)
	if err == nil {
		tb.Cleanup(s.Close)
	}
	return s, err
}

// WaitDone waits until the accepted work of a task is where it belongs.
func WaitDone(t testing.TB, s *store.Store, id uuid.UUID) {
	t.Helper()
	testwait.For(t, func() bool {
		task, err := s.GetTask(t.Context(), id)
		return err == nil && task.Status == store.TaskStatusDone
	})
}

// WaitReturned waits until a commit that failed has given the task back.
func WaitReturned(t testing.TB, s *store.Store, id uuid.UUID) {
	t.Helper()
	testwait.For(t, func() bool {
		events, _ := s.GetEvents(t.Context(), id)
		return slices.ContainsFunc(events, func(e store.TaskEvent) bool {
			return e.EventType == store.EventTypeStateChange &&
				strings.Contains(string(e.Data), `"from":"committing"`) && strings.Contains(string(e.Data), `"to":"waiting"`)
		})
	})
}

// InLine is the place of a task in the line of one of its repositories.
type InLine struct {
	Task   uuid.UUID
	Folder string
	Target string // the branch; empty for a folder that is no repository
	Place  int    // from 1
	Held   bool   // see LandingIn
	Step   store.LandingStep
}

// Line returns the tasks that land, once for each of their folders and in the
// order of their places.
func Line(ctx context.Context, s *store.Store) []InLine {
	accepted := map[uuid.UUID]time.Time{}
	var line []InLine
	for _, t := range s.ListTasksByStatus(ctx, store.TaskStatusCommitting) {
		accepted[t.ID] = t.Landing.AcceptedAt
		for folder, in := range t.Landing.In {
			line = append(line, InLine{t.ID, folder, t.Targets[folder], in.Place, in.Held, t.Landing.Step})
		}
	}
	slices.SortFunc(line, func(a, b InLine) int {
		return cmp.Or(cmp.Compare(a.Place, b.Place), accepted[a.Task].Compare(accepted[b.Task]), cmp.Compare(a.Folder, b.Folder))
	})
	return line
}
