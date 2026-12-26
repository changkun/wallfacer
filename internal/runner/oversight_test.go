// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// ---------------------------------------------------------------------------
// buildTurnTimestamps
// ---------------------------------------------------------------------------

// TestBuildTurnTimestampsEmpty verifies that an empty event list produces an
// empty timestamp map.
func TestBuildTurnTimestampsEmpty(t *testing.T) {
	t.Parallel()
	ts := buildTurnTimestamps(nil)
	if len(ts) != 0 {
		t.Fatalf("expected empty map, got %v", ts)
	}
}

// TestBuildTurnTimestampsCountsAgentTurnSpanStarts verifies that each
// span_start event for the "agent_turn" phase maps to consecutive turn
// numbers, and that their timestamps represent agent start times.
func TestBuildTurnTimestampsCountsAgentTurnSpanStarts(t *testing.T) {
	t.Parallel()
	t1 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 1, 15, 10, 5, 0, 0, time.UTC)

	span1, _ := json.Marshal(store.SpanData{Phase: "agent_turn", Label: "agent_turn_1"}, jsonopt.Write)
	span2, _ := json.Marshal(store.SpanData{Phase: "agent_turn", Label: "agent_turn_2"}, jsonopt.Write)
	events := []store.TaskEvent{
		{EventType: store.EventTypeStateChange, CreatedAt: t1.Add(-1 * time.Second)},
		{EventType: store.EventTypeSpanStart, Data: span1, CreatedAt: t1},
		{EventType: store.EventTypeSystem, CreatedAt: t1.Add(30 * time.Second)},
		{EventType: store.EventTypeOutput, CreatedAt: t1.Add(60 * time.Second)}, // output events are ignored
		{EventType: store.EventTypeSpanStart, Data: span2, CreatedAt: t2},
	}
	ts := buildTurnTimestamps(events)
	if len(ts) != 2 {
		t.Fatalf("expected 2 turn timestamps, got %d: %v", len(ts), ts)
	}
	if !ts[1].Equal(t1) {
		t.Fatalf("turn 1 timestamp: expected %v, got %v", t1, ts[1])
	}
	if !ts[2].Equal(t2) {
		t.Fatalf("turn 2 timestamp: expected %v, got %v", t2, ts[2])
	}
}

// TestBuildTurnTimestampsIgnoresNonAgentTurnPhases verifies that span_start
// events for other phases (e.g. "worktree_setup", "commit") are not counted.
func TestBuildTurnTimestampsIgnoresNonAgentTurnPhases(t *testing.T) {
	t.Parallel()
	t1 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 1, 15, 10, 5, 0, 0, time.UTC)

	worktreeSpan, _ := json.Marshal(store.SpanData{Phase: "worktree_setup", Label: "worktree_setup"}, jsonopt.Write)
	agentSpan, _ := json.Marshal(store.SpanData{Phase: "agent_turn", Label: "agent_turn_1"}, jsonopt.Write)
	commitSpan, _ := json.Marshal(store.SpanData{Phase: "commit", Label: "commit"}, jsonopt.Write)
	events := []store.TaskEvent{
		{EventType: store.EventTypeSpanStart, Data: worktreeSpan, CreatedAt: t1.Add(-5 * time.Second)}, // not counted
		{EventType: store.EventTypeSpanStart, Data: agentSpan, CreatedAt: t1},                          // counted: turn 1
		{EventType: store.EventTypeOutput, CreatedAt: t1.Add(30 * time.Second)},                        // ignored
		{EventType: store.EventTypeSpanStart, Data: commitSpan, CreatedAt: t2},                         // not counted
	}
	ts := buildTurnTimestamps(events)
	if len(ts) != 1 {
		t.Fatalf("expected 1 turn timestamp, got %d: %v", len(ts), ts)
	}
	if !ts[1].Equal(t1) {
		t.Fatalf("turn 1 timestamp: expected %v, got %v", t1, ts[1])
	}
}

