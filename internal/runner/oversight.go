// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/material"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// GenerateOversight has an agent summarize what the task's agent did, and
// stores the summary. The agent gets the record of the turns and groups them
// into phases. One summary of a task is made at a time.
func (r *Runner) GenerateOversight(taskID uuid.UUID) {
	mu := r.oversightLock(taskID)
	mu.Lock()
	defer mu.Unlock()
	r.summarize(taskID, store.SandboxActivityOversight, 1)
}

// GenerateTestOversight is GenerateOversight for the turns of a test, which
// come after the turn fromTurn of the implementation. The task has a summary
// of its own for them.
func (r *Runner) GenerateTestOversight(taskID uuid.UUID, fromTurn int) {
	mu := r.oversightLock(taskID)
	mu.Lock()
	defer mu.Unlock()
	r.summarize(taskID, store.SandboxActivityOversightTest, fromTurn+1)
}

// summarize makes the summary of the turns from the given one on. While it is
// being made the task says so, and an attempt that failed says why. The caller
// holds the task's oversight lock.
func (r *Runner) summarize(taskID uuid.UUID, activity store.SandboxActivity, firstTurn int) {
	t := r.record(taskID)
	put := t.store.SaveOversight
	if activity == store.SandboxActivityOversightTest {
		put = t.store.SaveTestOversight
	}
	save := func(o store.TaskOversight) { t.check("a summary", put(taskID, o)) }

	save(store.TaskOversight{Status: store.OversightStatusGenerating})
	phases, err := r.summaryOf(taskID, activity, firstTurn)
	if err != nil {
		logger.Runner.Warn("no summary", "task", taskID, "activity", activity, "error", err)
		save(store.TaskOversight{Status: store.OversightStatusFailed, Error: err.Error()})
		return
	}
	save(store.TaskOversight{Status: store.OversightStatusReady, GeneratedAt: time.Now(), Phases: phases})
}

func (r *Runner) summaryOf(taskID uuid.UUID, activity store.SandboxActivity, firstTurn int) ([]store.OversightPhase, error) {
	turns, err := r.turnRecords(r.shutdownCtx, taskID, firstTurn)
	if err != nil {
		return nil, fmt.Errorf("build activity log: %w", err)
	}
	if len(turns) == 0 {
		return nil, errors.New("no agent activity found")
	}
	phases, err := r.runOversightAgent(taskID, activity, turns)
	if err != nil {
		return nil, fmt.Errorf("oversight agent: %w", err)
	}
	return phases, nil
}

// oversightIntervalFromEnv reads WALLFACER_OVERSIGHT_INTERVAL from the env file
// and returns it as a time.Duration. Returns 0 if the file is missing, unset,
// or set to 0 (disabled).
func (r *Runner) oversightIntervalFromEnv() time.Duration {
	if r.envFile == "" {
		return 0
	}
	cfg, err := envconfig.Parse(r.envFile)
	if err != nil {
		return 0
	}
	if cfg.OversightInterval <= 0 {
		return 0
	}
	return time.Duration(cfg.OversightInterval) * time.Minute
}

// periodicOversightWorker generates oversight summaries on a fixed interval
// while the task context (Run's execution context) is alive. It skips a tick
// if generation is already in progress (TryLock fails) and re-reads the
// configured interval on each tick so operator changes take effect live.
func (r *Runner) periodicOversightWorker(ctx context.Context, taskID uuid.UUID) {
	interval := r.oversightIntervalFromEnv()
	if interval == 0 {
		return // disabled; exit immediately
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			newInterval := r.oversightIntervalFromEnv()
			if newInterval == 0 {
				return // disabled at runtime; stop
			}
			if newInterval != interval {
				interval = newInterval
				ticker.Reset(interval)
			}

			// Skip if a generation is already in progress for this task.
			mu := r.oversightLock(taskID)
			if !mu.TryLock() {
				continue
			}

			// Skip if there is no agent output yet.
			keys, err := r.taskStore(taskID).ListBlobs(taskID, "outputs/turn-")
			if err == nil && len(keys) > 0 {
				r.summarize(taskID, store.SandboxActivityOversight, 1)
			}
			mu.Unlock()
		}
	}
}

