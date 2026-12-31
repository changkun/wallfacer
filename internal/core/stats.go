// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// AgentSessionGroupStat is what the chats of one workspace have cost.
type AgentSessionGroupStat struct {
	Label    string       `json:"label"`
	Paths    []string     `json:"paths"`
	Usage    UsageStat    `json:"usage"`
	Timeline []RoundPoint `json:"timeline"`
}

// RoundPoint is a single point on the chat cost sparkline of a workspace.
type RoundPoint struct {
	Timestamp time.Time `json:"timestamp"`
	CostUSD   float64   `json:"cost_usd"`
	Tokens    int       `json:"tokens"`
}

// UsageStat holds aggregated token/cost data for a single bucket.
type UsageStat struct {
	CostUSD             float64 `json:"cost_usd"`
	InputTokens         int     `json:"input_tokens"`
	OutputTokens        int     `json:"output_tokens"`
	CacheReadTokens     int     `json:"cache_read_tokens"`
	CacheCreationTokens int     `json:"cache_creation_tokens"`
	Count               int     `json:"count"`
}

// ChatSpending returns what the chats of all workspaces have cost since then, by the data key of the workspace. A workspace without a
// message since then is left out. The titles of the chats and the messages of their commits count
// as well.
func (a *App) ChatSpending(since time.Time) (map[string]AgentSessionGroupStat, error) {
	list, err := a.Workspaces.ListWorkspaces()
	if err != nil {
		return nil, err
	}
	spent := map[string]AgentSessionGroupStat{}
	for _, ws := range list {
		rounds, err := store.ReadAgentSessionUsage(a.configDir, ws.DataKey, since)
		if err != nil {
			return nil, fmt.Errorf("read what the chats of the workspace %s have cost: %w", ws.ID, err)
		}
		rounds = slices.DeleteFunc(rounds, func(r store.TurnUsageRecord) bool {
			return slices.Contains([]store.SandboxActivity{store.SandboxActivityNote, store.SandboxActivityPullReview, store.SandboxActivityTriage, store.SandboxActivityAgentDraft}, r.SubAgent)
		})
		if len(rounds) > 0 {
			spent[ws.DataKey] = spendingOfRounds(ws, rounds)
		}
	}
	return spent, nil
}

func spendingOfRounds(ws workspace.Workspace, rounds []store.TurnUsageRecord) AgentSessionGroupStat {
	stat := AgentSessionGroupStat{
		Label:    cmp.Or(ws.Name, folderNames(ws.Folders)),
		Paths:    ws.Folders,
		Timeline: make([]RoundPoint, 0, len(rounds)),
	}
	for _, round := range rounds {
		if round.SubAgent != store.SandboxActivityTitle && round.SubAgent != store.SandboxActivityCommitMessage {
			stat.Usage.Count++
		}
		stat.Usage.CostUSD += round.CostUSD
		stat.Usage.InputTokens += round.InputTokens
		stat.Usage.OutputTokens += round.OutputTokens
		stat.Usage.CacheReadTokens += round.CacheReadInputTokens
		stat.Usage.CacheCreationTokens += round.CacheCreationTokens
		stat.Timeline = append(stat.Timeline, RoundPoint{
			Timestamp: round.Timestamp,
			CostUSD:   round.CostUSD,
			Tokens:    round.InputTokens + round.OutputTokens,
		})
	}
	slices.SortFunc(stat.Timeline, func(a, b RoundPoint) int { return a.Timestamp.Compare(b.Timestamp) })
	return stat
}

// folderNames joins the names of folders, for a workspace without a name.
func folderNames(folders []string) string {
	names := make([]string, 0, len(folders))
	for _, folder := range folders {
		names = append(names, filepath.Base(folder))
	}
	return strings.Join(names, ", ")
}