// TestBuildTurnTimestampsIgnoresNewInstrumentedPhases verifies that the new
// instrumentation phases — board_context, feedback_waiting, worktree_cleanup —
// are not counted as agent turns by buildTurnTimestamps.
func TestBuildTurnTimestampsIgnoresNewInstrumentedPhases(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t1 := time.Date(2024, 1, 15, 10, 1, 0, 0, time.UTC)
	t2 := time.Date(2024, 1, 15, 10, 2, 0, 0, time.UTC)

	boardSpan, _ := json.Marshal(store.SpanData{Phase: "board_context", Label: "board_context"}, jsonopt.Write)
	boardRefreshSpan, _ := json.Marshal(store.SpanData{Phase: "board_context", Label: "board_context_1"}, jsonopt.Write)
	feedbackSpan, _ := json.Marshal(store.SpanData{Phase: "feedback_waiting", Label: "feedback_waiting"}, jsonopt.Write)
	cleanupSpan, _ := json.Marshal(store.SpanData{Phase: "worktree_cleanup", Label: "worktree_cleanup"}, jsonopt.Write)
	agentSpan, _ := json.Marshal(store.SpanData{Phase: "agent_turn", Label: "implementation_1"}, jsonopt.Write)

	events := []store.TaskEvent{
		{EventType: store.EventTypeSpanStart, Data: boardSpan, CreatedAt: t0},                                    // not counted
		{EventType: store.EventTypeSpanEnd, Data: boardSpan, CreatedAt: t0.Add(100 * time.Millisecond)},          // not counted
		{EventType: store.EventTypeSpanStart, Data: boardRefreshSpan, CreatedAt: t0.Add(200 * time.Millisecond)}, // not counted
		{EventType: store.EventTypeSpanStart, Data: agentSpan, CreatedAt: t1},                                    // counted: turn 1
		{EventType: store.EventTypeSpanStart, Data: feedbackSpan, CreatedAt: t1.Add(30 * time.Second)},           // not counted
		{EventType: store.EventTypeSpanEnd, Data: feedbackSpan, CreatedAt: t2},                                   // not counted
		{EventType: store.EventTypeSpanStart, Data: cleanupSpan, CreatedAt: t2.Add(1 * time.Second)},             // not counted
	}
	ts := buildTurnTimestamps(events)
	if len(ts) != 1 {
		t.Fatalf("expected 1 turn timestamp (only agent_turn counted), got %d: %v", len(ts), ts)
	}
	if !ts[1].Equal(t1) {
		t.Fatalf("turn 1 timestamp: expected %v, got %v", t1, ts[1])
	}
}

// ---------------------------------------------------------------------------
// fillMissingPhaseTimestamps
// ---------------------------------------------------------------------------

// TestFillMissingPhaseTimestampsAllZero verifies that when every phase has a
// zero timestamp, proportional timestamps from the activity log are assigned.
func TestFillMissingPhaseTimestampsAllZero(t *testing.T) {
	t.Parallel()
	t1 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 1, 15, 10, 5, 0, 0, time.UTC)
	activities := []turnActivity{
		{Turn: 1, Timestamp: t1},
		{Turn: 2, Timestamp: t2},
	}
	phases := []store.OversightPhase{
		{Title: "Phase A"}, // zero timestamp
		{Title: "Phase B"}, // zero timestamp
	}
	result := fillMissingPhaseTimestamps(phases, activities)
	if result[0].Timestamp.IsZero() {
		t.Fatal("phase A should have received a timestamp")
	}
	if result[1].Timestamp.IsZero() {
		t.Fatal("phase B should have received a timestamp")
	}
	// Phase A anchors to turn 0 (first turn), phase B to turn 1.
	if !result[0].Timestamp.Equal(t1) {
		t.Fatalf("phase A timestamp: expected %v, got %v", t1, result[0].Timestamp)
	}
	if !result[1].Timestamp.Equal(t2) {
		t.Fatalf("phase B timestamp: expected %v, got %v", t2, result[1].Timestamp)
	}
}

// TestFillMissingPhaseTimestampsPartialValid verifies that when at least one
// phase has a non-zero timestamp the slice is returned unchanged.
func TestFillMissingPhaseTimestampsPartialValid(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t1 := time.Date(2024, 1, 15, 10, 3, 0, 0, time.UTC)
	activities := []turnActivity{{Turn: 1, Timestamp: t0}, {Turn: 2, Timestamp: t1}}
	phases := []store.OversightPhase{
		{Title: "Phase A", Timestamp: t0}, // already set
		{Title: "Phase B"},                // zero timestamp
	}
	result := fillMissingPhaseTimestamps(phases, activities)
	// Phase B should remain zero — partial valid means we trust the provided data.
	if !result[0].Timestamp.Equal(t0) {
		t.Fatalf("phase A timestamp should be unchanged: %v", result[0].Timestamp)
	}
	if !result[1].Timestamp.IsZero() {
		t.Fatalf("phase B should remain zero when partial valid, got %v", result[1].Timestamp)
	}
}

