// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// While automation asks git about a task that is ready, the task can change. What counts is how
// it is when the work would be committed.
func TestSubmit_LooksAgain(t *testing.T) {
	t.Parallel()
	repo := testrepo.New(t, "file.txt", "initial\n")
	for name, change := range map[string]func(*Board, *store.Store, uuid.UUID) error{
		"the task runs again": func(_ *Board, s *store.Store, id uuid.UUID) error {
			return s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress)
		},
		"a review failed": func(_ *Board, s *store.Store, id uuid.UUID) error {
			run, err := s.BeginHook(t.Context(), id, store.HookRun{Kind: hooks.Review, Moment: hooks.Landing, Of: string(hooks.Review)})
			return errors.Join(err, s.EndHook(t.Context(), id, run, store.HookEnd{Outcome: hooks.Failed, Answers: []store.HookAnswer{{Turn: 1}}}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, s := newTestHandlerWithMockRunner(t, &runnertest.MockRunner{})
			task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p"})
			if err == nil {
				err = errors.Join(
					s.UpdateTaskResult(t.Context(), task.ID, "done", "sess-1", "end_turn", 1),
					s.UpdateTaskWorktrees(t.Context(), task.ID, map[string]string{repo: repo}, "task"),
					s.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusWaiting))
			}
			if err != nil {
				t.Fatal(err)
			}
			waiting, err := s.GetTask(t.Context(), task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !h.readyToSubmit(waiting) {
				t.Fatal("the task is not ready")
			}
			showChecked(t, h, task.ID)

			err = change(h, s, task.ID)
			before, readErr := s.GetTask(t.Context(), task.ID)
			if err := errors.Join(err, readErr); err != nil {
				t.Fatal(err)
			}
			if h.submit(t.Context(), s, task.ID) {
				t.Error("the task was submitted")
			}
			if after, err := s.GetTask(t.Context(), task.ID); err != nil || after.Status != before.Status {
				t.Errorf("status = %s, %v, want %s as before", after.Status, err, before.Status)
			}
		})
	}
}
