// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/attachment"
)

func newTestStore(t *testing.T) *ConversationStore {
	t.Helper()
	cs, err := NewConversationStore(filepath.Join(t.TempDir(), "test-fp"))
	if err != nil {
		t.Fatalf("NewConversationStore: %v", err)
	}
	return cs
}

// TestConversationStore_LargeRawOutput guards against the bufio.Scanner
// token-too-long regression that made …/agent/messages return 500
// once any single round's raw NDJSON output exceeded 64 KiB. Before the
// fix, a 200 KiB raw_output terminated the scanner with an error and the
// whole history became unreadable.
func TestConversationStore_LargeRawOutput(t *testing.T) {
	cs := newTestStore(t)
	bigRaw := strings.Repeat("x", 200*1024)
	msg := Message{
		Role:      "assistant",
		Content:   "short reply",
		Timestamp: time.Now().UTC().Truncate(time.Millisecond),
		RawOutput: bigRaw,
	}
	if err := cs.AppendMessage(msg); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(msgs) = %d, want 1", len(got))
	}
	if len(got[0].RawOutput) != len(bigRaw) {
		t.Errorf("raw_output round-trip length = %d, want %d",
			len(got[0].RawOutput), len(bigRaw))
	}
}

// TestReadMessages_OversizedRecordSkippedNotTruncating verifies that a single
// oversized record skips only itself and the rest of the history is still read.
// bufio.Scanner could not resume after ErrTooLong, so an oversized record used
// to truncate every subsequent message.
func TestReadMessages_OversizedRecordSkipped(t *testing.T) {
	const maxLen = 1024
	valid1 := `{"role":"user","content":"first"}`
	oversized := `{"role":"assistant","content":"` + strings.Repeat("x", 4*maxLen) + `"}`
	valid2 := `{"role":"user","content":"third"}`
	data := strings.Join([]string{valid1, oversized, valid2}, "\n") + "\n"

	msgs, err := readMessages(strings.NewReader(data), maxLen)
	if err != nil {
		t.Fatalf("readMessages: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("len(msgs) = %d, want 2 (both valid records past the oversized one)", len(msgs))
	}
	if msgs[0].Content != "first" || msgs[1].Content != "third" {
		t.Fatalf("got contents %q, %q; want first, third", msgs[0].Content, msgs[1].Content)
	}
}

// TestReadMessages_FinalLineNoNewline verifies a trailing record without a
// terminating newline is still read.
func TestReadMessages_FinalLineNoNewline(t *testing.T) {
	data := `{"role":"user","content":"a"}` + "\n" + `{"role":"user","content":"b"}`
	msgs, err := readMessages(strings.NewReader(data), maxMessageBytes)
	if err != nil {
		t.Fatalf("readMessages: %v", err)
	}
	if len(msgs) != 2 || msgs[1].Content != "b" {
		t.Fatalf("got %d msgs (last=%q), want 2 (last=b)", len(msgs), msgs[len(msgs)-1].Content)
	}
}

func TestConversationStore_AppendAndRead(t *testing.T) {
	cs := newTestStore(t)

	msgs := []Message{
		{Role: "user", Content: "hello", Timestamp: time.Now().Truncate(time.Millisecond)},
		{Role: "assistant", Content: "hi there", Timestamp: time.Now().Add(time.Second).Truncate(time.Millisecond)},
		{Role: "user", Content: "break down", Timestamp: time.Now().Add(2 * time.Second).Truncate(time.Millisecond), FocusedSpec: "specs/foo.md"},
	}

	for _, m := range msgs {
		if err := cs.AppendMessage(m); err != nil {
			t.Fatalf("AppendMessage: %v", err)
		}
	}

	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}

	if len(got) != 3 {
		t.Fatalf("len(Messages) = %d, want 3", len(got))
	}

	for i, want := range msgs {
		if got[i].Role != want.Role {
			t.Errorf("msg[%d].Role = %q, want %q", i, got[i].Role, want.Role)
		}
		if got[i].Content != want.Content {
			t.Errorf("msg[%d].Content = %q, want %q", i, got[i].Content, want.Content)
		}
		if !got[i].Timestamp.Equal(want.Timestamp) {
			t.Errorf("msg[%d].Timestamp = %v, want %v", i, got[i].Timestamp, want.Timestamp)
		}
		if got[i].FocusedSpec != want.FocusedSpec {
			t.Errorf("msg[%d].FocusedSpec = %q, want %q", i, got[i].FocusedSpec, want.FocusedSpec)
		}
	}
}