// TestFillMissingPhaseTimestampsAllSameNonZero verifies that when multiple
// phases all carry the same non-zero timestamp, the timestamps are treated as
// degenerate model output and rebalanced across the activity log.
func TestFillMissingPhaseTimestampsAllSameNonZero(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t1 := time.Date(2024, 1, 15, 10, 3, 0, 0, time.UTC)
	t2 := time.Date(2024, 1, 15, 10, 6, 0, 0, time.UTC)
	activities := []turnActivity{
		{Turn: 1, Timestamp: t0},
		{Turn: 2, Timestamp: t1},
		{Turn: 3, Timestamp: t2},
	}
	phases := []store.OversightPhase{
		{Title: "Phase A", Timestamp: t0},
		{Title: "Phase B", Timestamp: t0},
		{Title: "Phase C", Timestamp: t0},
	}

	result := fillMissingPhaseTimestamps(phases, activities)

	if !result[0].Timestamp.Equal(t0) {
		t.Fatalf("phase A timestamp: expected %v, got %v", t0, result[0].Timestamp)
	}
	if !result[1].Timestamp.Equal(t1) {
		t.Fatalf("phase B timestamp: expected %v, got %v", t1, result[1].Timestamp)
	}
	if !result[2].Timestamp.Equal(t2) {
		t.Fatalf("phase C timestamp: expected %v, got %v", t2, result[2].Timestamp)
	}
}

// TestFillMissingPhaseTimestampsEmptyActivities verifies that an empty
// activities slice leaves phases unchanged.
func TestFillMissingPhaseTimestampsEmptyActivities(t *testing.T) {
	t.Parallel()
	phases := []store.OversightPhase{{Title: "Phase A"}}
	result := fillMissingPhaseTimestamps(phases, nil)
	if !result[0].Timestamp.IsZero() {
		t.Fatalf("expected zero timestamp with no activities, got %v", result[0].Timestamp)
	}
}

// ---------------------------------------------------------------------------
// formatActivityLog
// ---------------------------------------------------------------------------

// TestFormatActivityLogEmpty verifies that an empty activity list produces an
// empty string.
func TestFormatActivityLogEmpty(t *testing.T) {
	t.Parallel()
	result := formatActivityLog(nil)
	if result != "" {
		t.Fatalf("expected empty string for nil activities, got %q", result)
	}
}

// TestFormatActivityLogSingleTurn verifies basic formatting of a single turn.
func TestFormatActivityLogSingleTurn(t *testing.T) {
	t.Parallel()
	ts := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	activities := []turnActivity{
		{
			Turn:      1,
			Timestamp: ts,
			TextNotes: []string{"Exploring the codebase"},
			ToolCalls: []string{"Read(/workspace/main.go)", "Glob(**/*.go)"},
		},
	}
	result := formatActivityLog(activities)
	if result == "" {
		t.Fatal("expected non-empty result")
	}
	// Should contain turn header.
	if !containsStr(result, "[Turn 1") {
		t.Errorf("expected turn header in output, got: %q", result)
	}
	// Should contain text note.
	if !containsStr(result, "Exploring the codebase") {
		t.Errorf("expected text note in output, got: %q", result)
	}
	// Should contain tool call.
	if !containsStr(result, "Read(/workspace/main.go)") {
		t.Errorf("expected tool call in output, got: %q", result)
	}
}

func containsStr(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		func() bool {
			for i := 0; i <= len(s)-len(substr); i++ {
				if s[i:i+len(substr)] == substr {
					return true
				}
			}
			return false
		}())
}

// ---------------------------------------------------------------------------
// parseOversightResult
// ---------------------------------------------------------------------------

// TestParseOversightResultValid verifies that valid JSON is parsed into phases.
func TestParseOversightResultValid(t *testing.T) {
	t.Parallel()
	raw := `{
		"phases": [
			{
				"timestamp": "2024-01-15T10:00:00Z",
				"title": "Explored codebase",
				"summary": "The agent read key files",
				"tools_used": ["Read", "Glob"],
				"actions": ["Read main.go", "Listed Go files"]
			},
			{
				"timestamp": "2024-01-15T10:05:00Z",
				"title": "Implemented feature",
				"summary": "Added the new handler",
				"tools_used": ["Write", "Edit"],
				"actions": ["Created handler.go"]
			}
		]
	}`

	phases, err := parseOversightResult(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(phases) != 2 {
		t.Fatalf("expected 2 phases, got %d", len(phases))
	}
	if phases[0].Title != "Explored codebase" {
		t.Fatalf("unexpected title: %q", phases[0].Title)
	}
	if len(phases[0].ToolsUsed) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(phases[0].ToolsUsed))
	}
	if phases[0].ToolsUsed[0] != "Read" {
		t.Fatalf("unexpected tool: %q", phases[0].ToolsUsed[0])
	}
	if len(phases[0].Actions) != 2 {
		t.Fatalf("expected 2 actions, got %d", len(phases[0].Actions))
	}
	// Timestamp should be parsed.
	expected := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	if !phases[0].Timestamp.Equal(expected) {
		t.Fatalf("unexpected timestamp: %v (expected %v)", phases[0].Timestamp, expected)
	}
}

