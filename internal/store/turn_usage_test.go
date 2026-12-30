// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAppendAndGetTurnUsages(t *testing.T) {
	s := newTestStore(t)

	// Create a task so the task directory exists.
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "test prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	recs := []TurnUsageRecord{
		{Turn: 1, Timestamp: now, InputTokens: 100, OutputTokens: 50, CostUSD: 0.001, StopReason: "end_turn", SubAgent: "implementation"},
		{Turn: 2, Timestamp: now.Add(time.Minute), InputTokens: 200, OutputTokens: 80, CostUSD: 0.002, StopReason: "max_tokens", SubAgent: "implementation"},
		{Turn: 3, Timestamp: now.Add(2 * time.Minute), InputTokens: 150, OutputTokens: 60, CacheReadInputTokens: 30, CostUSD: 0.0015, SubAgent: "implementation"},
		{Turn: 4, Timestamp: now.Add(3 * time.Minute), InputTokens: 120, OutputTokens: 40, CostUSD: 0.0012, SubAgent: "test"},
		{Turn: 5, Timestamp: now.Add(4 * time.Minute), InputTokens: 90, OutputTokens: 30, CostUSD: 0.0009, StopReason: "end_turn", SubAgent: "implementation"},
	}

	for _, rec := range recs {
		if err := s.AppendTurnUsage(task.ID, rec); err != nil {
			t.Fatalf("AppendTurnUsage(turn=%d): %v", rec.Turn, err)
		}
	}

	got, err := s.GetTurnUsages(task.ID)
	if err != nil {
		t.Fatalf("GetTurnUsages: %v", err)
	}
	if len(got) != len(recs) {
		t.Fatalf("expected %d records, got %d", len(recs), len(got))
	}
	for i, rec := range recs {
		if got[i].Turn != rec.Turn {
			t.Errorf("record %d: Turn=%d want %d", i, got[i].Turn, rec.Turn)
		}
		if got[i].InputTokens != rec.InputTokens {
			t.Errorf("record %d: InputTokens=%d want %d", i, got[i].InputTokens, rec.InputTokens)
		}
		if got[i].OutputTokens != rec.OutputTokens {
			t.Errorf("record %d: OutputTokens=%d want %d", i, got[i].OutputTokens, rec.OutputTokens)
		}
		if got[i].SubAgent != rec.SubAgent {
			t.Errorf("record %d: SubAgent=%q want %q", i, got[i].SubAgent, rec.SubAgent)
		}
		if got[i].CostUSD != rec.CostUSD {
			t.Errorf("record %d: CostUSD=%v want %v", i, got[i].CostUSD, rec.CostUSD)
		}
	}
}

func TestGetTurnUsages_NoFile(t *testing.T) {
	s := newTestStore(t)

	// Create a task so the task directory exists, but never call AppendTurnUsage.
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "test prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	got, err := s.GetTurnUsages(task.ID)
	if err != nil {
		t.Fatalf("GetTurnUsages on missing file: %v", err)
	}
	if got == nil {
		t.Error("expected non-nil empty slice, got nil")
	}
	if len(got) != 0 {
		t.Errorf("expected 0 records, got %d", len(got))
	}
}

// TestAppendTurnUsage_NonExistentDir verifies that AppendTurnUsage returns an error
// when the task directory does not exist (covering the os.OpenFile error path).
func TestAppendTurnUsage_NonExistentDir(t *testing.T) {
	s := newTestStore(t)
	// Use a random UUID that has no corresponding directory in the store.
	randomID := uuid.New()
	err := s.AppendTurnUsage(randomID, TurnUsageRecord{Turn: 1, CostUSD: 0.001})
	if err == nil {
		t.Error("expected an error when task directory does not exist, got nil")
	}
}

// A line can be broken when the computer went off while it was written. The record after it then
// begins on the same line, and is lost with it.
func TestGetTurnUsages_ABrokenLine(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "test prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatal(err)
	}
	log := `{"turn":1,"timestamp":"2026-01-02T03:04:05.678+01:00","input_tokens":3,"output_tokens":4,"cache_read_input_tokens":5,"cache_creation_tokens":6,"cost_usd":0.001,"stop_reason":"end_turn","sandbox":"claude","sub_agent":"implementation"}
not-valid-json
{"turn":2,"cost_usd":0.002}
{"turn":3,"cost`
	if err := os.WriteFile(s.turnUsagePath(task.ID), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	for turn := 4; turn <= 5; turn++ {
		if err := s.AppendTurnUsage(task.ID, TurnUsageRecord{Turn: turn}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.GetTurnUsages(task.ID)
	if err != nil || len(got) != 3 {
		t.Fatalf("the usage is %+v, %v, want that of the turns 1, 2 and 5", got, err)
	}
	if got[0].Usage() != (TaskUsage{InputTokens: 3, OutputTokens: 4, CacheReadInputTokens: 5, CacheCreationTokens: 6, CostUSD: 0.001}) ||
		got[0].Timestamp.UnixMilli() != 1767319445678 || got[0].StopReason != "end_turn" || got[1].Turn != 2 || got[2].Turn != 5 {
		t.Errorf("the usage is %+v", got)
	}
}