// oversightPhaseRaw is the JSON shape for a single phase as the agent produces it.
type oversightPhaseRaw struct {
	Begins    int      `json:"begins"`
	Timestamp string   `json:"timestamp"`
	Title     string   `json:"title"`
	Summary   string   `json:"summary"`
	ToolsUsed []string `json:"tools_used"`
	Commands  []string `json:"commands"`
	Actions   []string `json:"actions"`
}

// oversightResult is the JSON structure the agent produces.
type oversightResult struct {
	Phases []oversightPhaseRaw `json:"phases"`
}

// parseOversight reads the phases from the answer of the oversight agent.
func parseOversight(answer string) (any, error) {
	phases, err := parseOversightResult(answer)
	if err != nil {
		return nil, fmt.Errorf("parse oversight JSON: %w (raw: %s)", err, truncate(answer, 400))
	}
	return phases, nil
}

// runOversightAgent asks an agent about the records of turns and returns the phases that it
// finds. activity is what its tokens are booked on: a summary of the work or of a test.
func (r *Runner) runOversightAgent(taskID uuid.UUID, activity store.SandboxActivity, turns []turnRecord) ([]store.OversightPhase, error) {
	files, remove := r.material()
	defer remove()
	pieces := make([]material.Piece, len(turns))
	for i, t := range turns {
		pieces[i] = material.Piece{Name: fmt.Sprintf("turn-%03d.txt", t.Turn), Text: t.String(), At: t.Began}
	}
	record, err := files.Tell(pieces...)
	if err != nil {
		return nil, err
	}

	task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID)
	if err != nil {
		logger.Runner.Warn("oversight: get task", "task", taskID, "error", err)
	}
	res, err := r.runAgent(r.shutdownCtx, agents.Oversight, task, r.promptsMgr.Oversight(record), runAgentOpts{
		Activity: activity, Material: files,
	})
	if err != nil {
		logger.Runner.Warn("oversight: agent failed",
			"task", taskID, "agent", activity, "error", err)
		return nil, err
	}
	answered, _ := res.Parsed.([]answeredPhase)
	return fillMissingPhaseTimestamps(phasesOf(answered, turns), turns), nil
}

// shellTool is the name of the tool that runs commands, for every program (see harness.Event).
const shellTool = "Bash"

// answeredPhase is a phase as an agent answers it.
type answeredPhase struct {
	store.OversightPhase

	Begins int // the number of its first deed; 0 when the agent was not asked for it
}

// phasesOf adds what the record knows of each phase: when it began, its tools and its commands. The
// agent says only where a phase begins, because to copy every command took it most of its time
// and of its cost. One that was asked for all of this by a template of the person's own has
// answered it.
func phasesOf(answered []answeredPhase, turns []turnRecord) []store.OversightPhase {
	phases := make([]store.OversightPhase, len(answered))
	for i, a := range answered {
		phases[i] = a.OversightPhase
		if a.Begins == 0 {
			continue
		}
		from, to := a.Begins, math.MaxInt
		if i == 0 {
			from = 1
		}
		if i+1 < len(answered) && answered[i+1].Begins > 0 {
			to = answered[i+1].Begins
		}
		addFacts(&phases[i], turns, from, to)
	}
	return phases
}

// addFacts adds what was done from the deed with the number from until the one before to.
func addFacts(p *store.OversightPhase, turns []turnRecord, from, to int) {
	p.ToolsUsed, p.Commands = nil, nil
	for _, t := range turns {
		for i, d := range t.Did {
			if n := t.First + i; n < from || n >= to {
				continue
			}
			if p.Turn == 0 {
				p.Turn, p.Timestamp = t.Turn, t.Began
				if d.at > 0 {
					p.Timestamp = time.UnixMilli(d.at).UTC()
				}
			}
			if d.tool != "" && !slices.Contains(p.ToolsUsed, d.tool) {
				p.ToolsUsed = append(p.ToolsUsed, d.tool)
			}
			if d.tool == shellTool {
				p.Commands = append(p.Commands, d.on)
			}
		}
	}
}