// TestParseOversightResultWithCommands verifies that Bash commands are preserved
// in the commands field and not conflated with tools_used.
func TestParseOversightResultWithCommands(t *testing.T) {
	t.Parallel()
	raw := `{
		"phases": [
			{
				"timestamp": "2024-01-15T10:00:00Z",
				"title": "Ran tests and committed",
				"summary": "Ran the test suite and committed changes.",
				"tools_used": ["Bash", "Read"],
				"commands": ["go test ./...", "git add -A", "git commit -m \"fix: auth handler\""],
				"actions": ["Ran Go tests", "Committed changes"]
			}
		]
	}`

	phases, err := parseOversightResult(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(phases) != 1 {
		t.Fatalf("expected 1 phase, got %d", len(phases))
	}
	if len(phases[0].Commands) != 3 {
		t.Fatalf("expected 3 commands, got %d: %v", len(phases[0].Commands), phases[0].Commands)
	}
	if phases[0].Commands[0] != "go test ./..." {
		t.Fatalf("unexpected first command: %q", phases[0].Commands[0])
	}
	if phases[0].Commands[2] != `git commit -m "fix: auth handler"` {
		t.Fatalf("unexpected third command: %q", phases[0].Commands[2])
	}
}

// TestParseOversightResultCommandsAbsent verifies that a phase without Bash
// calls has a nil/empty commands slice.
func TestParseOversightResultCommandsAbsent(t *testing.T) {
	t.Parallel()
	raw := `{"phases":[{"title":"Read files","summary":"Explored code","tools_used":["Read"],"actions":["Read main.go"]}]}`
	phases, err := parseOversightResult(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(phases) != 1 {
		t.Fatalf("expected 1 phase, got %d", len(phases))
	}
	if len(phases[0].Commands) != 0 {
		t.Fatalf("expected no commands, got %v", phases[0].Commands)
	}
}

// TestParseOversightResultMarkdownFences verifies that markdown code fences
// are stripped before parsing.
func TestParseOversightResultMarkdownFences(t *testing.T) {
	t.Parallel()
	raw := "```json\n" + `{"phases":[{"title":"Phase one","summary":"did stuff","tools_used":["Read"],"actions":["Read file"]}]}` + "\n```"
	phases, err := parseOversightResult(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(phases) != 1 {
		t.Fatalf("expected 1 phase, got %d", len(phases))
	}
	if phases[0].Title != "Phase one" {
		t.Fatalf("unexpected title: %q", phases[0].Title)
	}
}

// TestParseOversightResultPreamble verifies that text before the JSON object
// is skipped.
func TestParseOversightResultPreamble(t *testing.T) {
	t.Parallel()
	raw := `Here is the structured summary:
{"phases":[{"title":"Phase one","summary":"did stuff","tools_used":["Read"],"actions":["Read file"]}]}`
	phases, err := parseOversightResult(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(phases) != 1 {
		t.Fatalf("expected 1 phase, got %d", len(phases))
	}
}

// TestParseOversightResultBareArray verifies that a bare JSON array of phase
// objects (without a wrapping {"phases": ...} envelope) is parsed correctly.
// This covers the case where the oversight agent returns [{"title":...}, ...]
// instead of {"phases": [{"title":...}, ...]}.
func TestParseOversightResultBareArray(t *testing.T) {
	t.Parallel()
	raw := `[
		{
			"timestamp": "2024-01-15T10:00:00Z",
			"title": "Explored codebase",
			"summary": "The agent read key files",
			"tools_used": ["Read", "Glob"],
			"actions": ["Read main.go", "Listed Go files"]
		},
		{
			"timestamp": "2024-01-15T10:05:00Z",
			"title": "Implemented feature",
			"summary": "Added the new handler",
			"tools_used": ["Write"],
			"commands": ["go build ./..."],
			"actions": ["Created handler.go"]
		}
	]`

	phases, err := parseOversightResult(raw)
	if err != nil {
		t.Fatalf("unexpected error for bare array: %v", err)
	}
	if len(phases) != 2 {
		t.Fatalf("expected 2 phases, got %d", len(phases))
	}
	if phases[0].Title != "Explored codebase" {
		t.Fatalf("unexpected first phase title: %q", phases[0].Title)
	}
	if phases[1].Title != "Implemented feature" {
		t.Fatalf("unexpected second phase title: %q", phases[1].Title)
	}
	if len(phases[1].Commands) != 1 || phases[1].Commands[0] != "go build ./..." {
		t.Fatalf("unexpected commands in second phase: %v", phases[1].Commands)
	}
	expected := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	if !phases[0].Timestamp.Equal(expected) {
		t.Fatalf("unexpected timestamp: %v (expected %v)", phases[0].Timestamp, expected)
	}
}

// TestParseOversightResultInvalid verifies that clearly invalid JSON returns
// an error.
func TestParseOversightResultInvalid(t *testing.T) {
	t.Parallel()
	_, err := parseOversightResult("this is not json at all")
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

// TestParseOversightResultEmptyPhases verifies that an empty phases array
// is valid and returns an empty slice.
func TestParseOversightResultEmptyPhases(t *testing.T) {
	t.Parallel()
	phases, err := parseOversightResult(`{"phases":[]}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(phases) != 0 {
		t.Fatalf("expected 0 phases, got %d", len(phases))
	}
}

func TestParseOversightResultEmptyText(t *testing.T) {
	t.Parallel()
	phases, err := parseOversightResult("   ")
	if err != nil {
		t.Fatalf("unexpected error for whitespace result: %v", err)
	}
	if len(phases) != 0 {
		t.Fatalf("expected 0 phases for empty output, got %d", len(phases))
	}
}

// ---------------------------------------------------------------------------
// GenerateOversight — integration (uses fake agent)
// ---------------------------------------------------------------------------

const oversightOutput = `{"result":"{\"phases\":[{\"timestamp\":\"2024-01-15T10:00:00Z\",\"title\":\"Explored codebase\",\"summary\":\"Read key files\",\"tools_used\":[\"Read\"],\"actions\":[\"Read main.go\"]}]}","session_id":"s1","stop_reason":"end_turn","is_error":false}`
const oversightOutputEmptyResult = `{"result":"","session_id":"s1","stop_reason":"end_turn","is_error":false}`
const oversightOutputWithUsage = `{"result":"{\"phases\":[{\"timestamp\":\"2024-01-15T10:00:00Z\",\"title\":\"Explored codebase\",\"summary\":\"Read key files\",\"tools_used\":[\"Read\"],\"actions\":[\"Read main.go\"]}]}","session_id":"s1","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.001,"usage":{"input_tokens":123,"output_tokens":45}}`

// TestGenerateOversightSuccess verifies that GenerateOversight saves a ready
// oversight when the agent succeeds and produces valid structured JSON.
func TestGenerateOversightSuccess(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, oversightOutput, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Add feature X", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	// Write a fake turn file so buildActivityLog has something to process.
	outputsDir := filepath.Join(s.DataDir(), task.ID.String(), "outputs")
	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		t.Fatal(err)
	}
	turnData := `{"type":"assistant","message":{"content":[{"type":"text","text":"Starting work"}]}}`
	if err := os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(turnData), 0644); err != nil {
		t.Fatal(err)
	}

	r.GenerateOversight(task.ID)

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error reading oversight: %v", err)
	}
	if oversight.Status != store.OversightStatusReady {
		t.Fatalf("expected status=ready, got %q (error: %s)", oversight.Status, oversight.Error)
	}
	if len(oversight.Phases) == 0 {
		t.Fatal("expected at least one phase")
	}
	if oversight.Phases[0].Title != "Explored codebase" {
		t.Fatalf("unexpected phase title: %q", oversight.Phases[0].Title)
	}
}

// failingListBackend is a storage backend whose blob listing fails. A path that
// is a file where a directory is expected fails the listing on Unix and lists
// as empty on Windows, so the fault is injected at the backend instead.
type failingListBackend struct {
	store.StorageBackend
	err error
}

func (b failingListBackend) ListBlobs(uuid.UUID, string) ([]string, error) {
	return nil, b.err
}

// TestGenerateOversightReportsAFailedOutputListing fails the listing of a
// task's turn outputs and checks the oversight records that failure. Reported
// as "no agent activity found", a storage fault reads as a task that never
// ran.
func TestGenerateOversightReportsAFailedOutputListing(t *testing.T) {
	t.Parallel()
	backend, err := store.NewFilesystemBackend(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewStore(t, failingListBackend{StorageBackend: backend, err: errors.New("the disk is gone")})
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(s, RunnerConfig{AgentNice: -1, WorktreesDir: t.TempDir()})
	t.Cleanup(r.Shutdown)

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "Add feature X", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	r.GenerateOversight(task.ID)

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("read oversight: %v", err)
	}
	if oversight.Status != store.OversightStatusFailed {
		t.Fatalf("status = %q, want failed", oversight.Status)
	}
	if want := "build activity log: list turn outputs: the disk is gone"; oversight.Error != want {
		t.Errorf("error = %q, want %q", oversight.Error, want)
	}
}

// TestGenerateOversightAcceptsValidOutputOnNonZeroExit verifies that oversight
// generation still succeeds when the agent exits non-zero after emitting a
// valid final result payload.
func TestGenerateOversightAcceptsValidOutputOnNonZeroExit(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, oversightOutput, 1)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Add feature X", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	outputsDir := filepath.Join(s.DataDir(), task.ID.String(), "outputs")
	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		t.Fatal(err)
	}
	turnData := `{"type":"assistant","message":{"content":[{"type":"text","text":"Starting work"}]}}`
	if err := os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(turnData), 0644); err != nil {
		t.Fatal(err)
	}

	r.GenerateOversight(task.ID)

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error reading oversight: %v", err)
	}
	if oversight.Status != store.OversightStatusReady {
		t.Fatalf("expected status=ready, got %q (error: %s)", oversight.Status, oversight.Error)
	}
	if len(oversight.Phases) == 0 {
		t.Fatal("expected at least one phase")
	}
	if oversight.Phases[0].Title != "Explored codebase" {
		t.Fatalf("unexpected phase title: %q", oversight.Phases[0].Title)
	}
}

// TestGenerateOversightAgentError verifies that GenerateOversight saves a
// failed status when the agent exits non-zero with no output.
func TestGenerateOversightAgentError(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, "", 1)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Task with failing oversight", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	// Write a turn file so it gets past the "no activity" check.
	outputsDir := filepath.Join(s.DataDir(), task.ID.String(), "outputs")
	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		t.Fatal(err)
	}
	turnData := `{"type":"assistant","message":{"content":[{"type":"text","text":"working"}]}}`
	if err := os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(turnData), 0644); err != nil {
		t.Fatal(err)
	}

	r.GenerateOversight(task.ID)

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error reading oversight: %v", err)
	}
	if oversight.Status != store.OversightStatusFailed {
		t.Fatalf("expected status=failed, got %q", oversight.Status)
	}
	if oversight.Error == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestGenerateOversightFallsBackToCodexOnTokenLimit(t *testing.T) {
	t.Parallel()
	tokenLimit := `{"result":"rate limit exceeded: token limit reached","session_id":"s1","stop_reason":"end_turn","is_error":true,"total_cost_usd":0.001}`
	cmd := fakeStatefulCmd(t, []string{tokenLimit, oversightOutputWithUsage})
	s, r := setupRunnerWithCmd(t, nil, cmd)
	withOpenAI(t, r)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Task with codex fallback oversight", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	outputsDir := filepath.Join(s.DataDir(), task.ID.String(), "outputs")
	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		t.Fatal(err)
	}
	turnData := `{"type":"assistant","message":{"content":[{"type":"text","text":"working"}]}}`
	if err := os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(turnData), 0644); err != nil {
		t.Fatal(err)
	}

	r.GenerateOversight(task.ID)

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error reading oversight: %v", err)
	}
	if oversight.Status != store.OversightStatusReady {
		t.Fatalf("expected status=ready after fallback, got %q (error: %s)", oversight.Status, oversight.Error)
	}

	usages, err := s.GetTurnUsages(task.ID)
	if err != nil {
		t.Fatalf("GetTurnUsages: %v", err)
	}
	if len(usages) == 0 {
		t.Fatal("expected oversight usage record after fallback")
	}
	if usages[len(usages)-1].Sandbox != "codex" {
		t.Fatalf("expected oversight usage sandbox codex, got %q", usages[len(usages)-1].Sandbox)
	}
}

