// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
)

// turnRecord is what an agent did in one turn, for an agent that reads it.
type turnRecord struct {
	Turn  int
	Began time.Time // zero when it is not known
	First int       // the number of the first deed; they are counted through all turns, from 1
	Did   []deed
}

// deed is one thing that an agent did: it said something, used a tool or failed.
type deed struct {
	at     int64  // when, in milliseconds since 1970; 0 when it is not known
	kind   string // TEXT, TOOL or ERROR
	about  string
	with   []string // what else a tool was given, each with its name
	answer string
	failed string
}

// longestInput is how much of one part of the input of a tool a record has, such as the text of
// a file that was written. What a tool answered is as long as its event has it.
const longestInput = 2000

// turnRecords returns what the agents of a task did. The turns of hooks are left out: what a
// reviewer has read and tried is not work on the task, and its verdict stands with the review.
func (r *Runner) turnRecords(ctx context.Context, taskID uuid.UUID) ([]turnRecord, error) {
	s := r.taskStore(taskID)
	task, err := s.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	turns, err := s.Turns(taskID)
	if err != nil {
		return nil, err
	}
	turns = slices.DeleteFunc(turns, func(turn int) bool {
		return slices.ContainsFunc(task.Steps, func(s store.StepRun) bool { return s.Turn == turn && s.IsOfHook() })
	})
	if len(turns) == 0 {
		return nil, nil
	}
	events, err := s.GetEvents(ctx, taskID)
	if err != nil {
		logger.Runner.Warn("the record of a task has no times", "task", taskID, "error", err)
	}
	began := buildTurnTimestamps(events)

	var records []turnRecord
	next := 1
	for _, turn := range turns {
		did, err := s.TurnEvents(ctx, taskID, turn)
		if err != nil {
			logger.Runner.Warn("the summary leaves out a turn", "task", taskID, "turn", turn, "error", err)
			continue
		}
		record := turnRecord{Turn: turn, Began: began[turn], First: next, Did: deedsIn(did)}
		next += len(record.Did)
		records = append(records, record)
	}
	return records, nil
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

// deedsIn returns what the events of a turn tell. What a helper of the agent did counts as its
// work, and what the helper said comes with its end. A tool has one entry, where it was first heard
// of: some programs tell only the start of a use, some only its end, and some both.
func deedsIn(events []byte) []deed {
	var did []deed
	begun := map[string]int{}
	for e := range harness.ReadEvents(events) {
		switch e.Kind {
		case harness.KindAssistantText:
			if text := strings.TrimSpace(e.Text); text != "" && e.Helper == "" {
				did = append(did, deed{at: e.At, kind: "TEXT", about: text})
			}
		case harness.KindError:
			did = append(did, deed{at: e.At, kind: "ERROR", about: e.Text})
		case harness.KindToolCallStart, harness.KindToolCallEnd:
			if e.Tool == nil {
				continue
			}
			at, known := begun[e.Tool.ID]
			if !known {
				if e.Tool.Name == "" {
					continue
				}
				use := useOf(*e.Tool)
				use.at = e.At
				at, did = len(did), append(did, use)
				if e.Tool.ID != "" {
					begun[e.Tool.ID] = at
				}
			}
			if e.Kind == harness.KindToolCallEnd {
				did[at].answer, did[at].failed = e.Tool.Output, e.Tool.Error
			}
		default:
		}
	}
	return did
}

// useOf returns the use of a tool: what it was used on, and what else it was given.
func useOf(t harness.ToolCall) deed {
	on := t.On()
	d := deed{kind: "TOOL", about: t.Name}
	if on != "" {
		d.about += "(" + on + ")"
	}
	var input map[string]any
	if json.Unmarshal(t.Input, &input, jsonopt.Read) != nil {
		return d // it was given nothing, or something without names
	}
	for _, name := range slices.Sorted(maps.Keys(input)) {
		value, isText := input[name].(string)
		if !isText {
			raw, err := json.Marshal(input[name], json.Deterministic(true))
			if err != nil {
				continue // it was read from JSON
			}
			value = string(raw)
		}
		if value != on {
			d.with = append(d.with, name+": "+sanitize.Truncate(value, longestInput))
		}
	}
	return d
}

// String writes the record down. The lines that begin with a number are the outline, and what
// belongs to one is indented.
func (t turnRecord) String() string {
	var s strings.Builder
	fmt.Fprintf(&s, "[Turn %d", t.Turn)
	if !t.Began.IsZero() {
		s.WriteString(", began " + t.Began.Format(time.RFC3339))
	}
	s.WriteString("]\n")
	for i, d := range t.Did {
		fmt.Fprintf(&s, "%d %s: %s", t.First+i, d.kind, indented(d.about))
		for _, with := range d.with {
			s.WriteString("  with " + indented(with))
		}
		if d.answer != "" {
			s.WriteString("  answered " + indented(d.answer))
		}
		if d.failed != "" {
			s.WriteString("  failed " + indented(d.failed))
		}
	}
	return s.String()
}

// indented returns a text whose lines after the first one are indented.
func indented(text string) string {
	return strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n    ") + "\n"
}
