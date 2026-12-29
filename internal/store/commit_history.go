// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// TaskCommit is a commit of a task with its patch, which stays when the working copy and with
// it the commit itself is gone. Patches live in task blobs, never in the board's Task payload.
//
//ts:export
type TaskCommit struct {
	Repository string    `json:"repository"`
	Hash       string    `json:"hash"`
	Subject    string    `json:"subject"`
	Author     string    `json:"author"`
	AuthoredAt time.Time `json:"authored_at"`
	Attempt    int       `json:"attempt"`
	// Landing is how often work of the task had landed before.
	Landing        int    `json:"landing,omitzero"`
	Turn           int    `json:"turn"`
	Patch          string `json:"patch"`
	PatchTruncated bool   `json:"patch_truncated,omitzero"`
}

func (s *Store) readTaskCommits(id uuid.UUID) ([]TaskCommit, error) {
	data, err := s.backend.ReadBlob(id, "commit-history.json")
	if errors.Is(err, os.ErrNotExist) {
		return []TaskCommit{}, nil
	}
	if err != nil {
		return nil, err
	}
	var commits []TaskCommit
	if err := json.Unmarshal(data, &commits, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("decode commit history: %w", err)
	}
	return commits, nil
}

// GetTaskCommits reads the durable history independently of worktree lifetime.
func (s *Store) GetTaskCommits(id uuid.UUID) ([]TaskCommit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.tasks[id]; !ok {
		return nil, fmt.Errorf("task %s not found", id)
	}
	return s.readTaskCommits(id)
}

// SaveTaskCommits replaces the commits of a task.
func (s *Store) SaveTaskCommits(id uuid.UUID, commits []TaskCommit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[id]; !ok {
		return fmt.Errorf("task %s not found", id)
	}
	data, err := json.Marshal(commits, jsonopt.Write)
	if err != nil {
		return err
	}
	return s.backend.SaveBlob(id, "commit-history.json", data)
}
