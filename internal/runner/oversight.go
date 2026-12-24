// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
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
// or set to 0 (disabled). Mirrors the pattern used by titleModelFromEnvForSandbox.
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

// buildActivityLog reads all turn NDJSON files and produces a compact per-turn
// activity summary, cross-referencing event timestamps. fromTurn is the first
// turn number to include (1-indexed); pass 1 to include all turns.
func (r *Runner) buildActivityLog(ctx context.Context, taskID uuid.UUID, fromTurn int) ([]turnActivity, error) {
	// A task with no outputs directory lists as empty, so an error here is a
	// storage fault, and the caller records it as one.
	keys, err := r.taskStore(taskID).ListBlobs(taskID, "outputs/turn-")
	if err != nil {
		return nil, fmt.Errorf("list turn outputs: %w", err)
	}

	// Filter to .json turn files only (not stderr).
	var turnKeys []string
	for _, key := range keys {
		if strings.HasSuffix(key, ".json") {
			turnKeys = append(turnKeys, key)
		}
	}
	if len(turnKeys) == 0 {
		return nil, nil
	}
	slices.Sort(turnKeys)

	// Build a turn→timestamp index from output events.
	events, err := r.taskStore(taskID).GetEvents(ctx, taskID)
	if err != nil {
		logger.Runner.Warn("oversight: GetEvents failed", "task", taskID, "error", err)
	}
	turnTimestamps := buildTurnTimestamps(events)

	var activities []turnActivity
	for i, key := range turnKeys {
		turnNum := i + 1
		if turnNum < fromTurn {
			continue // Skip turns before the requested boundary.
		}
		raw, err := r.taskStore(taskID).ReadBlob(taskID, key)
		if err != nil {
			continue
		}
		act := parseTurnActivity(raw, turnNum)
		if ts, ok := turnTimestamps[turnNum]; ok {
			act.Timestamp = ts
		}
		activities = append(activities, act)
	}
	return activities, nil
}

// buildTurnTimestamps maps turn number → timestamp by scanning span_start
// events for the "agent_turn" phase. Using span_start times (when the
// container began) rather than output event times (when the container
// finished) ensures that phase timestamps align with span.StartedAt in the
// flamegraph, preventing the first span of each phase from being
// misattributed to the preceding phase.
func buildTurnTimestamps(events []store.TaskEvent) map[int]time.Time {
	result := make(map[int]time.Time)
	turn := 0
	for _, e := range events {
		if e.EventType != store.EventTypeSpanStart {
			continue
		}
		var data store.SpanData
		if err := json.Unmarshal(e.Data, &data, jsonopt.Read); err != nil {
			continue
		}
		if data.Phase != "agent_turn" {
			continue
		}
		turn++
		result[turn] = e.CreatedAt
	}
	return result
}

// ndjsonLine is used to parse individual NDJSON messages from agent output.
type ndjsonLine struct {
	Type    string         `json:"type"`
	Message jsontext.Value `json:"message"`
	Item    *ndjsonItem    `json:"item"`
}

type ndjsonMessage struct {
	Content jsontext.Value `json:"content"`
}

type ndjsonContent struct {
	Type  string         `json:"type"`
	Text  string         `json:"text"`
	Name  string         `json:"name"`
	Tool  string         `json:"tool_name"`
	Input jsontext.Value `json:"input"`
}

type ndjsonItem struct {
	ID               string         `json:"id"`
	Type             string         `json:"type"`
	Text             string         `json:"text"`
	Command          string         `json:"command"`
	Name             string         `json:"name"`
	Tool             string         `json:"tool"`
	ToolName         string         `json:"tool_name"`
	Input            jsontext.Value `json:"input"`
	AggregatedOutput string         `json:"aggregated_output"`
	ExitCode         *int           `json:"exit_code"`
}