// TestGenerateOversightEmptyResult verifies that a successful agent run with
// an empty structured result is treated as an empty summary instead of failure.
func TestGenerateOversightEmptyResult(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, oversightOutputEmptyResult, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Task with empty oversight result", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	outputsDir := filepath.Join(s.DataDir(), task.ID.String(), "outputs")
	if err := os.MkdirAll(outputsDir, 0755); err != nil {
		t.Fatal(err)
	}
	turnData := `{"type":"assistant","message":{"content":[{"type":"text","text":"working on task"}]}}`
	if err := os.WriteFile(filepath.Join(outputsDir, "turn-0001.json"), []byte(turnData), 0644); err != nil {
		t.Fatal(err)
	}

	r.GenerateOversight(task.ID)

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error reading oversight: %v", err)
	}
	if oversight.Status != store.OversightStatusReady {
		t.Fatalf("expected status=ready, got %q", oversight.Status)
	}
	if len(oversight.Phases) != 0 {
		t.Fatalf("expected 0 phases for empty result, got %d", len(oversight.Phases))
	}
	if oversight.Error != "" {
		t.Fatalf("expected empty error field, got %q", oversight.Error)
	}
}

// TestGenerateOversightNoTurns verifies that GenerateOversight saves a failed
// status when there are no turn files to summarize.
func TestGenerateOversightNoTurns(t *testing.T) {
	t.Parallel()
	cmd := fakeCmdScript(t, oversightOutput, 0)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Task with no turns", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	// Do NOT write any turn files — outputs directory doesn't even exist.
	r.GenerateOversight(task.ID)

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error reading oversight: %v", err)
	}
	if oversight.Status != store.OversightStatusFailed {
		t.Fatalf("expected status=failed when no turns exist, got %q", oversight.Status)
	}
}

