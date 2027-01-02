// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// evidenceFolder has the last evidence of a task: the entries, and the pictures by their names.
const evidenceFolder = "evidence"

var evidenceKey = path.Join(evidenceFolder, evidence.FileName)

// Given returns the requirements that the task was given, in the order of their numbers.
func (t *Task) Given() []string { return evidence.Given(t.Criteria, t.Prompt) }

// Evidence returns what the agents of a task have shown last. It is nil, without an error, for
// a task that nobody has shown anything for.
func (s *Store) Evidence(id uuid.UUID) ([]evidence.Entry, error) {
	content, err := s.backend.ReadBlob(id, evidenceKey)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the evidence of a task: %w", err)
	}
	entries := []evidence.Entry{}
	if err := json.Unmarshal(content, &entries, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("read the evidence of a task: %w", err)
	}
	return entries, nil
}

// standsAnew reports whether a change of a task can have changed what is checked of it, where that
// matters: it begins to wait, goes on into the line after a run, or has another text while it waits.
func standsAnew(before, now *Task) bool {
	if now.Status != before.Status {
		return now.Status == TaskStatusWaiting || now.Status == TaskStatusCommitting && before.Status == TaskStatusInProgress
	}
	return now.Status == TaskStatusWaiting && (now.Criteria != before.Criteria || now.Prompt != before.Prompt)
}

// countEvidence has a task that waits say what is checked of its requirements, as they are now: a
// run can end without evidence, and the board of a team can change the text of a task that waits.
// Without a changed file there is nothing that could be shown. That an agent has resolved conflicts
// is up to the person, who is told why, and lacks no evidence beside that.
func (s *Store) countEvidence(t *Task) {
	shown, err := s.Evidence(t.ID)
	if err != nil { // the count that it has is the last that is known
		logger.Store.Warn("the evidence of a task is not counted", "task", t.ID, "error", err)
		return
	}
	t.Evidence = evidence.CountOf(evidence.Carry(shown, t.Given()))
	if t.Unchanged || t.Syncs != nil && len(shown) == 0 {
		t.Evidence.NotChecked, t.Evidence.Nothing = 0, false
	}
}

// SetUnchanged stores whether a task has not a single changed file.
func (s *Store) SetUnchanged(_ context.Context, id uuid.UUID, unchanged bool) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Unchanged = unchanged
		return nil
	})
}

// SetQuestion stores what the agent of a task asks its person, and with "" that it asks nothing.
func (s *Store) SetQuestion(_ context.Context, id uuid.UUID, question string) error {
	return s.mutateTask(id, func(t *Task) error {
		t.Question = question
		return nil
	})
}

// EvidencePictures returns the folder with the pictures of the evidence.
func (s *Store) EvidencePictures(id uuid.UUID) attachment.Folder {
	return attachment.Folder(filepath.Join(s.dir, id.String(), evidenceFolder))
}

// EvidencePicture returns the content of a picture of the evidence, by the name in its entry.
func (s *Store) EvidencePicture(id uuid.UUID, name string) ([]byte, error) {
	return s.backend.ReadBlob(id, path.Join(evidenceFolder, name))
}

// KeepEvidence stores what the agents of a task have shown, in the place of what they had shown
// before. pictures has the contents of those that are new.
func (s *Store) KeepEvidence(_ context.Context, id uuid.UUID, entries []evidence.Entry, pictures map[string][]byte) error {
	content, err := json.Marshal(entries, jsonopt.Answer)
	if err != nil {
		return err
	}
	for name, picture := range pictures {
		if err := s.backend.SaveBlob(id, path.Join(evidenceFolder, name), picture); err != nil {
			return fmt.Errorf("store a picture of the evidence: %w", err)
		}
	}
	if err := s.backend.SaveBlob(id, evidenceKey, content); err != nil {
		return fmt.Errorf("store the evidence: %w", err)
	}
	s.dropEvidence(id, func(name string) bool {
		return name == evidence.FileName || slices.ContainsFunc(entries, func(e evidence.Entry) bool { return e.File == name })
	})
	return s.mutateTask(id, func(t *Task) error {
		t.Evidence = evidence.CountOf(entries)
		return nil
	})
}

// dropEvidence removes the files of the evidence that are not kept. One that is still there takes
// room and is shown nowhere, so it is only logged.
func (s *Store) dropEvidence(id uuid.UUID, keep func(name string) bool) {
	keys, err := s.backend.ListBlobs(id, evidenceFolder+"/")
	for _, key := range keys {
		if !keep(filepath.Base(key)) {
			err = errors.Join(err, s.backend.DeleteBlob(id, key))
		}
	}
	if err != nil {
		logger.Store.Warn("earlier evidence is still there", "task", id, "error", err)
	}
}
