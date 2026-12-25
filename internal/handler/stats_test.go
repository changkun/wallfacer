// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

// --- Agent-session section ---

func TestAggregateAgentSessionStats_EmptyDir(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	got := aggregateAgentSessionStats(configDir, "", nil, time.Time{})
	if got == nil {
		t.Fatal("got nil, want non-nil empty map")
	}
	if len(got) != 0 {
		t.Errorf("want empty map, got %d entries", len(got))
	}
}

func TestAggregateAgentSessionStats_Aggregation(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	base := time.Now().UTC().Truncate(time.Second)

	wsA := []string{"/repo/a"}
	wsB := []string{"/repo/b"}
	keyA := prompts.WorkspaceDataKey(wsA)
	keyB := prompts.WorkspaceDataKey(wsB)

	for i, rec := range []store.TurnUsageRecord{
		{Turn: 1, Timestamp: base, InputTokens: 10, OutputTokens: 5, CostUSD: 0.01},
		{Turn: 2, Timestamp: base.Add(time.Minute), InputTokens: 20, OutputTokens: 8, CostUSD: 0.02},
	} {
		if err := store.AppendAgentSessionUsage(configDir, keyA, rec); err != nil {
			t.Fatalf("append A[%d]: %v", i, err)
		}
	}
	if err := store.AppendAgentSessionUsage(configDir, keyB, store.TurnUsageRecord{
		Turn: 1, Timestamp: base, InputTokens: 100, OutputTokens: 40, CostUSD: 0.5,
	}); err != nil {
		t.Fatalf("append B: %v", err)
	}

	got := aggregateAgentSessionStats(configDir, prompts.WorkspaceDataKey(wsA), wsA, time.Time{})

	if len(got) != 2 {
		t.Fatalf("want 2 groups, got %d", len(got))
	}

	a := got[keyA]
	if a.RoundCount != 2 {
		t.Errorf("A.RoundCount = %d, want 2", a.RoundCount)
	}
	if a.Usage.CostUSD != 0.03 {
		t.Errorf("A.Usage.CostUSD = %v, want 0.03", a.Usage.CostUSD)
	}
	if a.Usage.InputTokens != 30 || a.Usage.OutputTokens != 13 {
		t.Errorf("A.Usage tokens = (%d,%d), want (30,13)", a.Usage.InputTokens, a.Usage.OutputTokens)
	}
	if len(a.Paths) != 1 || a.Paths[0] != "/repo/a" {
		t.Errorf("A.Paths = %v, want [/repo/a] (active group should be resolved)", a.Paths)
	}
	if a.Label != "a" {
		t.Errorf("A.Label = %q, want %q", a.Label, "a")
	}

	b := got[keyB]
	if b.RoundCount != 1 {
		t.Errorf("B.RoundCount = %d, want 1", b.RoundCount)
	}
	// B is a stale group (not the active workspaces) — Paths nil, Label is the key.
	if b.Paths != nil {
		t.Errorf("B.Paths = %v, want nil for stale group", b.Paths)
	}
	if b.Label != keyB {
		t.Errorf("B.Label = %q, want key %q for stale group", b.Label, keyB)
	}
}

func TestAggregateAgentSessionStats_RespectsSince(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	base := time.Now().UTC().Truncate(time.Second)
	ws := []string{"/repo/a"}
	key := prompts.WorkspaceDataKey(ws)

	records := []store.TurnUsageRecord{
		{Turn: 1, Timestamp: base.Add(-2 * time.Hour), InputTokens: 10, CostUSD: 0.01},
		{Turn: 2, Timestamp: base.Add(-1 * time.Hour), InputTokens: 20, CostUSD: 0.02},
		{Turn: 3, Timestamp: base, InputTokens: 30, CostUSD: 0.03},
	}
	for i, rec := range records {
		if err := store.AppendAgentSessionUsage(configDir, key, rec); err != nil {
			t.Fatalf("append[%d]: %v", i, err)
		}
	}

	since := base.Add(-30 * time.Minute)
	got := aggregateAgentSessionStats(configDir, prompts.WorkspaceDataKey(ws), ws, since)

	stat, ok := got[key]
	if !ok {
		t.Fatal("expected group in response")
	}
	if stat.RoundCount != 1 {
		t.Errorf("RoundCount = %d, want 1 (only turn 3 post-cutoff)", stat.RoundCount)
	}
	if stat.Usage.CostUSD != 0.03 {
		t.Errorf("Usage.CostUSD = %v, want 0.03", stat.Usage.CostUSD)
	}
	if len(stat.Timeline) != 1 {
		t.Errorf("Timeline length = %d, want 1", len(stat.Timeline))
	}
}

func TestAggregateAgentSessionStats_TimelineOrdered(t *testing.T) {
	t.Parallel()
	configDir := t.TempDir()
	base := time.Now().UTC().Truncate(time.Second)
	ws := []string{"/repo/a"}
	key := prompts.WorkspaceDataKey(ws)

	// Append out of chronological order (timestamps jump).
	for i, rec := range []store.TurnUsageRecord{
		{Turn: 2, Timestamp: base.Add(2 * time.Minute), CostUSD: 0.02, InputTokens: 20},
		{Turn: 1, Timestamp: base, CostUSD: 0.01, InputTokens: 10},
		{Turn: 3, Timestamp: base.Add(5 * time.Minute), CostUSD: 0.05, InputTokens: 50},
	} {
		if err := store.AppendAgentSessionUsage(configDir, key, rec); err != nil {
			t.Fatalf("append[%d]: %v", i, err)
		}
	}

	got := aggregateAgentSessionStats(configDir, prompts.WorkspaceDataKey(ws), ws, time.Time{})
	tl := got[key].Timeline
	if len(tl) != 3 {
		t.Fatalf("Timeline length = %d, want 3", len(tl))
	}
	for i := 1; i < len(tl); i++ {
		if tl[i].Timestamp.Before(tl[i-1].Timestamp) {
			t.Errorf("Timeline not ascending at index %d: %v before %v", i, tl[i-1].Timestamp, tl[i].Timestamp)
		}
	}
}