// ---------------------------------------------------------------------------
// store.GetOversight — pending when no file exists
// ---------------------------------------------------------------------------

// TestGetOversightPendingWhenMissing verifies that GetOversight returns a
// pending status when no oversight.json has been written yet.
func TestGetOversightPendingWhenMissing(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	oversight, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if oversight.Status != store.OversightStatusPending {
		t.Fatalf("expected pending status, got %q", oversight.Status)
	}
}

// TestSaveAndGetOversight verifies the round-trip persistence of oversight data.
func TestSaveAndGetOversight(t *testing.T) {
	t.Parallel()
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "test", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	original := store.TaskOversight{
		Status:      store.OversightStatusReady,
		GeneratedAt: now,
		Phases: []store.OversightPhase{
			{
				Timestamp: now,
				Title:     "Explored codebase",
				Summary:   "Read key files to understand structure",
				ToolsUsed: []string{"Read", "Glob"},
				Commands:  []string{"go test ./...", "git status"},
				Actions:   []string{"Read main.go", "Listed Go files"},
			},
		},
	}

	if err := s.SaveOversight(task.ID, original); err != nil {
		t.Fatalf("unexpected error saving: %v", err)
	}

	loaded, err := s.GetOversight(task.ID)
	if err != nil {
		t.Fatalf("unexpected error loading: %v", err)
	}
	if loaded.Status != store.OversightStatusReady {
		t.Fatalf("expected ready status, got %q", loaded.Status)
	}
	if len(loaded.Phases) != 1 {
		t.Fatalf("expected 1 phase, got %d", len(loaded.Phases))
	}
	if loaded.Phases[0].Title != "Explored codebase" {
		t.Fatalf("unexpected phase title: %q", loaded.Phases[0].Title)
	}
	if len(loaded.Phases[0].ToolsUsed) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(loaded.Phases[0].ToolsUsed))
	}
	if len(loaded.Phases[0].Commands) != 2 {
		t.Fatalf("expected 2 commands, got %d: %v", len(loaded.Phases[0].Commands), loaded.Phases[0].Commands)
	}
	if loaded.Phases[0].Commands[0] != "go test ./..." {
		t.Fatalf("unexpected command: %q", loaded.Phases[0].Commands[0])
	}
}

