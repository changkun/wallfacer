// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"testing"
	"time"
)

func TestAppendAgentSessionUsage_RoundtripsRecord(t *testing.T) {
	root := t.TempDir()
	const key = "0123456789abcdef"

	now := time.Now().UTC().Truncate(time.Second)
	want := TurnUsageRecord{
		Turn:                 1,
		Timestamp:            now,
		InputTokens:          123,
		OutputTokens:         45,
		CacheReadInputTokens: 67,
		CacheCreationTokens:  8,
		CostUSD:              0.0123,
		StopReason:           "end_turn",
		SubAgent:             SandboxActivityAgentSession,
	}
	if err := AppendAgentSessionUsage(root, key, want); err != nil {
		t.Fatalf("AppendAgentSessionUsage: %v", err)
	}

	got, err := ReadAgentSessionUsage(root, key, time.Time{})
	if err != nil {
		t.Fatalf("ReadAgentSessionUsage: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d records, want 1", len(got))
	}
	if got[0] != want {
		t.Errorf("record mismatch\n got: %+v\nwant: %+v", got[0], want)
	}
}

func TestReadAgentSessionUsage_MissingFileReturnsEmpty(t *testing.T) {
	root := t.TempDir()
	const key = "0123456789abcdef"

	got, err := ReadAgentSessionUsage(root, key, time.Time{})
	if err != nil {
		t.Fatalf("ReadAgentSessionUsage: %v", err)
	}
	if got != nil {
		t.Errorf("want nil slice for missing file, got %v", got)
	}
}

func TestReadAgentSessionUsage_FiltersBySince(t *testing.T) {
	root := t.TempDir()
	const key = "0123456789abcdef"

	base := time.Now().UTC().Truncate(time.Second)
	records := []TurnUsageRecord{
		{Turn: 1, Timestamp: base.Add(-2 * time.Hour), CostUSD: 0.01},
		{Turn: 2, Timestamp: base.Add(-1 * time.Hour), CostUSD: 0.02},
		{Turn: 3, Timestamp: base, CostUSD: 0.03},
	}
	for _, rec := range records {
		if err := AppendAgentSessionUsage(root, key, rec); err != nil {
			t.Fatalf("AppendAgentSessionUsage(turn=%d): %v", rec.Turn, err)
		}
	}

	// since sits between record 2 and record 3, so only record 3 should survive.
	since := base.Add(-30 * time.Minute)
	got, err := ReadAgentSessionUsage(root, key, since)
	if err != nil {
		t.Fatalf("ReadAgentSessionUsage: %v", err)
	}
	if len(got) != 1 || got[0].Turn != 3 {
		t.Fatalf("want only turn 3, got %+v", got)
	}
}
