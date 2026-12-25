// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/auth"

	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// dataKey returns the name under which the chats of the workspace a.ws are kept.
func dataKey(t *testing.T, a *api) string {
	t.Helper()
	list, err := workspace.LoadGroups(a.config)
	must(t, err)
	i := slices.IndexFunc(list, func(ws workspace.Workspace) bool { return ws.ID == a.ws })
	if i < 0 {
		t.Fatalf("there is no workspace %s", a.ws)
	}
	return list[i].DataKey
}

// TestStats_ChatsOfTheWorkspacesOfTheCaller asks what the chats have cost, where
// the caller has a workspace with a name and one without, and somebody else has
// one too.
func TestStats_ChatsOfTheWorkspacesOfTheCaller(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t)
	base := time.Now().UTC().Truncate(time.Second)
	spend := func(rounds ...store.TurnUsageRecord) string {
		key := dataKey(t, a)
		for _, round := range rounds {
			must(t, store.AppendAgentSessionUsage(a.config, key, round))
		}
		return key
	}
	a.user = &auth.Identity{Sub: "bob"}
	a.ws = a.createWorkspace(t, "a secret project", t.TempDir()).ID
	spend(store.TurnUsageRecord{Timestamp: base, CostUSD: 7})
	a.user = &auth.Identity{Sub: "alice"}
	folder := t.TempDir()
	a.ws = a.createWorkspace(t, "", folder).ID
	unnamed := spend(store.TurnUsageRecord{Timestamp: base, InputTokens: 100, OutputTokens: 40, CostUSD: 0.5})
	a.ws = a.createWorkspace(t, "without a message", t.TempDir()).ID
	spend(store.TurnUsageRecord{Timestamp: base, CostUSD: 1, SubAgent: store.SandboxActivityNote})
	a.ws = a.createWorkspace(t, "Parser", t.TempDir()).ID
	named := spend( // written out of order
		store.TurnUsageRecord{Timestamp: base.Add(2 * time.Minute), InputTokens: 20, OutputTokens: 8, CacheReadInputTokens: 3, CostUSD: 0.02},
		store.TurnUsageRecord{Timestamp: base, InputTokens: 10, OutputTokens: 5, CacheCreationTokens: 2, CostUSD: 0.01},
	)

	rec := a.do(http.MethodGet, "/stats", "")
	wantReply(t, rec, http.StatusOK, "")
	chats := decode[handler.StatsResponse](t, rec).AgentSessions
	if len(chats) != 2 {
		t.Fatalf("the chats of %d workspaces are counted, want 2: %s", len(chats), rec.Body)
	}
	if got := chats[unnamed]; got.Label != filepath.Base(folder) || !slices.Equal(got.Paths, []string{folder}) || got.RoundCount != 1 || got.Usage.CostUSD != 0.5 {
		t.Errorf("the workspace without a name has %+v", got)
	}
	got := chats[named]
	if want := (handler.UsageStat{CostUSD: 0.03, InputTokens: 30, OutputTokens: 13, CacheReadTokens: 3, CacheCreationTokens: 2, Count: 2}); got.Usage != want || got.RoundCount != 2 || got.Label != "Parser" {
		t.Errorf("the workspace has %+v, want %+v", got, want)
	}
	if len(got.Timeline) != 2 || !got.Timeline[0].Timestamp.Equal(base) || got.Timeline[0].Tokens != 15 {
		t.Errorf("the rounds are %+v, want the oldest first", got.Timeline)
	}
}

// A server on which nobody has written in a chat answers with an empty object,
// which the console can list.
func TestStats_WithoutChats(t *testing.T) {
	t.Parallel()
	wantReply(t, newAPI(t).do(http.MethodGet, "/stats", ""), http.StatusOK, `"agent_sessions":{}`)
}
