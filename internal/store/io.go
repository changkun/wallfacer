// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// pruneTaskPayload trims the three unboundedly-growing slice fields on t to
// their configured limits, retaining the most-recent (tail) entries. It
// operates in-place and is a no-op when a limit is 0 or the slice is already
// within bounds.
func (s *Store) pruneTaskPayload(t *Task) {
	t.RetryHistory = lastN(t.RetryHistory, s.retryHistoryLimit)
	t.RefineSessions = lastN(t.RefineSessions, s.refineSessionsLimit)
	t.PromptHistory = lastN(t.PromptHistory, s.promptHistoryLimit)
}

// lastN returns the last n elements of s, sharing its backing array. A limit
// of zero or less means unbounded, so s comes back unchanged.
func lastN[T any](s []T, n int) []T {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// saveTask stamps the schema version, prunes payload, and delegates
// persistence to the storage backend.
// Must be called with s.mu held for writing.
func (s *Store) saveTask(task *Task) error {
	task.SchemaVersion = constants.CurrentTaskSchemaVersion
	// Shallow copy: pruning operates on the copy's slice headers so the
	// in-memory task retains its full-length slices while the disk copy
	// is bounded. Slice elements are not mutated, so sharing is safe.
	pruned := *task
	s.pruneTaskPayload(&pruned)
	return s.backend.SaveTask(&pruned)
}

// truncationNotice is on the line at which an output was cut.
const truncationNotice = `"subtype":"truncation_notice"`

// truncateTurnData applies the per-turn output size budget to data. If
// s.maxTurnOutputBytes > 0 and len(data) exceeds the limit, it scans backwards
// from the limit to find the last newline so a JSON line is not split
// mid-record, then appends a NDJSON truncation_notice sentinel and returns the
// truncated slice together with the original length. Returns (data, 0) when no
// truncation is needed.
func (s *Store) truncateTurnData(data []byte) ([]byte, int) {
	if s.maxTurnOutputBytes <= 0 || len(data) <= s.maxTurnOutputBytes {
		return data, 0
	}
	originalLen := len(data)

	// Find the last newline at or before the budget boundary so we do not split
	// a NDJSON record in the middle.
	cutoff := bytes.LastIndexByte(data[:s.maxTurnOutputBytes], '\n')
	if cutoff < 0 {
		// No newline within the budget; hard-cut at the limit.
		cutoff = s.maxTurnOutputBytes
	}

	// Append a JSON sentinel line so consumers can detect truncation
	// without comparing against the expected length.
	sentinel := fmt.Sprintf(
		`{"type":"system",%s,"total_bytes":%d,"truncated_at":%d}`,
		truncationNotice, originalLen, cutoff,
	)

	result := make([]byte, 0, cutoff+1+len(sentinel)+1)
	result = append(result, data[:cutoff]...)
	result = append(result, '\n')
	result = append(result, sentinel...)
	result = append(result, '\n')
	return result, originalLen
}

// TurnOutput is what an agent leaves behind in a turn.
type TurnOutput struct {
	Stdout, Stderr []byte // what its program printed
	Events         []byte // what the agent did, see [harness.ReadEvents]
}

// SaveTurnOutput keeps the output of a turn. An output over the limit of a turn is cut, which
// is marked on the task under ctx.
func (s *Store) SaveTurnOutput(ctx context.Context, taskID uuid.UUID, turn int, out TurnOutput) error {
	truncated := false
	for _, part := range []struct {
		name   string
		data   []byte
		always bool // the turn is known by it
	}{{turnPrinted, out.Stdout, true}, {turnErrors, out.Stderr, false}, {turnEvents, out.Events, false}} {
		if len(part.data) == 0 && !part.always {
			continue
		}
		data, originalLen := s.truncateTurnData(part.data)
		if originalLen > 0 {
			logger.Store.Warn("turn output truncated", "task", taskID, "turn", turn, "part", part.name, "original_bytes", originalLen)
			truncated = true
		}
		if err := s.backend.SaveBlob(taskID, turnKey(turn, part.name), data); err != nil {
			return fmt.Errorf("write %s of turn %d: %w", part.name, turn, err)
		}
	}
	if truncated {
		if err := s.MarkTurnTruncated(ctx, taskID, turn); err != nil {
			logger.Store.Warn("failed to mark turn truncated",
				"task", taskID, "turn", turn, "error", err)
		}
	}
	return nil
}

// The parts of a turn, by the end of their file names.
const (
	turnPrinted = "json"
	turnErrors  = "stderr.txt"
	turnEvents  = "events.jsonl"

	turnPrefix = "outputs/turn-"
)

func turnKey(turn int, part string) string { return fmt.Sprintf("%s%04d.%s", turnPrefix, turn, part) }

// Turns returns the numbers of the turns that have an output, in order.
func (s *Store) Turns(id uuid.UUID) ([]int, error) {
	keys, err := s.ListBlobs(id, turnPrefix)
	if err != nil {
		return nil, fmt.Errorf("list turn outputs: %w", err)
	}
	var turns []int
	for _, key := range keys {
		number, part, _ := strings.Cut(strings.TrimPrefix(filepath.ToSlash(key), turnPrefix), ".")
		if turn, err := strconv.Atoi(number); err == nil && part == turnPrinted {
			turns = append(turns, turn)
		}
	}
	slices.Sort(turns)
	return turns, nil
}

// TurnPrinted returns what the program printed in a turn, and after an empty line what it
// printed as errors.
func (s *Store) TurnPrinted(_ context.Context, id uuid.UUID, turn int) ([]byte, error) {
	printed, err := s.ReadBlob(id, turnKey(turn, turnPrinted))
	faults, faultsErr := s.ReadBlob(id, turnKey(turn, turnErrors))
	if errors.Is(faultsErr, os.ErrNotExist) {
		return printed, err
	}
	if len(bytes.TrimSpace(printed)) == 0 {
		return faults, errors.Join(err, faultsErr)
	}
	return slices.Concat(printed, []byte("\n"), faults), errors.Join(err, faultsErr)
}

// TurnEvents returns what the agent did in a turn, see [harness.ReadEvents]. The turns of
// earlier versions have only the output, which is read as that of the task's program.
func (s *Store) TurnEvents(ctx context.Context, id uuid.UUID, turn int) ([]byte, error) {
	events, err := s.ReadBlob(id, turnKey(turn, turnEvents))
	if !errors.Is(err, os.ErrNotExist) {
		return events, err
	}
	task, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	printed, err := s.ReadBlob(id, turnKey(turn, turnPrinted))
	if err != nil {
		return nil, err
	}
	var read bytes.Buffer
	agent := harness.Listen(task.Sandbox, &read)
	_, _ = agent.Write(printed) // a listener takes everything
	agent.End()
	for line := range bytes.Lines(printed) {
		if bytes.Contains(line, []byte(truncationNotice)) {
			read.Write(line)
		}
	}
	return read.Bytes(), nil
}

// SaveSummary atomically writes the immutable task summary for a completed task.
func (s *Store) SaveSummary(id uuid.UUID, summary TaskSummary) error {
	data, err := json.Marshal(summary, jsonopt.Write)
	if err != nil {
		return err
	}
	return s.backend.SaveBlob(id, "summary.json", data)
}

// LoadSummary reads the task summary for a completed task.
// Returns (nil, nil) when no summary file exists (task completed before this
// feature was introduced, or task is not in done status).
func (s *Store) LoadSummary(id uuid.UUID) (*TaskSummary, error) {
	data, err := s.backend.ReadBlob(id, "summary.json")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var summary TaskSummary
	if err := json.Unmarshal(data, &summary, jsonopt.Read); err != nil {
		return nil, err
	}
	return &summary, nil
}
