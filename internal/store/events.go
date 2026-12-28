// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/pagination"
	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// InsertEvent appends a new event to the task's audit trail. When ctx
// carries a *Principal (via WithActorPrincipal), the resulting event
// is stamped with the caller's ActorSub and ActorType so downstream
// consumers (the task event trace, the audit-log spec) can attribute
// mutations. An empty context produces an event with both fields
// empty, which matches pre-Phase-2 records.
//
// A long text of an error or of the system is kept without its middle. Programs print such
// texts. What a person or an agent has said is kept whole.
func (s *Store) InsertEvent(ctx context.Context, taskID uuid.UUID, eventType EventType, data any) error {
	jsonData, err := json.Marshal(data, jsonopt.Write)
	if err != nil {
		return err
	}
	if printed := eventType == EventTypeError || eventType == EventTypeSystem; printed && len(jsonData) > constants.EventTextLimit {
		if jsonData, err = withoutMiddles(jsonData); err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.tasks[taskID]; !ok {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}

	actorSub, actorType := actorFromContext(ctx)

	if err := s.loadEvents(taskID); err != nil {
		return err
	}
	seq := s.nextSeq[taskID]
	event := TaskEvent{
		ID:        int64(seq),
		TaskID:    taskID,
		EventType: eventType,
		Data:      jsonData,
		CreatedAt: time.Now(),
		ActorSub:  actorSub,
		ActorType: actorType,
	}

	if err := s.backend.SaveEvent(taskID, seq, event); err != nil {
		return err
	}

	s.events[taskID] = append(s.events[taskID], event)
	s.nextSeq[taskID] = seq + 1
	return nil
}

// withoutMiddles shortens the long texts in the data of an event.
func withoutMiddles(data []byte) ([]byte, error) {
	var said any
	if err := json.Unmarshal(data, &said, jsonopt.Read); err != nil {
		return nil, fmt.Errorf("shorten an event: %w", err)
	}
	var shorten func(any) any
	shorten = func(value any) any {
		switch value := value.(type) {
		case string:
			return withoutMiddle(value, constants.EventTextLimit)
		case map[string]any:
			for name := range value {
				value[name] = shorten(value[name])
			}
			return value
		default:
			return value
		}
	}
	return json.Marshal(shorten(said), jsonopt.Write)
}

// withoutMiddle returns the beginning and the end of a text with more than most bytes: what
// a program says first and last tells the most about why it failed.
func withoutMiddle(text string, most int) string {
	if len(text) <= most {
		return text
	}
	begins := sanitize.TruncateBytes(text, most/2)
	ends := strings.ToValidUTF8(text[len(text)-most/2:], "")
	return fmt.Sprintf("%s\n\n[%d KB are left out here]\n\n%s", begins, (len(text)-most)>>10+1, ends)
}

// GetEvents returns a copy of all events for a task in order.
func (s *Store) GetEvents(_ context.Context, taskID uuid.UUID) ([]TaskEvent, error) {
	events, err := s.eventsOf(taskID)
	return slices.Clone(events), err
}

// eventsOf returns the events of a task, which nobody may change. Those of a task that has
// ended are read from disk when somebody asks for them first.
func (s *Store) eventsOf(id uuid.UUID) ([]TaskEvent, error) {
	s.mu.RLock()
	events, loaded := s.events[id], s.eventsLoaded[id]
	s.mu.RUnlock()
	if loaded {
		return events, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err := s.loadEvents(id)
	return s.events[id], err
}

// EventsPage holds the result of a paginated event query.
type EventsPage struct {
	Events        []TaskEvent
	NextAfter     int64
	HasMore       bool
	TotalFiltered int
}

// GetEventsPage returns a filtered, paginated page of events for a task.
//
// afterID is the exclusive cursor: only events with ID > afterID are returned.
// Use 0 to start from the beginning.
//
// limit caps the number of returned events. Values ≤ 0 default to 200; the
// maximum accepted value is 1000.
//
// typeSet restricts results to the given event types. A nil or empty map means
// all event types are included.
func (s *Store) GetEventsPage(_ context.Context, taskID uuid.UUID, afterID int64, limit int, typeSet map[EventType]struct{}) (EventsPage, error) {
	events, err := s.eventsOf(taskID)
	if err != nil {
		return EventsPage{}, err
	}

	var filter func(TaskEvent) bool
	if len(typeSet) > 0 {
		filter = func(ev TaskEvent) bool {
			_, ok := typeSet[ev.EventType]
			return ok
		}
	}

	// Paginate using event ID as the cursor key.
	// Default page size is 200, hard max is 1000.
	p := pagination.Paginate(
		events,
		func(ev TaskEvent) int64 { return ev.ID },
		afterID, limit, 200, 1000,
		filter,
	)

	return EventsPage{
		Events:        p.Items,
		NextAfter:     p.NextCursor,
		HasMore:       p.HasMore,
		TotalFiltered: p.TotalFiltered,
	}, nil
}

// SpanResult holds the paired timing data for a single execution span.
// EndedAt is zero and DurationMS is 0 for unclosed spans (no matching span_end).
//
//ts:export
type SpanResult struct {
	Phase      string    `json:"phase"`
	Label      string    `json:"label"`
	StartedAt  time.Time `json:"started_at"`
	EndedAt    time.Time `json:"ended_at"`
	DurationMS int64     `json:"duration_ms"`
}

// ComputeSpans pairs span_start/span_end events from the provided slice and
// returns a []SpanResult sorted by StartedAt. Unclosed spans are included
// with a zero EndedAt and DurationMS=0. When a phase+label key has multiple
// span_start events before a span_end, the most recent start wins.
func ComputeSpans(events []TaskEvent) ([]SpanResult, error) {
	type spanKey struct {
		phase string
		label string
	}
	startTimes := make(map[spanKey]time.Time)
	var spans []SpanResult

	for _, ev := range events {
		if ev.EventType != EventTypeSpanStart && ev.EventType != EventTypeSpanEnd {
			continue
		}
		var data SpanData
		if err := json.Unmarshal(ev.Data, &data, jsonopt.Read); err != nil {
			continue
		}
		key := spanKey{phase: data.Phase, label: data.Label}
		if ev.EventType == EventTypeSpanStart {
			// If the same phase+label starts again before ending, the
			// previous start is overwritten (most recent start wins).
			startTimes[key] = ev.CreatedAt
		} else {
			if startedAt, ok := startTimes[key]; ok {
				spans = append(spans, SpanResult{
					Phase:      data.Phase,
					Label:      data.Label,
					StartedAt:  startedAt,
					EndedAt:    ev.CreatedAt,
					DurationMS: ev.CreatedAt.Sub(startedAt).Milliseconds(),
				})
				delete(startTimes, key)
			}
		}
	}

	// Include unclosed spans (span_start with no matching span_end).
	for key, startedAt := range startTimes {
		spans = append(spans, SpanResult{
			Phase:      key.phase,
			Label:      key.label,
			StartedAt:  startedAt,
			EndedAt:    time.Time{},
			DurationMS: 0,
		})
	}

	slices.SortFunc(spans, func(a, b SpanResult) int {
		return a.StartedAt.Compare(b.StartedAt)
	})

	return spans, nil
}

// numberedTraceFile represents a parsed trace file name (e.g. "0042.json")
// with its extracted sequence number. Used by FilesystemBackend to identify
// individual event files that have not yet been compacted.
type numberedTraceFile struct {
	name string // original file name, e.g. "0042.json"
	seq  int    // parsed sequence number, e.g. 42
}

// parseNumberedTraceFile extracts the sequence number from a trace file name
// like "0042.json". Returns false for non-numeric or non-.json file names
// (e.g. "compact.ndjson", "README.txt").
func parseNumberedTraceFile(name string) (numberedTraceFile, bool) {
	if !strings.HasSuffix(name, ".json") {
		return numberedTraceFile{}, false
	}
	base := strings.TrimSuffix(name, ".json")
	if base == "" {
		return numberedTraceFile{}, false
	}
	seq, err := strconv.Atoi(base)
	if err != nil {
		return numberedTraceFile{}, false
	}
	return numberedTraceFile{name: name, seq: seq}, true
}

// compactTaskEvents delegates to the backend to compact events for a task.
// The events to compact are taken from the in-memory event list, filtered
// to include only events with ID ≤ maxSeq.
func (s *Store) compactTaskEvents(taskID uuid.UUID, maxSeq int64) error {
	// Read events from memory. This is called from a background goroutine
	// after the lock has been released, so we need to acquire a read lock.
	s.mu.RLock()
	allEvents := s.events[taskID]
	var eventsToCompact []TaskEvent
	for _, evt := range allEvents {
		if evt.ID <= maxSeq {
			eventsToCompact = append(eventsToCompact, evt)
		}
	}
	s.mu.RUnlock()

	if len(eventsToCompact) == 0 {
		return nil
	}

	return s.backend.CompactEvents(taskID, eventsToCompact)
}