// parseTurnActivity extracts tool calls and text snippets from a raw turn NDJSON file.
// The function handles two NDJSON formats:
//   - Claude format: {"type":"assistant","message":{"content":[...]}} messages
//   - Codex format: {"type":"item.started"/"item.completed","item":{...}} events
//
// seenCodexCommands deduplicates Codex items that emit both started and completed
// events for the same command ID.
func parseTurnActivity(raw []byte, turnNum int) turnActivity {
	act := turnActivity{Turn: turnNum}
	seenCodexCommands := map[string]bool{}

	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var msg ndjsonLine
		if err := json.Unmarshal([]byte(line), &msg, jsonopt.Read); err != nil {
			continue
		}
		if (msg.Type == "item.started" || msg.Type == "item.completed") && msg.Item != nil {
			item := msg.Item
			switch item.Type {
			case "agent_message":
				if t := strings.TrimSpace(item.Text); t != "" {
					t = truncate(t, 200)
					act.TextNotes = append(act.TextNotes, t)
				}
			case "command_execution", "bash":
				command := normalizeCodexCommand(item.Command)
				command = truncate(command, 120)
				if command != "" {
					if msg.Type == "item.started" {
						if item.ID != "" && seenCodexCommands[item.ID] {
							break
						}
						act.ToolCalls = append(act.ToolCalls, inferCodexToolName(command)+"("+command+")")
						if item.ID != "" {
							seenCodexCommands[item.ID] = true
						}
					} else if item.ID == "" || !seenCodexCommands[item.ID] {
						act.ToolCalls = append(act.ToolCalls, inferCodexToolName(command)+"("+command+")")
						if item.ID != "" {
							seenCodexCommands[item.ID] = true
						}
					}
				}
			default:
				tool, input := codexToolFromItem(item)
				if tool == "" {
					continue
				}
				input = truncate(input, 120)
				call := tool
				if input != "" {
					call += "(" + input + ")"
				}
				if msg.Type == "item.started" {
					if item.ID != "" && seenCodexCommands[item.ID] {
						break
					}
					act.ToolCalls = append(act.ToolCalls, call)
					if item.ID != "" {
						seenCodexCommands[item.ID] = true
					}
				} else if item.ID == "" || !seenCodexCommands[item.ID] {
					act.ToolCalls = append(act.ToolCalls, call)
					if item.ID != "" {
						seenCodexCommands[item.ID] = true
					}
				}
			}
			continue
		}
		if msg.Type != "assistant" || len(msg.Message) == 0 {
			continue
		}
		var m ndjsonMessage
		if err := json.Unmarshal(msg.Message, &m, jsonopt.Read); err != nil {
			continue
		}
		for _, block := range parseContentBlocks(m.Content) {
			switch block.Type {
			case "text":
				if t := strings.TrimSpace(block.Text); t != "" {
					t = truncate(t, 200)
					act.TextNotes = append(act.TextNotes, t)
				}
			case "tool_use", "tool_call":
				name := canonicalizeToolName(block.Name)
				if name == "" {
					name = canonicalizeToolName(block.Tool)
				}
				if name == "" {
					continue
				}
				input := extractToolInputGo(name, parseRawInput(block.Input))
				input = truncate(input, 120)
				entry := name
				if input != "" {
					entry += "(" + input + ")"
				}
				act.ToolCalls = append(act.ToolCalls, entry)
			}
		}
	}
	return act
}

// parseContentBlocks decodes a JSON content field that may be either an array
// of content blocks or a single content block object.
func parseContentBlocks(raw jsontext.Value) []ndjsonContent {
	if len(raw) == 0 {
		return nil
	}
	var blocks []ndjsonContent
	if err := json.Unmarshal(raw, &blocks, jsonopt.Read); err == nil {
		return blocks
	}
	var single ndjsonContent
	if err := json.Unmarshal(raw, &single, jsonopt.Read); err == nil {
		return []ndjsonContent{single}
	}
	return nil
}

// canonicalizeToolName maps various tool name spellings (bash, command_execution,
// read_file, etc.) to their display-friendly canonical forms (Bash, Read, Write, etc.).
func canonicalizeToolName(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bash", "command_execution":
		return "Bash"
	case "read", "read_file", "read_file_tool", "file_read", "readfile":
		return "Read"
	case "write", "write_file", "write_file_tool", "file_write", "writefile":
		return "Write"
	case "edit", "edit_file", "modify_file":
		return "Edit"
	case "glob":
		return "Glob"
	case "grep", "search", "find":
		return "Grep"
	case "websearch", "web_search":
		return "WebSearch"
	case "webfetch", "web_fetch":
		return "WebFetch"
	case "task":
		return "Task"
	default:
		return strings.TrimSpace(name)
	}
}

