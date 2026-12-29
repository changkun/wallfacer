// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/store"
)

func TestReadRequest_UnknownTask(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, suffix := range []string{"/diff", "/spans", "/commits", "/oversight", "/review/transcript", "/board"} {
		wantReply(t, a.get(uuid.New(), suffix), http.StatusNotFound, `"code":"task_not_found"`)
	}
}

// A task that was never reviewed has an empty transcript.
func TestReadRequest_TranscriptWithoutReview(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	rec := a.get(a.seed(t, store.TaskStatusWaiting, "s"), "/review/transcript")
	wantReply(t, rec, http.StatusOK, `{"session_id":"","running":false,"forks":[]}`)
}

// A page of events answers only the kinds asked for, and an empty page is an
// empty list.
func TestReadRequest_EventPages(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	must(t, a.s.InsertEvent(t.Context(), id, store.EventTypeError, map[string]string{"error": "x"}))
	type page struct {
		Events []struct {
			Type store.EventType `json:"event_type"`
		} `json:"events"`
	}
	rec := a.get(id, "/events?types=error,")
	wantReply(t, rec, http.StatusOK, "")
	if got := decode[page](t, rec).Events; len(got) != 1 || got[0].Type != store.EventTypeError {
		t.Errorf("events = %+v, want the one error", got)
	}
	wantReply(t, a.get(id, "/events?after=100000"), http.StatusOK, `"events":[]`)
	all := decode[page](t, a.get(id, "/events?limit=100")).Events
	if some := decode[page](t, a.get(id, "/events?types=,")).Events; len(some) != len(all) {
		t.Errorf("an empty list of kinds answers %d events, want all %d", len(some), len(all))
	}
}

func TestReadRequest_WhatTheHistoryDoesNotKnow(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusDone, "")
	for query, field := range map[string]string{
		"after=x": "after", "after=-1": "after", "limit=x": "limit", "limit=0": "limit", "types=error,none": "types",
	} {
		wantReply(t, a.get(id, "/events?"+query), http.StatusBadRequest, `"code":"task_history_query_invalid"`)
		wantReply(t, a.get(id, "/events?"+query), http.StatusBadRequest, `"field":"`+field+`"`)
	}
	wantReply(t, a.get(id, "/outputs/turn-0009.json"), http.StatusNotFound, `"code":"task_output_not_found"`)
	wantReply(t, a.get(id, "/outputs/..%2f..%2ftask.json"), http.StatusBadRequest, `"code":"task_output_name_invalid"`)
	wantReply(t, a.get(id, "/outputs/a..json"), http.StatusBadRequest, `"code":"task_output_name_invalid"`)
}

// The transcript keeps what can be read, and never leaves the folder of the
// review.
func TestReadRequest_TranscriptWithDamagedLines(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	wt := filepath.Join(dir, "work")
	session := filepath.Join(dir, ".review", "sessions", "s-1")
	must(t, os.MkdirAll(wt, 0o700))
	must(t, os.MkdirAll(session, 0o700))
	write := func(path, content string) { must(t, os.WriteFile(path, []byte(content), 0o600)) }
	write(filepath.Join(dir, ".review", "sessions", "notes.txt"), "not a session")
	write(filepath.Join(dir, "secret.txt"), "outside the review")
	write(filepath.Join(session, "ok.md"), "an attack")
	write(filepath.Join(session, "end.json"), "{")
	lines := []string{"", "not json"}
	for _, path := range []string{"ok.md", "../../../secret.txt", filepath.Join(dir, "secret.txt"), "gone.md", ""} {
		lines = append(lines, toJSON(t, map[string]any{"fork": 1, "round": 1, "role": "critic", "path": path}))
	}
	write(filepath.Join(session, "transcript.jsonl"), strings.Join(lines, "\n"))

	a := newAPI(t)
	id := a.seedWith(t, store.TaskStatusWaiting, "sess-1", dir, wt)
	rec := a.get(id, "/review/transcript")
	wantReply(t, rec, http.StatusOK, `"session_id":"s-1"`)
	got := decode[struct {
		Forks []struct {
			Rounds []struct {
				Body string `json:"body"`
			} `json:"rounds"`
		} `json:"forks"`
		Outcome *struct{} `json:"outcome"`
	}](t, rec)
	if len(got.Forks) != 1 || len(got.Forks[0].Rounds) != 5 || got.Forks[0].Rounds[0].Body != "an attack" {
		t.Fatalf("forks = %+v, want one with five rounds", got.Forks)
	}
	for i, r := range got.Forks[0].Rounds[1:] {
		if r.Body != "" {
			t.Errorf("round %d shows %q", i+2, r.Body)
		}
	}
	if got.Outcome != nil {
		t.Error("a damaged result is shown as a result")
	}
}

// Session usage outside the asked days is left out.
func TestReadRequest_StatsForTheLastDays(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	now, key := time.Now().UTC(), dataKey(t, a)
	for _, age := range []int{1, 40} {
		must(t, store.AppendAgentSessionUsage(a.config, key, store.TurnUsageRecord{Timestamp: now.AddDate(0, 0, -age), CostUSD: 1}))
	}
	type stats struct {
		Sessions map[string]struct {
			Rounds int `json:"round_count"`
		} `json:"agent_sessions"`
	}
	for query, want := range map[string]int{"": 2, "?days=7": 1} {
		rec := a.do(http.MethodGet, "/stats"+query, "")
		wantReply(t, rec, http.StatusOK, "")
		if got := decode[stats](t, rec).Sessions[key].Rounds; got != want {
			t.Errorf("stats%s count %d rounds, want %d", query, got, want)
		}
	}
}

type historyPage struct {
	Events []store.TaskEvent `json:"events"`
	Next   int64             `json:"next_after"`
	Total  int               `json:"total_filtered"`
}

// Without a query the answer has the whole history, and where to go on from.
func TestTaskHistory_All(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	id := a.seed(t, store.TaskStatusBacklog, "")
	read := func() historyPage {
		t.Helper()
		rec := a.get(id, "/events")
		wantReply(t, rec, http.StatusOK, `"has_more":false`)
		return decode[historyPage](t, rec)
	}
	before := read()
	for i := range 1001 { // a page has 1000 at most
		must(t, a.s.InsertEvent(t.Context(), id, store.EventTypeOutput, i))
	}
	all := read()
	if n := len(before.Events) + 1001; len(all.Events) != n || all.Total != n || all.Next != all.Events[n-1].ID {
		t.Errorf("of %d entries there are %d, %d are counted, and it goes on after %d", n, len(all.Events), all.Total, all.Next)
	}
}