// ---------------------------------------------------------------------------
// oversightIntervalFromEnv
// ---------------------------------------------------------------------------

// TestOversightIntervalFromEnvMissingFile verifies that a missing env file
// returns 0 (disabled).
func TestOversightIntervalFromEnvMissingFile(t *testing.T) {
	t.Parallel()
	r := NewRunner(nil, RunnerConfig{EnvFile: "/nonexistent/path/.env"})
	t.Cleanup(func() { r.Shutdown() })
	if got := r.oversightIntervalFromEnv(); got != 0 {
		t.Fatalf("expected 0 for missing file, got %v", got)
	}
}

// TestOversightIntervalFromEnvEmptyPath verifies that an empty envFile path
// returns 0 without attempting to read anything.
func TestOversightIntervalFromEnvEmptyPath(t *testing.T) {
	t.Parallel()
	r := NewRunner(nil, RunnerConfig{EnvFile: ""})
	t.Cleanup(func() { r.Shutdown() })
	if got := r.oversightIntervalFromEnv(); got != 0 {
		t.Fatalf("expected 0 for empty env path, got %v", got)
	}
}

// TestOversightIntervalFromEnvAbsentKey verifies that an env file without
// WALLFACER_OVERSIGHT_INTERVAL returns 0.
func TestOversightIntervalFromEnvAbsentKey(t *testing.T) {
	t.Parallel()
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte("CLAUDE_CODE_OAUTH_TOKEN=tok\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(nil, RunnerConfig{EnvFile: envPath})
	t.Cleanup(func() { r.Shutdown() })
	if got := r.oversightIntervalFromEnv(); got != 0 {
		t.Fatalf("expected 0 when key absent, got %v", got)
	}
}

// TestOversightIntervalFromEnvValidValue verifies that a valid positive value
// is parsed and returned as the correct duration.
func TestOversightIntervalFromEnvValidValue(t *testing.T) {
	t.Parallel()
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte("WALLFACER_OVERSIGHT_INTERVAL=5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(nil, RunnerConfig{EnvFile: envPath})
	t.Cleanup(func() { r.Shutdown() })
	got := r.oversightIntervalFromEnv()
	if got != 5*time.Minute {
		t.Fatalf("expected 5m, got %v", got)
	}
}

// TestOversightIntervalFromEnvInvalidValue verifies that an invalid value
// (non-numeric) returns 0.
func TestOversightIntervalFromEnvInvalidValue(t *testing.T) {
	t.Parallel()
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte("WALLFACER_OVERSIGHT_INTERVAL=notanumber\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(nil, RunnerConfig{EnvFile: envPath})
	t.Cleanup(func() { r.Shutdown() })
	if got := r.oversightIntervalFromEnv(); got != 0 {
		t.Fatalf("expected 0 for invalid value, got %v", got)
	}
}

// ---------------------------------------------------------------------------
// periodicOversightWorker
// ---------------------------------------------------------------------------

// TestPeriodicOversightWorkerExitsOnContextCancel verifies that
// periodicOversightWorker exits promptly when its context is cancelled.
func TestPeriodicOversightWorkerExitsOnContextCancel(t *testing.T) {
	t.Parallel()
	envPath := filepath.Join(t.TempDir(), ".env")
	// Use a 1-minute interval — worker should exit before the first tick.
	if err := os.WriteFile(envPath, []byte("WALLFACER_OVERSIGHT_INTERVAL=1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(nil, RunnerConfig{EnvFile: envPath})
	t.Cleanup(func() { r.Shutdown() })

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		defer close(done)
		r.periodicOversightWorker(ctx, uuid.New())
	}()

	cancel()
	select {
	case <-done:
		// expected
	case <-time.After(20 * time.Second):
		t.Fatal("periodicOversightWorker did not exit after context cancel")
	}
}

// TestPeriodicOversightWorkerDisabledExitsImmediately verifies that the worker
// exits immediately when the interval is 0 (disabled).
func TestPeriodicOversightWorkerDisabledExitsImmediately(t *testing.T) {
	t.Parallel()
	envPath := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envPath, []byte("WALLFACER_OVERSIGHT_INTERVAL=0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(nil, RunnerConfig{EnvFile: envPath})
	t.Cleanup(func() { r.Shutdown() })

	done := make(chan struct{})
	go func() {
		defer close(done)
		r.periodicOversightWorker(context.Background(), uuid.New())
	}()

	select {
	case <-done:
		// expected — exits immediately for interval=0
	case <-time.After(20 * time.Second):
		t.Fatal("periodicOversightWorker should exit immediately when disabled")
	}
}

// TestRunKeepsOversightMutexStable verifies that completing Run does not delete
// the per-task oversight mutex. Deleting it would let a later oversightLock for
// the same task hand out a fresh mutex, so a background oversight generation that
// outlives Run could run concurrently with a new one and clobber oversight.json.
func TestRunKeepsOversightMutexStable(t *testing.T) {
	t.Parallel()
	repo := NewRepo(t)
	cmd := fakeCmdScript(t, endTurnOutput, 0)
	s, r := setupRunnerWithCmd(t, []string{repo}, cmd)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "stable mutex", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskStatus(ctx, task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}

	before := r.oversightLock(task.ID)
	r.Run(task.ID)
	after := r.oversightLock(task.ID)

	if before != after {
		t.Fatal("oversight mutex was replaced across Run; concurrent oversight generations would no longer serialize")
	}
}

// ---------------------------------------------------------------------------
// canonicalizeToolName
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// extractToolInputGo
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// parseContentBlocks
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// parseRawInput
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// codexToolFromItem
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// inferCodexToolName
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// periodicOversightWorker
// ---------------------------------------------------------------------------

// TestPeriodicOversightWorker_EnvFileMissing verifies that a non-empty but
// non-existent env file path still causes the worker to return immediately
// (parse error → interval=0 → disabled).
func TestPeriodicOversightWorker_EnvFileMissing(t *testing.T) {
	t.Parallel()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	r := NewRunner(s, RunnerConfig{EnvFile: "/does/not/exist/.env"})
	t.Cleanup(func() { r.Shutdown() })

	ctx := t.Context()

	done := make(chan struct{})
	go func() {
		r.periodicOversightWorker(ctx, uuid.New())
		close(done)
	}()

	select {
	case <-done:
		// Good — missing file → parse error → interval=0 → returns immediately.
	case <-time.After(20 * time.Second):
		t.Error("periodicOversightWorker did not return when env file is missing")
	}
}