// codexToolFromItem extracts the canonicalized tool name and input summary
// from a Codex-format NDJSON item, checking Type, Name, ToolName, and Tool fields.
func codexToolFromItem(item *ndjsonItem) (string, string) {
	toolName := canonicalizeToolName(item.Type)
	if toolName == "" || toolName == item.Type {
		if item.Name != "" {
			toolName = canonicalizeToolName(item.Name)
		}
	}
	if toolName == "" && item.ToolName != "" {
		toolName = canonicalizeToolName(item.ToolName)
	}
	if toolName == "" && item.Tool != "" {
		toolName = canonicalizeToolName(item.Tool)
	}
	return toolName, extractToolInputGo(toolName, parseRawInput(item.Input))
}

// inferCodexToolName classifies a shell command string as Read, Write, or Bash
// based on the first word (cat→Read, git commit→Write, etc.). Used when
// Codex items report commands without an explicit tool type.
func inferCodexToolName(command string) string {
	cmd := strings.ToLower(strings.TrimSpace(command))
	if cmd == "" {
		return "Bash"
	}
	trim := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return s
		}
		s = strings.TrimPrefix(s, "sudo ")
		s = strings.TrimSpace(s)
		return s
	}
	command = trim(cmd)
	if strings.Contains(command, "| tee ") || strings.Contains(command, " > ") || strings.Contains(command, ">>") || strings.HasPrefix(command, "cat >") || strings.HasPrefix(command, "cat>>") {
		return "Write"
	}

	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "Bash"
	}
	first := fields[0]
	switch first {
	case "cat", "sed", "head", "tail", "less", "stat", "pwd", "find", "grep", "rg":
		return "Read"
	case "git", "apply_patch", "cp", "mv", "rm", "mkdir", "rmdir", "touch", "chmod", "chown", "tee":
		if first == "git" && len(fields) >= 2 {
			switch fields[1] {
			case "add", "commit", "mv", "rm", "reset", "restore", "checkout", "switch":
				return "Write"
			case "show", "status", "diff", "log":
				return "Read"
			}
		}
		return "Write"
	default:
		return "Bash"
	}
}

// extractToolInputGo returns a short representative string for a tool call
// given the tool name and its input map. Mirrors the logic in modal.js.
func extractToolInputGo(name string, input map[string]any) string {
	name = canonicalizeToolName(name)
	if input == nil {
		return ""
	}
	str := func(key string) string {
		if v, ok := input[key]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	switch name {
	case "Bash":
		return str("command")
	case "Read":
		return str("file_path")
	case "Write":
		return str("file_path")
	case "Edit":
		return str("file_path")
	case "Glob":
		return str("pattern")
	case "Grep":
		return str("pattern")
	case "WebFetch":
		return str("url")
	case "WebSearch":
		return str("query")
	case "Task":
		if p := str("prompt"); p != "" {
			return truncate(p, 120)
		}
		return ""
	default:
		for _, key := range []string{"file_path", "command", "pattern", "query", "path"} {
			if v := str(key); v != "" {
				return v
			}
		}
		return ""
	}
}

// parseRawInput decodes a JSON raw input into a map for extractToolInputGo.
func parseRawInput(raw jsontext.Value) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	// Try string first (some formats encode input as a JSON string).
	var s string
	if json.Unmarshal(raw, &s, jsonopt.Read) == nil {
		var m map[string]any
		_ = json.Unmarshal([]byte(s), &m, jsonopt.Read)

		return m
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m, jsonopt.Read)

	return m
}

// normalizeCodexCommand strips the "/bin/bash -lc" wrapper and surrounding
// quotes that Codex prepends to shell commands, returning the inner command.
func normalizeCodexCommand(command string) string {
	cmd := strings.TrimSpace(command)
	const prefix = "/bin/bash -lc "
	if !strings.HasPrefix(cmd, prefix) {
		return cmd
	}
	rest := strings.TrimSpace(strings.TrimPrefix(cmd, prefix))
	if len(rest) >= 2 {
		if (rest[0] == '\'' && rest[len(rest)-1] == '\'') || (rest[0] == '"' && rest[len(rest)-1] == '"') {
			rest = rest[1 : len(rest)-1]
		}
	}
	rest = strings.ReplaceAll(rest, "\\'", "'")
	rest = strings.ReplaceAll(rest, "\\\"", "\"")
	return rest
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

// runOversightAgent runs a lightweight agent container with the activity log and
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
		Activity:   agent,
		SmallModel: true,
	})
	if err != nil {
		logger.Runner.Warn("oversight: agent container failed",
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
