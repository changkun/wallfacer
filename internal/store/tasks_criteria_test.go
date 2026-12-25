// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import "testing"

func TestCreateTaskWithCriteria_Persists(t *testing.T) {
	s := newTestStore(t)
	ctx := bg()

	task, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{
		Prompt:   "build a thing",
		Criteria: "run `make test`; the /health endpoint returns 200",
		Timeout:  15,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if task.Criteria != "run `make test`; the /health endpoint returns 200" {
		t.Errorf("Criteria not persisted on create: %q", task.Criteria)
	}

	// Create without criteria leaves it empty.
	plain, err := s.CreateTaskWithOptions(ctx, TaskCreateOptions{Prompt: "no criteria", Timeout: 15})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if plain.Criteria != "" {
		t.Errorf("expected empty Criteria, got %q", plain.Criteria)
	}
}
