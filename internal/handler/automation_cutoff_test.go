// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestAutomation_LeavesWorkThatWasCutOff checks that the work of an agent that was ended in
// the middle waits for its person: it is not finished by itself. So does work that a hook has not
// passed.
func TestAutomation_LeavesWorkThatWasCutOff(t *testing.T) {
	t.Parallel()
	ended := func(category store.FailureCategory) func(context.Context, *store.Store, uuid.UUID) error {
		return func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			return s.SetTaskFailureCategory(ctx, id, category)
		}
	}
	hook := func(how hooks.Outcome) func(context.Context, *store.Store, uuid.UUID) error {
		return func(ctx context.Context, s *store.Store, id uuid.UUID) error {
			run, err := s.BeginHook(ctx, id, store.HookRun{Name: "make test", Moment: hooks.Done, Of: "a", Folder: "/repo"})
			return errors.Join(err, s.EndHook(ctx, id, run, store.HookEnd{Outcome: how, Outputs: []string{""}}))
		}
	}
	for name, acts := range map[string]func(context.Context, *Board, *store.Task){
		"finish": func(ctx context.Context, h *Board, task *store.Task) { h.submit(ctx, h.store, task.ID) },
	} {
		for state, before := range map[string]struct {
			becomes func(context.Context, *store.Store, uuid.UUID) error
			acts    bool
		}{
			"":                {ended(""), true},
			"hung":            {ended(store.FailureCategorySilent), false},
			"stopped":         {ended(store.FailureCategoryStopped), false},
			"passes a hook":   {hook(hooks.Passed), true},
			"fails a hook":    {hook(hooks.Failed), false},
			"no hook can run": {hook(hooks.Impossible), false},
		} {
			t.Run(name+" "+state, func(t *testing.T) {
				t.Parallel()
				h, s := newTestHandlerWithMockRunner(t, &runnertest.MockRunner{})
				repo, worktree := testrepo.New(t, "file.txt", "initial\n"), filepath.Join(t.TempDir(), "worktree")
				spectest.Git(t, repo, "worktree", "add", "-b", "task", worktree, "HEAD")
				if name == "sync" { // the remote has more
					origin := t.TempDir()
					spectest.Git(t, origin, "init", "--bare")
					spectest.Git(t, repo, "remote", "add", "origin", origin)
					spectest.Git(t, repo, "commit", "--allow-empty", "-m", "go on")
					spectest.Git(t, repo, "push", "-u", "origin", "main")
				}
				task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
				if err != nil {
					t.Fatal(err)
				}
				if err := errors.Join(
					s.UpdateTaskResult(t.Context(), task.ID, "done", "s1", "end_turn", 1),
					s.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{repo: worktree}, "task"),
					s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusWaiting),
					before.becomes(t.Context(), s, task.ID)); err != nil {
					t.Fatal(err)
				}
				showChecked(t, h, task.ID)

				acts(t.Context(), h, task)
				h.background.Wait()
				task, err = s.GetTask(t.Context(), task.ID)
				if err != nil {
					t.Fatal(err)
				}
				if acted := task.Status != store.TaskStatusWaiting; acted != before.acts {
					t.Errorf("status %s: acted = %t, want %t", task.Status, acted, before.acts)
				}
			})
		}
	}
}
