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
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// The runs after a release belong to the workspace, which keeps the last ones also after a
// restart, each with what it has printed.
func TestReleased(t *testing.T) {
	dir := t.TempDir()
	open := func() *store.Store {
		s, err := storetest.NewFileStore(t, dir)
		must(t, err)
		return s
	}
	ctx := t.Context()
	s := open()
	run := func(id string) store.HookRun {
		return store.HookRun{ID: id, Name: "make publish", Moment: hooks.Released, Folder: "/repo", Commit: "c1", Version: "v" + id}
	}
	must(t, s.Released().Begin([]store.HookRun{run("1"), run("2")}), s.Released().StartHook(ctx, "1"),
		s.Released().EndHook(ctx, "1", store.HookEnd{Outcome: hooks.Passed, Outputs: []string{"published"}}))
	s.Close()

	s = open()
	runs := s.Released().Runs()
	if len(runs) != 2 || runs[0].Version != "v1" || runs[0].Outcome != hooks.Passed || runs[0].Ended.IsZero() || runs[1].Outcome != hooks.Stopped {
		t.Fatalf("the runs are %+v", runs)
	}
	if got, err := s.Released().HookOutput("1"); err != nil || string(got) != "published" {
		t.Errorf("the output is %q, %v", got, err)
	}
	if _, err := s.Released().HookOutput("../released.json"); !errors.Is(err, store.ErrHookRunNotFound) {
		t.Errorf("the output of a run that is not there: %v", err)
	}
	again := run("3")
	again.Version = "v2"
	must(t, s.Released().Begin([]store.HookRun{again}))
	if runs := s.Released().Runs(); len(runs) != 2 || runs[1].ID != "3" {
		t.Errorf("after the second one runs again: %+v", runs)
	}
	must(t, s.Released().DropHooks(ctx, []string{"3"}))
	if runs := s.Released().Runs(); len(runs) != 1 {
		t.Errorf("after one is dropped: %+v", runs)
	}
	for i := range 50 {
		must(t, s.Released().Begin([]store.HookRun{run(fmt.Sprint(i + 10))}))
	}
	if runs := s.Released().Runs(); len(runs) != 50 || runs[0].ID != "10" || runs[49].ID != "59" {
		t.Errorf("%d runs are kept, from %s", len(runs), runs[0].ID)
	}
	if _, err := os.Stat(filepath.Join(dir, "released", "1.log")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the output of a run that is gone is still there: %v", err)
	}
}
