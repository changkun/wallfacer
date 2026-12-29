// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
)

// TestAutomation_LeavesWorkThatWasCutOff checks that the work of an agent that was ended in
// the middle waits for its person: it is not tested, reviewed, synced or finished by itself. So
// does work that a hook has not passed, but that is still kept up to date.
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
		"test":   func(ctx context.Context, h *Board, _ *store.Task) { h.SetAutotest(true); h.tryAutoTest(ctx) },
		"review": func(ctx context.Context, h *Board, _ *store.Task) { h.SetReview(true); h.tryAutoReview(ctx) },
		"sync": func(ctx context.Context, h *Board, _ *store.Task) {
			h.SetAutosync(true)
			h.checkAndSyncWaitingTasks(ctx)
		},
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
			"fails a hook":    {hook(hooks.Failed), name == "sync"},
			"no hook can run": {hook(hooks.Impossible), name == "sync"},
		} {
			t.Run(name+" "+state, func(t *testing.T) {
				t.Parallel()
				h, s := newTestHandlerWithMockRunner(t, &runnertest.MockRunner{})
				verifier := &mockVerifier{result: &wadversarial.VerifyResult{}}
				h.verifier = verifier
				repo, worktree := setupRepo(t), filepath.Join(t.TempDir(), "worktree")
				gitRun(t, repo, "worktree", "add", "-b", "task", worktree, "HEAD")
				if name == "sync" { // the remote has more
					origin := t.TempDir()
					gitRun(t, origin, "init", "--bare")
					gitRun(t, repo, "remote", "add", "origin", origin)
					gitRun(t, repo, "commit", "--allow-empty", "-m", "go on")
					gitRun(t, repo, "push", "-u", "origin", "main")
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
				acted := task.Status != store.TaskStatusWaiting || verifier.called > 0
				if acted != before.acts {
					t.Errorf("status %s, reviewed %d times: acted = %t, want %t", task.Status, verifier.called, acted, before.acts)
				}
			})
		}
	}
}
