// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// ---------------------------------------------------------------------------
// buildTurnTimestamps
// ---------------------------------------------------------------------------

// TestBuildTurnTimestampsOfAgentTurnSpans verifies that each span_start event of the
// "agent_turn" phase gives the turn that its label names the time at which the agent began.
func TestBuildTurnTimestampsOfAgentTurnSpans(t *testing.T) {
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
// zero timestamp, proportional timestamps from the turns are assigned.
func TestFillMissingPhaseTimestampsAllZero(t *testing.T) {
	t.Parallel()
	t1 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2024, 1, 15, 10, 5, 0, 0, time.UTC)
	turns := []turnRecord{
		{Turn: 1, Began: t1},
		{Turn: 2, Began: t2},
	}
	phases := []store.OversightPhase{
		{Title: "Phase A"}, // zero timestamp
		{Title: "Phase B"}, // zero timestamp
	}
	result := fillMissingPhaseTimestamps(phases, turns)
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
	turns := []turnRecord{{Turn: 1, Began: t0}, {Turn: 2, Began: t1}}
	phases := []store.OversightPhase{
		{Title: "Phase A", Timestamp: t0}, // already set
		{Title: "Phase B"},                // zero timestamp
	}
	result := fillMissingPhaseTimestamps(phases, turns)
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
// degenerate model output and rebalanced across the turns.
func TestFillMissingPhaseTimestampsAllSameNonZero(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	t1 := time.Date(2024, 1, 15, 10, 3, 0, 0, time.UTC)
	t2 := time.Date(2024, 1, 15, 10, 6, 0, 0, time.UTC)
	turns := []turnRecord{
		{Turn: 1, Began: t0},
		{Turn: 2, Began: t1},
		{Turn: 3, Began: t2},
	}
	phases := []store.OversightPhase{
		{Title: "Phase A", Timestamp: t0},
		{Title: "Phase B", Timestamp: t0},
		{Title: "Phase C", Timestamp: t0},
	}

	result := fillMissingPhaseTimestamps(phases, turns)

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
				"summary": "The agent read key files"
			},
			{
				"timestamp": "2024-01-15T10:05:00Z",
				"title": "Implemented feature",
				"summary": "Added the new handler"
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
	// Timestamp should be parsed.
	expected := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	if !phases[0].Timestamp.Equal(expected) {
		t.Fatalf("unexpected timestamp: %v (expected %v)", phases[0].Timestamp, expected)
	}
}

// TestParseOversightResultMarkdownFences verifies that markdown code fences
// are stripped before parsing.
func TestParseOversightResultMarkdownFences(t *testing.T) {
	t.Parallel()
	raw := "```json\n" + `{"phases":[{"title":"Phase one","summary":"did stuff"}]}` + "\n```"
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
{"phases":[{"title":"Phase one","summary":"did stuff"}]}`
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
			"summary": "The agent read key files"
		},
		{
			"timestamp": "2024-01-15T10:05:00Z",
			"title": "Implemented feature",
			"summary": "Added the new handler"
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
	expected := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	if !phases[0].Timestamp.Equal(expected) {
		t.Fatalf("unexpected timestamp: %v (expected %v)", phases[0].Timestamp, expected)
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

// ---------------------------------------------------------------------------
// GenerateOversight — integration (uses fake agent)
// ---------------------------------------------------------------------------

const oversightOutput = `{"result":"{\"phases\":[{\"timestamp\":\"2024-01-15T10:00:00Z\",\"title\":\"Explored codebase\",\"summary\":\"Read key files\"}]}","session_id":"s1","stop_reason":"end_turn","is_error":false}`
const oversightOutputEmptyResult = `{"result":"","session_id":"s1","stop_reason":"end_turn","is_error":false}`
const oversightOutputWithUsage = `{"result":"{\"phases\":[{\"timestamp\":\"2024-01-15T10:00:00Z\",\"title\":\"Explored codebase\",\"summary\":\"Read key files\"}]}","session_id":"s1","stop_reason":"end_turn","is_error":false,"total_cost_usd":0.001,"usage":{"input_tokens":123,"output_tokens":45}}`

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
	r := NewRunner(s, RunnerConfig{Code: computer.New(), WorktreesDir: t.TempDir()})
	t.Cleanup(r.Shutdown)

	task, err := s.CreateTaskWithOptions(context.Background(), store.TaskCreateOptions{Prompt: "Add feature X"})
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

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Add feature X"})
	if err != nil {
		t.Fatal(err)
	}

	saveTurn(t, s, task)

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

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Task with failing oversight"})
	if err != nil {
		t.Fatal(err)
	}

	// Save a turn so it gets past the "no activity" check.
	saveTurn(t, s, task)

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
	cmd := fakeStatefulCmd(t, []string{tokenLimit, oversightOutputWithUsage}, agents.Oversight.Slug)
	s, r := setupRunnerWithCmd(t, nil, cmd)
	withOpenAI(t, r)
	ctx := context.Background()

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Task with codex fallback oversight"})
	if err != nil {
		t.Fatal(err)
	}

	saveTurn(t, s, task)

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

	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "Task with empty oversight result"})
	if err != nil {
		t.Fatal(err)
	}

	saveTurn(t, s, task)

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

// Each that is asked for while one is made waits for it, and then has nothing to add.
func TestGenerateOversight_OneAtATime(t *testing.T) {
	t.Parallel()
	s, r := setupRunnerWithCmd(t, nil, fakeCmdScript(t, oversightOutputWithUsage, 0))
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "a summary that several ask for"})
	if err != nil {
		t.Fatal(err)
	}
	saveTurn(t, s, task)
	began := store.SpanData{Phase: "agent_turn", Label: "agent_turn_1"}
	if err := s.InsertEvent(t.Context(), task.ID, store.EventTypeSpanStart, began); err != nil {
		t.Fatal(err)
	}

	var all sync.WaitGroup
	for range 3 {
		all.Go(func() { r.GenerateOversight(task.ID) })
	}
	all.Wait()

	if summary, err := s.GetOversight(task.ID); err != nil || summary.Status != store.OversightStatusReady {
		t.Errorf("the summary is %+v, %v", summary, err)
	}
	if spent, err := s.GetTurnUsages(task.ID); err != nil || len(spent) != 1 {
		t.Errorf("%d agents have written a summary, %v, want one", len(spent), err)
	}
}
