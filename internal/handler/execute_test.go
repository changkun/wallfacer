// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// createWaitingTask creates a task in the store and moves it to waiting status.
func createWaitingTask(t *testing.T, h *Handler, prompt string) uuid.UUID {
	t.Helper()
	task, err := h.currentStore().CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: prompt, Timeout: 15})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := h.currentStore().ForceUpdateTaskStatus(context.Background(), task.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("set waiting: %v", err)
	}
	return task.ID
}

func TestTestTask_StartsTestRunOnSameTask(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	parentPrompt := "implement a login form with email and password fields"
	parentID := createWaitingTask(t, h, parentPrompt)

	// Count tasks before — should be exactly 1.
	tasksBefore := h.currentStore().ListTasks(context.Background(), false)
	if len(tasksBefore) != 1 {
		t.Fatalf("expected 1 task before test, got %d", len(tasksBefore))
	}

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+parentID.String()+"/test", bytes.NewBufferString(`{}`))
	req.SetPathValue("id", parentID.String())
	w := httptest.NewRecorder()

	h.TestTask(w, req, parentID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]string
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["status"] != "testing" {
		t.Errorf("expected status=testing, got %q", resp["status"])
	}

	// No new task should have been created.
	tasksAfter := h.currentStore().ListTasks(context.Background(), false)
	if len(tasksAfter) != 1 {
		t.Errorf("expected still 1 task after test start, got %d", len(tasksAfter))
	}

	// A state_change event (waiting → in_progress) and system event should exist on the same task.
	events, err := h.currentStore().GetEvents(context.Background(), parentID)
	if err != nil {
		t.Fatalf("get events: %v", err)
	}
	var foundStateChange, foundSystem bool
	for _, ev := range events {
		if ev.EventType == store.EventTypeStateChange {
			var data map[string]string
			if jsonErr := json.Unmarshal(ev.Data, &data, jsonopt.Read); jsonErr == nil {
				if data["from"] == "waiting" && data["to"] == "in_progress" {
					foundStateChange = true
				}
			}
		}
		if ev.EventType == store.EventTypeSystem {
			var data map[string]string
			if jsonErr := json.Unmarshal(ev.Data, &data, jsonopt.Read); jsonErr == nil {
				if strings.Contains(data["result"], "A test of the work was started.") {
					foundSystem = true
				}
			}
		}
	}
	if !foundStateChange {
		t.Error("expected state_change event from waiting to in_progress on same task")
	}
	if !foundSystem {
		t.Error("expected system event noting test verification started on same task")
	}
}

func TestSubmitFeedback_ClearsPreviousTestVerdict(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	ctx := context.Background()
	taskID := createWaitingTask(t, h, "resume after feedback")

	if err := h.currentStore().UpdateTaskTestRun(ctx, taskID, false, "pass"); err != nil {
		t.Fatalf("set previous test verdict: %v", err)
	}

	body := `{"message":"continue with the remaining work"}`
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+taskID.String()+"/feedback", strings.NewReader(body))
	req.SetPathValue("id", taskID.String())
	w := httptest.NewRecorder()

	h.SubmitFeedback(w, req, taskID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	task, err := h.currentStore().GetTask(ctx, taskID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if task.LastTestResult != "" {
		t.Fatalf("expected previous test verdict to be cleared, got %q", task.LastTestResult)
	}
	if task.IsTestRun {
		t.Fatal("expected task not to be marked as a test run after feedback resume")
	}
}

func TestTestTask_IncludesCriteriaInTestPrompt(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	parentID := createWaitingTask(t, h, "build a widget")

	criteria := "the widget must render in under 100ms"
	body, _ := json.Marshal(map[string]string{"criteria": criteria}, jsonopt.Write)
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+parentID.String()+"/test", bytes.NewReader(body))
	req.SetPathValue("id", parentID.String())
	w := httptest.NewRecorder()

	h.TestTask(w, req, parentID)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// The test prompt (including criteria) should be recorded in a system event.
	events, err := h.currentStore().GetEvents(context.Background(), parentID)
	if err != nil {
		t.Fatalf("get events: %v", err)
	}
	var foundCriteria bool
	for _, ev := range events {
		if ev.EventType == store.EventTypeSystem {
			var data map[string]string
			if jsonErr := json.Unmarshal(ev.Data, &data, jsonopt.Read); jsonErr == nil {
				if strings.Contains(data["test_prompt"], criteria) {
					foundCriteria = true
				}
			}
		}
	}
	if !foundCriteria {
		t.Error("expected system event test_prompt to contain acceptance criteria")
	}
}

// Blank criteria and a blank report are none, so the prompt has no section for
// them.
func TestTestTask_LeavesOutBlankSections(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	id := createWaitingTask(t, h, "build a widget")
	if err := h.currentStore().UpdateTaskResult(t.Context(), id, "  \n ", "sess-1", "end_turn", 1); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.TestTask(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"criteria":"  \n\t "}`)), id)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	events, err := h.currentStore().GetEvents(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	prompt := ""
	for _, e := range events {
		var data map[string]string
		if e.EventType == store.EventTypeSystem && json.Unmarshal(e.Data, &data, jsonopt.Read) == nil {
			prompt += data["test_prompt"]
		}
	}
	if !strings.Contains(prompt, "build a widget") {
		t.Fatalf("test prompt = %q, want the task in it", prompt)
	}
	for _, section := range []string{"Acceptance Criteria", "Implementation Summary"} {
		if strings.Contains(prompt, section) {
			t.Errorf("the prompt has a section %q without a text", section)
		}
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// ReviewTask
// ─────────────────────────────────────────────────────────────────────────────

func TestReviewTask_RejectsNonWaiting(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	task, err := h.currentStore().CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "task", Timeout: 15})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+task.ID.String()+"/review", nil)
	req.SetPathValue("id", task.ID.String())
	w := httptest.NewRecorder()

	h.ReviewTask(w, req, task.ID)

	if w.Code != http.StatusConflict {
		t.Errorf("expected 409 for non-waiting task, got %d", w.Code)
	}
}

func TestReviewTask_Accepts202ForWaitingTaskWithSession(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.verifier = &mockVerifier{result: &wadversarial.VerifyResult{Unresolved: 0}}

	id := createWaitingTask(t, h, "verify-me")
	// Set a session ID on the task.
	if err := h.currentStore().UpdateTaskResult(context.Background(), id, "done", "session-abc", "end_turn", 1); err != nil {
		t.Fatalf("UpdateTaskResult: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+id.String()+"/review", nil)
	req.SetPathValue("id", id.String())
	w := httptest.NewRecorder()

	h.ReviewTask(w, req, id)

	if w.Code != http.StatusAccepted {
		t.Errorf("expected 202 for valid review trigger, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]string
	if err := json.UnmarshalRead(w.Body, &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["status"] != "running" {
		t.Errorf("expected status=running, got %q", resp["status"])
	}
}