func TestConversationStore_RawOutputRoundTrip(t *testing.T) {
	cs := newTestStore(t)

	rawNDJSON := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read"}]}}
{"type":"result","result":"done"}`

	msg := Message{
		Role:      "assistant",
		Content:   "done",
		Timestamp: time.Now().Truncate(time.Millisecond),
		RawOutput: rawNDJSON,
	}
	if err := cs.AppendMessage(msg); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}

	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(Messages) = %d, want 1", len(got))
	}
	if got[0].RawOutput != rawNDJSON {
		t.Errorf("RawOutput = %q, want %q", got[0].RawOutput, rawNDJSON)
	}
}

func TestConversationStore_AppendConcurrent(t *testing.T) {
	cs := newTestStore(t)

	const n = 10
	var wg sync.WaitGroup
	wg.Add(n)
	for range n {
		go func() {
			defer wg.Done()
			_ = cs.AppendMessage(Message{
				Role:      "user",
				Content:   "msg",
				Timestamp: time.Now(),
			})
		}()
	}
	wg.Wait()

	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(got) != n {
		t.Errorf("len(Messages) = %d, want %d", len(got), n)
	}
}

func TestConversationStore_Clear(t *testing.T) {
	cs := newTestStore(t)

	_ = cs.AppendMessage(Message{Role: "user", Content: "a", Timestamp: time.Now()})
	_ = cs.SaveSession(ResumeInfo{SessionID: "s1", LastActive: time.Now()})

	if err := cs.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages after clear: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("len(Messages) after clear = %d, want 0", len(got))
	}

	sess, err := cs.LoadSession()
	if err != nil {
		t.Fatalf("LoadSession after clear: %v", err)
	}
	if sess.SessionID != "" {
		t.Errorf("SessionID after clear = %q, want empty", sess.SessionID)
	}
}

func TestConversationStore_SessionRoundTrip(t *testing.T) {
	cs := newTestStore(t)

	want := ResumeInfo{
		SessionID:   "sess-abc123",
		LastActive:  time.Now().Truncate(time.Millisecond),
		FocusedSpec: "specs/local/foo.md",
	}

	if err := cs.SaveSession(want); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}

	got, err := cs.LoadSession()
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}

	if got.SessionID != want.SessionID {
		t.Errorf("SessionID = %q, want %q", got.SessionID, want.SessionID)
	}
	if !got.LastActive.Equal(want.LastActive) {
		t.Errorf("LastActive = %v, want %v", got.LastActive, want.LastActive)
	}
	if got.FocusedSpec != want.FocusedSpec {
		t.Errorf("FocusedSpec = %q, want %q", got.FocusedSpec, want.FocusedSpec)
	}
}

func TestConversationStore_LoadSession_Missing(t *testing.T) {
	cs := newTestStore(t)

	got, err := cs.LoadSession()
	if err != nil {
		t.Fatalf("LoadSession from empty dir: %v", err)
	}
	if got.SessionID != "" {
		t.Errorf("SessionID = %q, want empty", got.SessionID)
	}
	if !got.LastActive.IsZero() {
		t.Errorf("LastActive = %v, want zero", got.LastActive)
	}
}

// TestMessageFocusedTask_SerDe verifies that FocusedTask round-trips through
// the NDJSON log and that old records without the field read back as "".
func TestMessageFocusedTask_SerDe(t *testing.T) {
	cs := newTestStore(t)

	taskID := "11111111-1111-1111-1111-111111111111"
	msg := Message{
		Role:        "user",
		Content:     "hello task",
		Timestamp:   time.Now().Truncate(time.Millisecond),
		FocusedTask: taskID,
	}
	if err := cs.AppendMessage(msg); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}

	// Append a legacy-style record (no focused_task field).
	legacyLine := `{"role":"user","content":"legacy","timestamp":"2026-01-01T00:00:00Z"}` + "\n"
	path := filepath.Join(cs.dir, messagesFile)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := f.WriteString(legacyLine); err != nil {
		t.Fatalf("write legacy: %v", err)
	}
	_ = f.Close()

	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(Messages) = %d, want 2", len(got))
	}
	if got[0].FocusedTask != taskID {
		t.Errorf("msg[0].FocusedTask = %q, want %q", got[0].FocusedTask, taskID)
	}
	if got[1].FocusedTask != "" {
		t.Errorf("msg[1].FocusedTask = %q, want empty (legacy back-compat)", got[1].FocusedTask)
	}

	// Also verify ResumeInfo round-trips FocusedTask.
	sess := ResumeInfo{FocusedTask: taskID}
	if err := cs.SaveSession(sess); err != nil {
		t.Fatalf("SaveSession: %v", err)
	}
	loaded, err := cs.LoadSession()
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}
	if loaded.FocusedTask != taskID {
		t.Errorf("ResumeInfo.FocusedTask = %q, want %q", loaded.FocusedTask, taskID)
	}
}

func TestConversationStore_MalformedLines(t *testing.T) {
	cs := newTestStore(t)

	// Write a file with a mix of valid and invalid lines.
	content := `{"role":"user","content":"good1","timestamp":"2026-04-03T10:00:00Z"}
not valid json
{"role":"assistant","content":"good2","timestamp":"2026-04-03T10:01:00Z"}
{broken
`
	path := filepath.Join(cs.dir, messagesFile)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(Messages) = %d, want 2 (skipping malformed lines)", len(got))
	}
	if got[0].Content != "good1" {
		t.Errorf("msg[0].Content = %q, want %q", got[0].Content, "good1")
	}
	if got[1].Content != "good2" {
		t.Errorf("msg[1].Content = %q, want %q", got[1].Content, "good2")
	}
}

func TestConversationStore_MessagesEmpty(t *testing.T) {
	cs := newTestStore(t)

	got, err := cs.Messages()
	if err != nil {
		t.Fatalf("Messages from empty store: %v", err)
	}
	if got != nil {
		t.Errorf("Messages = %v, want nil for empty store", got)
	}
}

func TestConversationStore_ClearEmpty(t *testing.T) {
	cs := newTestStore(t)
	// Clearing an empty store should not error.
	if err := cs.Clear(); err != nil {
		t.Fatalf("Clear empty store: %v", err)
	}
}

func TestRuntimeConversation(t *testing.T) {
	p := New(Config{
		Fingerprint: "test123",
		ConfigDir:   t.TempDir(),
	})
	tm := p.Sessions()
	if tm == nil {
		t.Fatal("Sessions() = nil, want a thread manager when ConfigDir is set")
	}
	if _, err := tm.Store(tm.ActiveID()); err != nil {
		t.Errorf("Store(ActiveID()) = %v, want a conversation store", err)
	}
}

func TestRuntimeConversation_NoConfigDir(t *testing.T) {
	p := New(Config{Fingerprint: "test123"})
	if p.Sessions() != nil {
		t.Error("Sessions() should be nil when ConfigDir is empty")
	}
}

func TestExtractSessionID(t *testing.T) {
	raw := `{"type":"init","session_id":"sess-abc123"}
{"result":"hello","stop_reason":"end_turn"}`
	got := ExtractSessionID([]byte(raw))
	if got != "sess-abc123" {
		t.Errorf("ExtractSessionID = %q, want %q", got, "sess-abc123")
	}
}

func TestExtractSessionID_ThreadID(t *testing.T) {
	raw := `{"thread_id":"thread-xyz"}`
	got := ExtractSessionID([]byte(raw))
	if got != "thread-xyz" {
		t.Errorf("ExtractSessionID = %q, want %q", got, "thread-xyz")
	}
}

func TestExtractSessionID_Empty(t *testing.T) {
	got := ExtractSessionID([]byte("no json here"))
	if got != "" {
		t.Errorf("ExtractSessionID = %q, want empty", got)
	}
}

func TestExtractResultText(t *testing.T) {
	raw := `{"type":"system","session_id":"sess-abc"}
{"type":"result","result":"Here is the summary.","stop_reason":"end_turn"}`
	got := ExtractResultText([]byte(raw))
	if got != "Here is the summary." {
		t.Errorf("ExtractResultText = %q, want %q", got, "Here is the summary.")
	}
}

func TestExtractResultText_AssistantMessage(t *testing.T) {
	raw := `{"type":"assistant","message":{"content":[{"type":"text","text":"Hello world"}]}}`
	got := ExtractResultText([]byte(raw))
	if got != "Hello world" {
		t.Errorf("ExtractResultText = %q, want %q", got, "Hello world")
	}
}

func TestExtractResultText_Empty(t *testing.T) {
	got := ExtractResultText([]byte("no json here"))
	if got != "" {
		t.Errorf("ExtractResultText = %q, want empty", got)
	}
}

// --- BuildHistoryContext ---

func TestBuildHistoryContext_Empty(t *testing.T) {
	cs := newTestStore(t)
	got := cs.BuildHistoryContext()
	if got != "" {
		t.Errorf("expected empty string for empty store, got %q", got)
	}
}

func TestBuildHistoryContext_WithMessages(t *testing.T) {
	cs := newTestStore(t)
	_ = cs.AppendMessage(Message{Role: "user", Content: "hello", Timestamp: time.Now()})
	_ = cs.AppendMessage(Message{Role: "assistant", Content: "hi there", Timestamp: time.Now()})

	got := cs.BuildHistoryContext()
	if !strings.Contains(got, "User: hello") {
		t.Errorf("expected user message, got %q", got)
	}
	if !strings.Contains(got, "Assistant: hi there") {
		t.Errorf("expected assistant message, got %q", got)
	}
	if !strings.Contains(got, "[Previous conversation context") {
		t.Errorf("expected header, got %q", got)
	}
}

// An agent that has forgotten a chat finds what was given to the one before it.
func TestBuildHistoryContext_NamesTheFiles(t *testing.T) {
	cs := newTestStore(t)
	_ = cs.AppendMessage(Message{Role: "user", Content: "like this", Files: []attachment.File{{Name: "image.png"}}})
	if got, want := cs.BuildHistoryContext(), filepath.Join("files", "image.png"); !strings.Contains(got, want) {
		t.Errorf("got %q without %s", got, want)
	}
}

func TestBuildHistoryContext_TruncatesLongContent(t *testing.T) {
	cs := newTestStore(t)
	longContent := strings.Repeat("x", 600)
	_ = cs.AppendMessage(Message{Role: "user", Content: longContent, Timestamp: time.Now()})

	got := cs.BuildHistoryContext()
	// Content is truncated to 500 runes with a trailing ellipsis.
	if !strings.Contains(got, "\u2026") {
		t.Errorf("expected truncated content with an ellipsis, got len=%d", len(got))
	}
	if strings.Contains(got, strings.Repeat("x", 501)) {
		t.Error("content should be truncated to 500 chars")
	}
}

// TestBuildHistoryContext_TruncationPreservesUTF8 verifies message content is
// cut on a rune boundary. Byte-index truncation of CJK content emits a partial
// UTF-8 sequence into the history block handed to the agent.
func TestBuildHistoryContext_TruncationPreservesUTF8(t *testing.T) {
	cs := newTestStore(t)
	// 600 x U+6C49 is 1800 bytes; a 500-byte cut falls inside the 167th rune.
	_ = cs.AppendMessage(Message{Role: "user", Content: strings.Repeat("\u6c49", 600), Timestamp: time.Now()})

	got := cs.BuildHistoryContext()
	if !utf8.ValidString(got) {
		t.Fatalf("history context is not valid UTF-8: %q", got)
	}
	if want := strings.Repeat("\u6c49", 500) + "\u2026"; !strings.Contains(got, want) {
		t.Errorf("expected content truncated to 500 runes plus ellipsis, got %q", got)
	}
}

func TestBuildHistoryContext_CapsAt20Messages(t *testing.T) {
	cs := newTestStore(t)
	for i := range 25 {
		_ = cs.AppendMessage(Message{
			Role:      "user",
			Content:   "msg" + string(rune('A'+i)),
			Timestamp: time.Now(),
		})
	}

	got := cs.BuildHistoryContext()
	// First 5 messages (A-E) should be dropped; F onward should be present.
	if strings.Contains(got, "msgA") {
		t.Error("expected oldest messages to be dropped")
	}
}

// --- IsStaleSessionError ---

func TestIsStaleSessionError_True(t *testing.T) {
	raw := `{"type":"result","is_error":true,"errors":["invalid session ID"],"result":""}`
	if !IsStaleSessionError([]byte(raw)) {
		t.Error("expected true for stale session error")
	}
}

func TestIsStaleSessionError_TrueInResult(t *testing.T) {
	raw := `{"type":"result","is_error":true,"result":"Could not find session ID abc"}`
	if !IsStaleSessionError([]byte(raw)) {
		t.Error("expected true for session ID in result text")
	}
}

func TestIsStaleSessionError_False(t *testing.T) {
	raw := `{"type":"result","is_error":true,"errors":["rate limit exceeded"]}`
	if IsStaleSessionError([]byte(raw)) {
		t.Error("expected false for non-session error")
	}
}

func TestIsStaleSessionError_NotError(t *testing.T) {
	raw := `{"type":"result","is_error":false,"result":"ok"}`
	if IsStaleSessionError([]byte(raw)) {
		t.Error("expected false for non-error result")
	}
}

func TestIsStaleSessionError_Empty(t *testing.T) {
	if IsStaleSessionError([]byte("")) {
		t.Error("expected false for empty input")
	}
}

// --- IsErrorResult ---

func TestIsErrorResult_True(t *testing.T) {
	raw := `{"type":"system","data":"init"}
{"type":"result","is_error":true,"result":"something broke"}`
	if !IsErrorResult([]byte(raw)) {
		t.Error("expected true for error result")
	}
}

func TestIsErrorResult_False(t *testing.T) {
	raw := `{"type":"result","is_error":false,"result":"all good"}`
	if IsErrorResult([]byte(raw)) {
		t.Error("expected false for non-error result")
	}
}

func TestIsErrorResult_NoResultLine(t *testing.T) {
	raw := `{"type":"assistant","message":{"content":[]}}`
	if IsErrorResult([]byte(raw)) {
		t.Error("expected false when no result line exists")
	}
}

func TestIsErrorResult_Empty(t *testing.T) {
	if IsErrorResult([]byte("")) {
		t.Error("expected false for empty input")
	}
}

// --- LoadSession error paths ---

func TestLoadSession_CorruptJSON(t *testing.T) {
	cs := newTestStore(t)
	// Write corrupt JSON to session file.
	path := filepath.Join(cs.dir, sessionFile)
	if err := os.WriteFile(path, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := cs.LoadSession()
	if err == nil {
		t.Error("expected error for corrupt session JSON")
	}
}

func TestLoadSession_ReadError(t *testing.T) {
	cs := newTestStore(t)
	// Make the session file a directory to trigger a read error.
	path := filepath.Join(cs.dir, sessionFile)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := cs.LoadSession()
	if err == nil {
		t.Error("expected error when session file is a directory")
	}
}

func TestNewConversationStore_MkdirError(t *testing.T) {
	// Use a file path as the config dir to trigger MkdirAll failure.
	tmpFile := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(tmpFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := NewConversationStore(filepath.Join(tmpFile, "fp"))
	if err == nil {
		t.Error("expected error when config dir path is a file")
	}
}

func TestMessages_OpenError(t *testing.T) {
	cs := newTestStore(t)
	// Make the messages file a directory to trigger open error.
	path := filepath.Join(cs.dir, messagesFile)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := cs.Messages()
	if err == nil {
		t.Error("expected error when messages file is a directory")
	}
}

func TestAppendMessage_OpenError(t *testing.T) {
	cs := newTestStore(t)
	// Make the messages file a directory to trigger open error.
	path := filepath.Join(cs.dir, messagesFile)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	err := cs.AppendMessage(Message{Role: "user", Content: "test", Timestamp: time.Now()})
	if err == nil {
		t.Error("expected error when messages file is a directory")
	}
}

func TestClear_RemoveError(t *testing.T) {
	cs := newTestStore(t)
	// Create a subdirectory named as the messages file to trigger Remove error.
	path := filepath.Join(cs.dir, messagesFile)
	subDir := filepath.Join(path, "subfile")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	err := cs.Clear()
	if err == nil {
		t.Error("expected error when messages file is a non-empty directory")
	}
}
