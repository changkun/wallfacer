// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestGetAgentSessionStatus_NotStarted(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agent", nil)
	h.GetAgentSessionStatus(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if resp["running"] != false {
		t.Errorf("running = %v, want false", resp["running"])
	}
}

func TestStartAgentSession_NoFolder(t *testing.T) {
	t.Parallel()
	h := newStaticWorkspaceHandler(t, nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent", nil)
	h.StartAgentSession(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestStopAgentSession_NotStarted(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/agent", nil)
	h.StopAgentSession(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if resp["stopped"] != true {
		t.Errorf("stopped = %v, want true", resp["stopped"])
	}
}

// --- Agent Messages ---

func newAgentSessionWithStore(t *testing.T) *agentsession.Runtime {
	t.Helper()
	return agentsession.New(agentsession.Config{
		Fingerprint: "test-fp",
		ConfigDir:   t.TempDir(),
	})
}

func TestGetAgentMessages_Empty(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.agentSession = newAgentSessionWithStore(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agent/messages", nil)
	h.GetAgentMessages(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var msgs []agentsession.Message
	if err := json.Unmarshal(rec.Body.Bytes(), &msgs, jsonopt.Read); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if len(msgs) != 0 {
		t.Errorf("expected 0 messages, got %d", len(msgs))
	}
}

// activeThreadStore resolves the runtime's active thread to its conversation
// store, the lookup handlers perform through lookupThreadStore.
func activeThreadStore(t *testing.T, p *agentsession.Runtime) *agentsession.ConversationStore {
	t.Helper()
	tm := p.Sessions()
	if tm == nil {
		t.Fatal("Sessions() = nil, want a thread manager")
	}
	cs, err := tm.Store(tm.ActiveID())
	if err != nil {
		t.Fatalf("Store(ActiveID()): %v", err)
	}
	return cs
}

func TestGetAgentMessages_WithHistory(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	h.agentSession = p

	cs := activeThreadStore(t, p)
	_ = cs.AppendMessage(agentsession.Message{Role: "user", Content: "hello", Timestamp: time.Now().UTC()})
	_ = cs.AppendMessage(agentsession.Message{Role: "assistant", Content: "hi", Timestamp: time.Now().UTC()})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agent/messages", nil)
	h.GetAgentMessages(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var msgs []agentsession.Message
	if err := json.Unmarshal(rec.Body.Bytes(), &msgs, jsonopt.Read); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Role != "user" || msgs[0].Content != "hello" {
		t.Errorf("msg[0] = %+v, want user/hello", msgs[0])
	}
	if msgs[1].Role != "assistant" || msgs[1].Content != "hi" {
		t.Errorf("msg[1] = %+v, want assistant/hi", msgs[1])
	}
}

func TestGetAgentMessages_Pagination(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	h.agentSession = p

	cs := activeThreadStore(t, p)
	t1 := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 4, 1, 11, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	_ = cs.AppendMessage(agentsession.Message{Role: "user", Content: "first", Timestamp: t1})
	_ = cs.AppendMessage(agentsession.Message{Role: "user", Content: "second", Timestamp: t2})
	_ = cs.AppendMessage(agentsession.Message{Role: "user", Content: "third", Timestamp: t3})

	// Filter: only messages before t3.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agent/messages?before="+t3.Format(time.RFC3339Nano), nil)
	h.GetAgentMessages(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var msgs []agentsession.Message
	if err := json.Unmarshal(rec.Body.Bytes(), &msgs, jsonopt.Read); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages before t3, got %d", len(msgs))
	}
}

// TestGetAgentMessages_FromOne sends what follows the last message that a client has, and this
// one with it. A client that has the messages of a chat that was emptied gets all of the new ones.
func TestGetAgentMessages_FromOne(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.agentSession = newAgentSessionWithStore(t)
	chat := activeThreadStore(t, h.agentSession)
	at := time.Date(2026, 4, 1, 10, 0, 0, 123456789, time.UTC)
	for _, m := range []agentsession.Message{
		{Role: "user", Content: "asked", Timestamp: at},
		{Role: "assistant", Content: "answered", Timestamp: at.Add(time.Hour)},
		{Role: "user", Content: "waited", Timestamp: at.Add(time.Minute)},
		{Role: "system", Content: "in the same moment", Timestamp: at.Add(time.Minute)},
	} {
		if err := chat.AppendMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	for from, want := range map[string][]string{
		at.Add(time.Hour).Format(time.RFC3339Nano):   {"answered", "waited", "in the same moment"},
		at.Add(time.Minute).Format(time.RFC3339Nano): {"waited", "in the same moment"},
		at.Add(time.Second).Format(time.RFC3339Nano): {"asked", "answered", "waited", "in the same moment"},
		"0001-01-01T00:00:00Z":                       {"asked", "answered", "waited", "in the same moment"},
	} {
		rec := callRoute(t, h.GetAgentMessages, http.MethodGet, "/api/agent/messages?from="+from, "")
		var messages []agentsession.Message
		if err := json.Unmarshal(rec.Body.Bytes(), &messages, jsonopt.Read); err != nil {
			t.Fatalf("from %s: %v", from, err)
		}
		var got []string
		for _, m := range messages {
			got = append(got, m.Content)
		}
		if !slices.Equal(got, want) {
			t.Errorf("from %s: %q, want %q", from, got, want)
		}
	}
}

func TestSendAgentMessage_EmptyMessage(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	p.Start()
	h.agentSession = p

	rec := httptest.NewRecorder()
	body := strings.NewReader(`{"message":"  "}`)
	req := httptest.NewRequest(http.MethodPost, "/api/agent/messages", body)
	h.SendAgentMessage(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestClearAgentMessages(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	h.agentSession = p

	cs := activeThreadStore(t, p)
	_ = cs.AppendMessage(agentsession.Message{Role: "user", Content: "hello", Timestamp: time.Now().UTC()})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/agent/messages", nil)
	h.ClearAgentMessages(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	msgs, _ := cs.Messages()
	if len(msgs) != 0 {
		t.Errorf("expected 0 messages after clear, got %d", len(msgs))
	}
}

// --- Stream ---

func TestStreamAgentMessages_NotBusy(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	h.agentSession = p

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agent/messages/stream", nil)
	h.StreamAgentMessages(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d (not busy)", rec.Code, http.StatusNoContent)
	}
}

func TestStreamAgentMessages_LiveData(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	h.agentSession = p

	turn := beginTurn(t, p, "")
	_, _ = turn.Write([]byte(`{"result":"hello"}`))

	client := newDroppedClient("the client stays")
	done, _ := startStream(t, h.StreamAgentMessages, client, "/api/agent/messages/stream")
	waittest.For(t, testwait.Limit, func() bool { return strings.Contains(client.text(), `{"result":"hello"}`) })
	turn.End()
	waitClosed(t, done)

	body := client.text()
	// Plain text stream (no SSE framing).
	if strings.Contains(body, "event:") {
		t.Errorf("should not contain SSE framing: %q", body)
	}
}

// --- Commands ---

// TestGetAgentCommands_WithoutWorkspace lists the commands also before a
// workspace is open.
func TestGetAgentCommands_WithoutWorkspace(t *testing.T) {
	t.Parallel()
	rec := callRoute(t, newTestHandler(t).GetAgentCommands, http.MethodGet, "/api/agent/commands", "")
	if commands := decodeResponse[[]agentsession.Command](t, rec); len(commands) == 0 {
		t.Error("no commands were listed")
	}
}

// --- Interrupt ---

func TestInterruptAgentMessage_NotBusy(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	h.agentSession = p
	// Not busy — should return 409.

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/messages/interrupt", nil)
	h.InterruptAgentMessage(rec, req)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestInterruptAgentMessage_Busy(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	p := newAgentSessionWithStore(t)
	p.Start()
	defer beginTurn(t, p, "").End()
	h.agentSession = p

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/messages/interrupt", nil)
	h.InterruptAgentMessage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if p.BusyThreadID() != "" {
		t.Error("agent session should not be busy after interrupt")
	}
	if p.LogReader("") != nil {
		t.Error("live log should be nil after interrupt")
	}
}

// TestSendAgentMessage_BothFocusedFields verifies that setting both
// focused_spec and focused_task in a single message is rejected with 422.
func TestSendAgentMessage_BothFocusedFields(t *testing.T) {
	t.Parallel()
	h := newAgentSessionHandlerWithThreads(t)

	body := strings.NewReader(`{"message":"hi","focused_spec":"specs/foo.md","focused_task":"11111111-1111-1111-1111-111111111111"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/messages", body)
	h.SendAgentMessage(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d (both focused fields)", rec.Code, http.StatusUnprocessableEntity)
	}
}

// TestSendAgentMessage_UnknownFocusedTask verifies that a focused_task
// pointing to a non-existent task returns 404.
func TestSendAgentMessage_UnknownFocusedTask(t *testing.T) {
	t.Parallel()
	h := newAgentSessionHandlerWithThreads(t)

	body := strings.NewReader(`{"message":"hi","focused_task":"00000000-0000-0000-0000-000000000001"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/messages", body)
	h.SendAgentMessage(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d (unknown task)", rec.Code, http.StatusNotFound)
	}
}

// TestSendAgentMessage_ModeMismatch verifies that sending a spec-mode
// message to a task-mode thread (and vice versa) returns 409.
func TestSendAgentMessage_ModeMismatch(t *testing.T) {
	t.Parallel()
	h := newAgentSessionHandlerWithThreads(t)

	// Create a task so we have a valid task ID.
	task, err := h.store.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{
		Prompt: "test task",
	})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}
	taskID := task.ID.String()

	tm := h.agentSession.Sessions()
	threadList := tm.List(false)
	if len(threadList) == 0 {
		t.Fatal("expected at least one thread")
	}
	threadID := threadList[0].ID

	// Pin this thread to task-mode by saving a session with FocusedTask.
	cs, err := tm.Store(threadID)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if err := cs.SaveSession(agentsession.ResumeInfo{FocusedTask: taskID}); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}

	// Sending a spec-mode message to a task-mode thread should yield 409.
	body := strings.NewReader(`{"message":"hi","focused_spec":"specs/foo.md","thread":"` + threadID + `"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/messages", body)
	h.SendAgentMessage(rec, req)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d (mode mismatch)", rec.Code, http.StatusConflict)
	}

	if got := decodeFailure(t, rec); got.Code != "chat_about_task" {
		t.Errorf("answer = %+v, want chat_about_task", got)
	}
}

// --- UpdateTaskPromptTool ---

func TestUpdateTaskPromptTool_WritesPrompt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newAgentSessionHandlerWithThreads(t)
	created, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "original prompt",
	})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}

	tm := h.agentSession.Sessions()
	threads := tm.List(false)
	threadID := threads[0].ID
	cs, _ := tm.Store(threadID)
	_ = cs.SaveSession(agentsession.ResumeInfo{FocusedTask: created.ID.String()})

	body := strings.NewReader(`{"task_id":"` + created.ID.String() + `","prompt":"updated prompt","thread_id":"` + threadID + `"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/tool/update_task_prompt", body)
	h.UpdateTaskPromptTool(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp, jsonopt.Read); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp["prev_prompt"] != "original prompt" {
		t.Errorf("prev_prompt = %v, want 'original prompt'", resp["prev_prompt"])
	}
	if resp["round"].(float64) != 1 {
		t.Errorf("round = %v, want 1", resp["round"])
	}

	updated, err := h.store.GetTask(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if updated.Prompt != "updated prompt" {
		t.Errorf("task.Prompt = %q, want 'updated prompt'", updated.Prompt)
	}

	events, err := h.store.GetEvents(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetEvents: %v", err)
	}
	var found bool
	for _, ev := range events {
		if ev.EventType == store.EventTypePromptRound {
			found = true
		}
	}
	if !found {
		t.Error("expected prompt_round event to be appended")
	}
}

func TestUpdateTaskPromptTool_WrongThreadMode(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newAgentSessionHandlerWithThreads(t)
	created, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "original",
	})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}

	// Use the default thread, which is NOT pinned to any task (spec/file-mode).
	tm := h.agentSession.Sessions()
	threads := tm.List(false)
	threadID := threads[0].ID

	body := strings.NewReader(`{"task_id":"` + created.ID.String() + `","prompt":"new","thread_id":"` + threadID + `"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/tool/update_task_prompt", body)
	h.UpdateTaskPromptTool(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d (wrong mode)", rec.Code, http.StatusUnprocessableEntity)
	}
}

func TestUpdateTaskPromptTool_MismatchedTaskID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	// Create task A (pinned in thread) and task B (sent in request).
	h := newAgentSessionHandlerWithThreads(t)
	taskA, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "A"})
	if err != nil {
		t.Fatalf("CreateTask A: %v", err)
	}
	taskB, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "B"})
	if err != nil {
		t.Fatalf("CreateTask B: %v", err)
	}

	// Pin thread to task A.
	tm := h.agentSession.Sessions()
	threads := tm.List(false)
	threadID := threads[0].ID
	cs, err := tm.Store(threadID)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if err := cs.SaveSession(agentsession.ResumeInfo{FocusedTask: taskA.ID.String()}); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}

	// Send request with task B's ID — should be rejected.
	body := strings.NewReader(`{"task_id":"` + taskB.ID.String() + `","prompt":"new","thread_id":"` + threadID + `"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/tool/update_task_prompt", body)
	h.UpdateTaskPromptTool(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d (mismatched task)", rec.Code, http.StatusUnprocessableEntity)
	}
}

func TestUpdateTaskPromptTool_ResumeHintOnWaiting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newAgentSessionHandlerWithThreads(t)
	created, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{
		Prompt: "original",
	})
	if err != nil {
		t.Fatalf("CreateTaskWithOptions: %v", err)
	}
	if err := h.store.ForceUpdateTaskStatus(ctx, created.ID, store.TaskStatusWaiting); err != nil {
		t.Fatalf("ForceUpdateTaskStatus: %v", err)
	}

	// Pin thread to task.
	tm := h.agentSession.Sessions()
	threads := tm.List(false)
	threadID := threads[0].ID
	cs, err := tm.Store(threadID)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if err := cs.SaveSession(agentsession.ResumeInfo{FocusedTask: created.ID.String()}); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}

	body := strings.NewReader(`{"task_id":"` + created.ID.String() + `","prompt":"updated","thread_id":"` + threadID + `"}`)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/tool/update_task_prompt", body)
	h.UpdateTaskPromptTool(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}

	events, err := h.store.GetEvents(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetEvents: %v", err)
	}
	var payload store.PromptRoundData
	var found bool
	for _, ev := range events {
		if ev.EventType == store.EventTypePromptRound {
			if err := json.Unmarshal(ev.Data, &payload, jsonopt.Read); err != nil {
				t.Fatalf("unmarshal PromptRoundData: %v", err)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("expected prompt_round event")
	}
	if !payload.ResumeHint {
		t.Error("expected ResumeHint=true for waiting task")
	}
}

func TestTaskPromptRefine_TemplateFieldsPopulated(t *testing.T) {
	t.Parallel()
	mgr := prompts.NewManager(t.TempDir())
	d := prompts.RefinementData{
		CreatedAt: "2026-01-01 00:00:00",
		Today:     "2026-04-19",
		AgeDays:   108,
		Status:    "backlog",
		Prompt:    "implement feature X",
	}
	out := mgr.TaskPromptRefine(d)
	if out == "" {
		t.Fatal("TaskPromptRefine returned empty string")
	}
	for _, want := range []string{"implement feature X", "backlog", "2026-01-01"} {
		if !strings.Contains(out, want) {
			t.Errorf("template output missing %q\nfull output:\n%s", want, out)
		}
	}
}

func TestIsTaskLocked_TrueDuringTurn(t *testing.T) {
	t.Parallel()
	h := newAgentSessionHandlerWithThreads(t)
	tm := h.agentSession.Sessions()
	threads := tm.List(false)
	if len(threads) == 0 {
		t.Fatal("expected at least one thread")
	}
	threadID := threads[0].ID

	// Pin the thread to a synthetic task ID.
	const taskID = "00000000-0000-0000-0000-000000000001"
	cs, err := tm.Store(threadID)
	if err != nil {
		t.Fatalf("tm.Store: %v", err)
	}
	if err := cs.SaveSession(agentsession.ResumeInfo{FocusedTask: taskID}); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}

	// Not busy yet — should return false.
	if locked, _ := h.isTaskLockedByAgent(taskID); locked {
		t.Error("isTaskLockedByAgent: want false when not busy")
	}

	// Mark the agent session busy on this thread.
	turn := beginTurn(t, h.agentSession, threadID)

	locked, gotThreadID := h.isTaskLockedByAgent(taskID)
	if !locked {
		t.Error("isTaskLockedByAgent: want true while exec in flight")
	}
	if gotThreadID != threadID {
		t.Errorf("thread_id = %q, want %q", gotThreadID, threadID)
	}

	// A different task ID should not be locked.
	if locked2, _ := h.isTaskLockedByAgent("other-task-id"); locked2 {
		t.Error("isTaskLockedByAgent: want false for unrelated task")
	}

	// Clear busy — should return false again.
	turn.End()
	if locked3, _ := h.isTaskLockedByAgent(taskID); locked3 {
		t.Error("isTaskLockedByAgent: want false after exec ends")
	}
}
