// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// TestRunNoSystemEventWhenStderrEmpty verifies that no stderr system event is
// emitted when the agent produces no stderr output.
func TestRunNoSystemEventWhenStderrEmpty(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	// Use fakeCmdScript (no stderr) to ensure clean baseline.
	cmd := fakeCmdScript(t, endTurnOutput, 0)
	s, r := setupRunnerWithCmd(t, []string{repo}, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "no stderr event test"})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	r.Run(task.ID)

	events, err := s.GetEvents(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, ev := range events {
		if ev.EventType != store.EventTypeSystem {
			continue
		}
		var data map[string]string
		if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
			continue
		}
		if _, ok := data["stderr_file"]; ok {
			t.Errorf("unexpected stderr system event when stderr is empty: %v", data)
		}
	}
}
