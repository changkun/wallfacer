// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/adversarial/adversarialtest"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
)

// While automation asks git about a task that is ready, the task or a switch can
// change. What counts is how they are when the work would be committed.
func TestSubmitAutoSubmitCandidate_LooksAgain(t *testing.T) {
	t.Parallel()
	repo := setupRepo(t)
	for name, change := range map[string]func(*Handler, *store.Store, uuid.UUID) error{
		"the task runs again": func(_ *Handler, s *store.Store, id uuid.UUID) error {
			return s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusInProgress)
		},
		"a test failed": func(_ *Handler, s *store.Store, id uuid.UUID) error {
			return s.UpdateTaskTestRun(t.Context(), id, false, "fail")
		},
		"tests are switched on":   func(h *Handler, _ *store.Store, _ uuid.UUID) error { h.SetAutotest(true); return nil },
		"reviews are switched on": func(h *Handler, _ *store.Store, _ uuid.UUID) error { h.SetReview(true); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			if name == "reviews are switched on" {
				adversarialtest.NeedEngine(t)
			}
			h, s := newTestHandlerWithMockRunner(t, &runnertest.MockRunner{})
			task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Timeout: 15})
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
			if ready, untested := h.readyToSubmit(waiting); !ready || !untested {
				t.Fatalf("ready, untested = %t, %t, want a task that is ready without a test", ready, untested)
			}

			err = change(h, s, task.ID)
			before, readErr := s.GetTask(t.Context(), task.ID)
			if err := errors.Join(err, readErr); err != nil {
				t.Fatal(err)
			}
			if h.submitAutoSubmitCandidate(t.Context(), autoSubmitCandidate{task: *waiting, store: s}) {
				t.Error("the task was submitted")
			}
			if after, err := s.GetTask(t.Context(), task.ID); err != nil || after.Status != before.Status {
				t.Errorf("status = %s, %v, want %s as before", after.Status, err, before.Status)
			}
		})
	}
}