// fillMissingPhaseTimestamps assigns proportional timestamps to oversight
// phases when the model-provided timestamps are clearly unusable:
//   - every phase timestamp is zero (missing), or
//   - multiple phases all carry the same non-zero timestamp.
//
// In those cases, phases are distributed evenly across the available turn
// timestamps: phase i is anchored to the first turn in its proportional slice
// of the record.
//
// If the phase timestamps contain multiple distinct non-zero values, the slice
// is returned unchanged so valid model output is preserved. So are phases whose turn
// is known, since their times are those of the record.
func fillMissingPhaseTimestamps(phases []store.OversightPhase, turns []turnRecord) []store.OversightPhase {
	if len(phases) == 0 || len(turns) == 0 || phases[0].Turn > 0 {
		return phases
	}
	firstNonZero := time.Time{}
	hasDistinctNonZero := false
	hasNonZero := false
	zeroCount := 0
	for _, p := range phases {
		if p.Timestamp.IsZero() {
			zeroCount++
			continue
		}
		if !hasNonZero {
			firstNonZero = p.Timestamp
			hasNonZero = true
			continue
		}
		if !p.Timestamp.Equal(firstNonZero) {
			hasDistinctNonZero = true
			break
		}
	}
	if hasDistinctNonZero {
		return phases
	}
	if hasNonZero && zeroCount > 0 {
		return phases
	}

	numPhases := len(phases)
	numTurns := len(turns)
	for i := range phases {
		turnIdx := i * numTurns / numPhases
		if turnIdx < numTurns && !turns[turnIdx].Began.IsZero() {
			phases[i].Timestamp = turns[turnIdx].Began
		}
	}
	return phases
}

// parseOversightResult extracts structured phases from Claude's text response.
// Claude is asked to produce raw JSON but may occasionally wrap it in markdown;
// we strip fences and try multiple JSON extraction strategies.
func parseOversightResult(result string) ([]answeredPhase, error) {
	result = strings.TrimSpace(result)
	if result == "" {
		return nil, nil
	}

	// Strip markdown code fences if present.
	if idx := strings.Index(result, "```"); idx != -1 {
		// Find the content between the first ``` and last ```.
		start := strings.Index(result, "\n")
		end := strings.LastIndex(result, "```")
		if start != -1 && end > start {
			result = strings.TrimSpace(result[start+1 : end])
		}
	}

	// Detect the JSON shape and parse accordingly.
	var rawPhases []oversightPhaseRaw
	switch {
	case strings.HasPrefix(result, "["):
		// Bare array of phase objects: [{...}, {...}]
		if err := json.Unmarshal([]byte(result), &rawPhases, jsonopt.Read); err != nil {
			return nil, err
		}
	case strings.HasPrefix(result, "{"):
		// Object with a "phases" key: {"phases": [{...}]}
		var r oversightResult
		if err := json.Unmarshal([]byte(result), &r, jsonopt.Read); err != nil {
			return nil, err
		}
		rawPhases = r.Phases
	default:
		// Fall back: skip preamble text before the first '{'.
		i := strings.Index(result, "{")
		if i < 0 {
			return nil, fmt.Errorf("no JSON object found in oversight result")
		}
		result = result[i:]
		var r oversightResult
		if err := json.Unmarshal([]byte(result), &r, jsonopt.Read); err != nil {
			return nil, err
		}
		rawPhases = r.Phases
	}

	phases := make([]answeredPhase, 0, len(rawPhases))
	for _, p := range rawPhases {
		phase := answeredPhase{
			Begins:    p.Begins,
			Title:     strings.TrimSpace(p.Title),
			Summary:   strings.TrimSpace(p.Summary),
			ToolsUsed: p.ToolsUsed,
			Commands:  p.Commands,
			Actions:   p.Actions,
		}
		if p.Timestamp != "" {
			// Try several common formats Claude might emit.
			for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
				if t, err := time.Parse(layout, p.Timestamp); err == nil {
					phase.Timestamp = t
					break
				}
			}
		}
		phases = append(phases, phase)
	}
	return phases, nil
}
