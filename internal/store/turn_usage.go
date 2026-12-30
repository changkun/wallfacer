// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"path/filepath"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonlines"
)

// longestUsage is more than a record of what a turn has used can have.
const longestUsage = 64 << 10

// readUsages reads a log of what turns have used, and nil when there is none.
func readUsages(file string) ([]TurnUsageRecord, error) {
	return jsonlines.Read[TurnUsageRecord](file, longestUsage, func(line int, why error) {
		// Pages ask for the sums again and again, so this is no warning.
		logger.Store.Debug("a turn that cannot be read is not in the usage", "file", file, "line", line, "error", why)
	})
}

// turnUsagePath returns the JSONL file path for a task's per-turn usage log.
func (s *Store) turnUsagePath(taskID uuid.UUID) string {
	return filepath.Join(s.dir, taskID.String(), "turn-usage.jsonl")
}

// AppendTurnUsage appends a single TurnUsageRecord to the task's JSONL log.
// The file is created on first write. Each line is a complete JSON object.
// No store lock is taken because each append is a single small write (<4KB)
// which is atomic on common Linux filesystems (ext4, btrfs).
func (s *Store) AppendTurnUsage(taskID uuid.UUID, rec TurnUsageRecord) error {
	return jsonlines.Append(s.turnUsagePath(taskID), rec)
}

// GetTurnUsages reads and returns all TurnUsageRecord entries for a task.
// Returns an empty (non-nil) slice if no log exists yet.
func (s *Store) GetTurnUsages(taskID uuid.UUID) ([]TurnUsageRecord, error) {
	records, err := readUsages(s.turnUsagePath(taskID))
	if err == nil && records == nil {
		records = []TurnUsageRecord{}
	}
	return records, err
}
