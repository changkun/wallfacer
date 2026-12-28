// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// GenerateOversight has an agent summarize what the task's agent did, and
// stores the summary. The agent gets a compact log of the turns and groups it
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
	log, err := r.buildActivityLog(r.shutdownCtx, taskID, firstTurn)
	if err != nil {
		return nil, fmt.Errorf("build activity log: %w", err)
	}
	if len(log) == 0 {
		return nil, errors.New("no agent activity found")
	}
	phases, err := r.runOversightAgent(taskID, activity, log)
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

// turnActivity is a pre-processed per-turn summary used to build the oversight prompt.
type turnActivity struct {
	Turn      int
	Timestamp time.Time
	TextNotes []string // assistant text snippets (≤200 chars each)
	ToolCalls []string // "ToolName(input)" format
}

// buildActivityLog returns what the agents of a task did from a turn on, in short, with the
// time at which each turn began.
func (r *Runner) buildActivityLog(ctx context.Context, taskID uuid.UUID, fromTurn int) ([]turnActivity, error) {
	s := r.taskStore(taskID)
	turns, err := s.Turns(taskID)
	if err != nil || len(turns) == 0 {
		return nil, err
	}
	events, err := s.GetEvents(ctx, taskID)
	if err != nil {
		logger.Runner.Warn("oversight: GetEvents failed", "task", taskID, "error", err)
	}
	began := buildTurnTimestamps(events)

	var activities []turnActivity
	for _, turn := range turns {
		if turn < fromTurn {
			continue
		}
		did, err := s.TurnEvents(ctx, taskID, turn)
		if err != nil {
			logger.Runner.Warn("the summary leaves out a turn", "task", taskID, "turn", turn, "error", err)
			continue
		}
		act := activityOf(turn, did)
		act.Timestamp = began[turn]
		activities = append(activities, act)
	}
	return activities, nil
}

// buildTurnTimestamps maps a turn to the time at which its agent began, which the label of its
// span names: `agent_turn_3`. A task that began again has a second span for the same number, and
// its later one is of the output that is there. The time of the end would put the first span of
// a phase into the phase before.
func buildTurnTimestamps(events []store.TaskEvent) map[int]time.Time {
	result := make(map[int]time.Time)
	for _, e := range events {
		if e.EventType != store.EventTypeSpanStart {
			continue
		}
		var span store.SpanData
		if err := json.Unmarshal(e.Data, &span, jsonopt.Read); err != nil || span.Phase != "agent_turn" {
			continue
		}
		if turn, err := strconv.Atoi(span.Label[strings.LastIndexByte(span.Label, '_')+1:]); err == nil {
			result[turn] = e.CreatedAt
		}
	}
	return result
}

// activityOf shortens the events of a turn to what the agent said and the tools it used.
func activityOf(turn int, events []byte) turnActivity {
	act := turnActivity{Turn: turn}
	begun := map[string]bool{}
	for e := range harness.ReadEvents(events) {
		switch e.Kind {
		case harness.KindAssistantText:
			if text := strings.TrimSpace(e.Text); text != "" {
				act.TextNotes = append(act.TextNotes, truncate(text, 200))
			}
		case harness.KindToolCallStart, harness.KindToolCallEnd:
			// Some programs tell only the start of a use, some only its end, and some both.
			if e.Tool == nil || e.Tool.Name == "" || begun[e.Tool.ID] {
				continue
			}
			begun[e.Tool.ID] = e.Tool.ID != ""
			use := e.Tool.Name
			if on := e.Tool.On(); on != "" {
				use += "(" + truncate(on, 120) + ")"
			}
			act.ToolCalls = append(act.ToolCalls, use)
		default:
		}
	}
	return act
}

// formatActivityLog renders the pre-processed activities as a human-readable text block for the prompt.
func formatActivityLog(activities []turnActivity) string {
	var sb strings.Builder
	for _, a := range activities {
		ts := ""
		if !a.Timestamp.IsZero() {
			ts = a.Timestamp.Format("2006-01-02 15:04:05")
		}
		fmt.Fprintf(&sb, "[Turn %d%s]\n", a.Turn, ifStr(ts != "", " – "+ts, ""))
		for _, note := range a.TextNotes {
			// Indent and prefix with dash; only include if meaningful.
			note = strings.ReplaceAll(strings.TrimSpace(note), "\n", " ")
			fmt.Fprintf(&sb, "  TEXT: %s\n", note)
		}
		for _, call := range a.ToolCalls {
			fmt.Fprintf(&sb, "  TOOL: %s\n", call)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// ifStr returns a when cond is true, b otherwise. A ternary helper for strings.
func ifStr(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// oversightPhaseRaw is the JSON shape for a single phase as the agent produces it.
type oversightPhaseRaw struct {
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

// runOversightAgent asks an agent about the activity log and
// parses the structured JSON it produces. agent is the sub-agent activity used for
// usage attribution (SandboxActivityOversight or SandboxActivityOversightTest).
func (r *Runner) runOversightAgent(taskID uuid.UUID, agent store.SandboxActivity, activities []turnActivity) ([]store.OversightPhase, error) {
	log := formatActivityLog(activities)

	// Cap total log size to avoid exceeding prompt limits.
	if len(log) > constants.MaxOversightLogBytes {
		log = strings.ToValidUTF8(log[:constants.MaxOversightLogBytes], "") + "\n[...truncated...]"
	}

	prompt := r.promptsMgr.Oversight(log)

	task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID)
	if err != nil {
		logger.Runner.Warn("oversight: get task", "task", taskID, "error", err)
	}

	res, err := r.runAgent(r.shutdownCtx, agents.Oversight, task, prompt, runAgentOpts{
		Activity: agent,
	})
	if err != nil {
		logger.Runner.Warn("oversight: agent failed",
			"task", taskID, "agent", agent, "error", err)
		return nil, err
	}
	phases, _ := res.Parsed.([]store.OversightPhase)
	phases = fillMissingPhaseTimestamps(phases, activities)
	return phases, nil
}

// fillMissingPhaseTimestamps assigns proportional timestamps to oversight
// phases when the model-provided timestamps are clearly unusable:
//   - every phase timestamp is zero (missing), or
//   - multiple phases all carry the same non-zero timestamp.
//
// In those cases, phases are distributed evenly across the available turn
// timestamps: phase i is anchored to the first turn in its proportional slice
// of the activity log.
//
// If the phase timestamps contain multiple distinct non-zero values, the slice
// is returned unchanged so valid model output is preserved.
func fillMissingPhaseTimestamps(phases []store.OversightPhase, activities []turnActivity) []store.OversightPhase {
	if len(phases) == 0 || len(activities) == 0 {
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
	numTurns := len(activities)
	for i := range phases {
		turnIdx := i * numTurns / numPhases
		if turnIdx < numTurns && !activities[turnIdx].Timestamp.IsZero() {
			phases[i].Timestamp = activities[turnIdx].Timestamp
		}
	}
	return phases
}

// parseOversightResult extracts structured phases from Claude's text response.
// Claude is asked to produce raw JSON but may occasionally wrap it in markdown;
// we strip fences and try multiple JSON extraction strategies.
func parseOversightResult(result string) ([]store.OversightPhase, error) {
	result = strings.TrimSpace(result)
	if result == "" {
		return []store.OversightPhase{}, nil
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

	phases := make([]store.OversightPhase, 0, len(rawPhases))
	for _, p := range rawPhases {
		phase := store.OversightPhase{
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
