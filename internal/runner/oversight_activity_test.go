// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/store"
)

// TestEdge_TurnTimestampsSkipUnreadableEvents checks that a span event without
// readable data does not shift the turns after it.
func TestEdge_TurnTimestampsSkipUnreadableEvents(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	got := buildTurnTimestamps([]store.TaskEvent{
		{EventType: store.EventTypeSpanStart, Data: []byte(`"text"`), CreatedAt: at.Add(-time.Hour)},
		{EventType: store.EventTypeSpanStart, Data: []byte(`{"phase":"agent_turn","label":"implementation_1"}`), CreatedAt: at},
	})
	if len(got) != 1 || !got[1].Equal(at) {
		t.Errorf("timestamps = %v, want turn 1 at %v", got, at)
	}
}

// TestEdge_TurnTimestampsOfATaskThatBeganAgain checks that a turn has the time of the last run,
// whose output is the one that is there.
func TestEdge_TurnTimestampsOfATaskThatBeganAgain(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	turn := func(label string, after time.Duration) store.TaskEvent {
		return store.TaskEvent{EventType: store.EventTypeSpanStart, Data: []byte(`{"phase":"agent_turn","label":"` + label + `"}`), CreatedAt: at.Add(after)}
	}
	got := buildTurnTimestamps([]store.TaskEvent{
		turn("agent_turn_1", 0), turn("agent_turn_2", time.Minute),
		turn("agent_turn_1", time.Hour), turn("test_2", 2*time.Hour),
	})
	if !got[1].Equal(at.Add(time.Hour)) || !got[2].Equal(at.Add(2*time.Hour)) || len(got) != 2 {
		t.Errorf("timestamps = %v, want those of the second run", got)
	}
}

// TestEdge_OversightKeepsDistinctTimestamps checks that phases that already
// carry different times keep them.
func TestEdge_OversightKeepsDistinctTimestamps(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	phases := []store.OversightPhase{{Timestamp: at}, {Timestamp: at.Add(time.Minute)}}
	got := fillMissingPhaseTimestamps(phases, []turnRecord{{Turn: 1, Began: at.Add(time.Hour)}})
	if !got[0].Timestamp.Equal(at) || !got[1].Timestamp.Equal(at.Add(time.Minute)) {
		t.Errorf("timestamps = %v, %v, want them unchanged", got[0].Timestamp, got[1].Timestamp)
	}
}

// TestEdge_OversightResultMustBeJSON checks each accepted form of the answer
// with broken JSON inside.
func TestEdge_OversightResultMustBeJSON(t *testing.T) {
	t.Parallel()
	for _, in := range []string{`[{"title":]`, `{"phases":[}`, `Here it is: {"phases":[}`} {
		if phases, err := parseOversightResult(in); err == nil || phases != nil {
			t.Errorf("parse %q = %v, %v, want an error", in, phases, err)
		}
	}
}
