// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"os"
	"path/filepath"
	"time"

	"latere.ai/x/pkg/ndjson"
)

// agentSessionsDirName is the per-root directory that holds agent-session
// state (chat threads + usage logs), one subdirectory per workspace-group
// fingerprint. Keep in sync with the same constant in internal/agentsession
// (which stays free of a store dependency).
const agentSessionsDirName = "agent-sessions"

// AgentSessionsRoot returns the directory holding all agent-session state
// under the store root.
func AgentSessionsRoot(root string) string {
	return filepath.Join(root, agentSessionsDirName)
}

// AgentSessionUsageDir returns the directory that holds the agent-session usage
// log for the given group key under the store root.
func AgentSessionUsageDir(root, groupKey string) string {
	return filepath.Join(AgentSessionsRoot(root), groupKey)
}

// AgentSessionUsagePath returns the NDJSON file path that records per-round
// agent-session usage for the given group key.
func AgentSessionUsagePath(root, groupKey string) string {
	return filepath.Join(AgentSessionUsageDir(root, groupKey), "usage.jsonl")
}

// AppendAgentSessionUsage appends a single TurnUsageRecord to the agent-session
// usage log for the given group key. The enclosing directory is created
// on demand. Each append is a single small write and is atomic on common
// Linux filesystems.
func AppendAgentSessionUsage(root, groupKey string, rec TurnUsageRecord) error {
	if err := os.MkdirAll(AgentSessionUsageDir(root, groupKey), 0755); err != nil {
		return err
	}
	return ndjson.AppendFile(AgentSessionUsagePath(root, groupKey), rec)
}

// ReadAgentSessionUsage returns the agent-session usage records for the given
// group key whose Timestamp is strictly after since. When since is the
// zero time all records are returned. A missing log yields (nil, nil).
func ReadAgentSessionUsage(root, groupKey string, since time.Time) ([]TurnUsageRecord, error) {
	path := AgentSessionUsagePath(root, groupKey)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	}
	all, err := ndjson.ReadFile[TurnUsageRecord](path)
	if err != nil {
		return nil, err
	}
	if since.IsZero() {
		return all, nil
	}
	filtered := make([]TurnUsageRecord, 0, len(all))
	for _, rec := range all {
		if rec.Timestamp.After(since) {
			filtered = append(filtered, rec)
		}
	}
	return filtered, nil
}
