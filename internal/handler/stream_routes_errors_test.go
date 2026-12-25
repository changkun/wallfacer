// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// liveRunner is a runner whose tasks write to one live log.
type liveRunner struct {
	*runnertest.MockRunner
	log *livelog.Log
}

func (r liveRunner) TaskLogReader(uuid.UUID) *livelog.Reader { return r.log.NewReader() }

// runningTask is a task in progress whose first turn is stored and whose
// second writes to a live log.
type runningTask struct {
	h    *Handler
	id   uuid.UUID
	live *livelog.Log
}

func newRunningTask(t *testing.T, agent harness.ID, storedTurn string) runningTask {
	t.Helper()
	f := newDispatchFixture(t)
	task, err := f.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Timeout: 5, Sandbox: agent})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveTurnOutput(t.Context(), task.ID, 1, []byte(storedTurn), []byte("warning from turn 1")); err != nil {
		t.Fatal(err)
	}
	if err := f.store.ForceUpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	live := livelog.New()
	h := newHandler(t, f.store, liveRunner{&runnertest.MockRunner{}, live}, t.TempDir(), []string{f.ws}, nil)
	return runningTask{h: h, id: task.ID, live: live}
}

// logs is the log request of the task.
func (r runningTask) logs(w http.ResponseWriter, req *http.Request) { r.h.StreamLogs(w, req, r.id) }

// TestStreamRoute_LiveLogFollowsStoredTurns streams a running task: the stored
// turns come first, then what the agent writes, and the stream ends with it.
func TestStreamRoute_LiveLogFollowsStoredTurns(t *testing.T) {
	t.Parallel()
	task := newRunningTask(t, harness.Claude, "turn one")
	rec := newSyncSSERecorder()
	done, _ := startStream(t, task.logs, rec, "/api/tasks/x/logs")
	if !waitForBody(rec, "turn one\nwarning from turn 1\n", testwait.Limit) {
		t.Fatalf("stored turns are missing: %q", rec.body())
	}
	_, _ = fmt.Fprint(task.live, "turn two")
	if !waitForBody(rec, "turn two", testwait.Limit) {
		t.Fatalf("live output is missing: %q", rec.body())
	}
	task.live.Close()
	waitClosed(t, done)
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("content type = %q", got)
	}
}

// TestStreamRoute_NormalizedEvents asks for the events of a running task. Each
// line of the agent becomes one event, stored or live, and other output is left
// out.
func TestStreamRoute_NormalizedEvents(t *testing.T) {
	t.Parallel()
	says := func(text string) string {
		return `{"type":"item.completed","item":{"type":"agent_message","text":"` + text + `"}}` + "\n"
	}
	task := newRunningTask(t, harness.Codex, says("First done."))
	rec := newSyncSSERecorder()
	done, _ := startStream(t, task.logs, rec, "/api/tasks/x/logs?format=normalized")
	_, _ = fmt.Fprint(task.live, "not JSON\n"+says("Working on it."))
	if !waitForBody(rec, "Working on it.", testwait.Limit) {
		t.Fatalf("live event is missing: %q", rec.body())
	}
	task.live.Close()
	waitClosed(t, done)

	lines := strings.Split(strings.TrimSpace(rec.body()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d events, want one for each turn:\n%s", len(lines), rec.body())
	}
	for i, want := range []string{"First done.", "Working on it."} {
		if !strings.Contains(lines[i], `"kind":`) || !strings.Contains(lines[i], want) {
			t.Errorf("event %d = %s, want a kind and %q", i, lines[i], want)
		}
	}
	for _, unwanted := range []string{"not JSON", "warning from turn 1"} {
		if strings.Contains(rec.body(), unwanted) {
			t.Errorf("events contain %q", unwanted)
		}
	}
}

// TestStreamRoute_NormalizedWithoutOutput says in both forms of the log that a
// task has no output.
func TestStreamRoute_NormalizedWithoutOutput(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	task, err := f.store.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "p", Timeout: 5, Sandbox: harness.Codex})
	if err != nil {
		t.Fatal(err)
	}
	logs := func(w http.ResponseWriter, r *http.Request) { f.h.StreamLogs(w, r, task.ID) }
	for target, want := range map[string]string{
		"/logs":                   "(no output saved for this task)\n",
		"/logs?format=normalized": `{"kind":"result","text":"(no output saved for this task)"}` + "\n",
	} {
		if got := callRoute(t, logs, http.MethodGet, target, "").Body.String(); got != want {
			t.Errorf("%s = %q, want %q", target, got, want)
		}
	}
}

// TestStreamRoute_IdleLiveLog sends newlines while the agent writes nothing, so
// the connection stays open, and stops when the client closes the request.
func TestStreamRoute_IdleLiveLog(t *testing.T) {
	setKeepalive(t, 5*time.Millisecond)
	task := newRunningTask(t, harness.Claude, "turn one")
	rec := newSyncSSERecorder()
	done, cancel := startStream(t, task.logs, rec, "/api/tasks/x/logs")
	if !waitForBody(rec, "warning from turn 1\n\n\n", testwait.Limit) {
		t.Fatalf("an idle stream sends no newlines: %q", rec.body())
	}
	cancel()
	waitClosed(t, done)

	gone, _ := startStream(t, task.logs, newDroppedClient(""), "/api/tasks/x/logs")
	waitClosed(t, gone)
}

// TestStreamRoute_LiveLogClientLeaves ends the stream at the first output that
// can no longer be sent.
func TestStreamRoute_LiveLogClientLeaves(t *testing.T) {
	t.Parallel()
	task := newRunningTask(t, harness.Claude, "turn one")
	client := newDroppedClient("warning from turn 1\n")
	done, _ := startStream(t, task.logs, client, "/api/tasks/x/logs")
	waittest.For(t, testwait.Limit, func() bool { return strings.Contains(client.text(), "warning from turn 1\n") })
	_, _ = fmt.Fprint(task.live, "turn two")
	waitClosed(t, done)
	if strings.Contains(client.text(), "turn two") {
		t.Errorf("the client got output after it left: %q", client.text())
	}
}

// TestStreamRoute_EmptyBoard sends an empty list for a board without tasks.
func TestStreamRoute_EmptyBoard(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	rec := newSyncSSERecorder()
	startStream(t, f.h.StreamTasks, rec, "/api/tasks/stream")
	if !waitForBody(rec, "event: snapshot\ndata: []\n", testwait.Limit) {
		t.Errorf("sent %q, want an empty list", rec.body())
	}
}

// TestStreamRoute_WithoutABoard stays open for a board to come.
func TestStreamRoute_WithoutABoard(t *testing.T) {
	t.Parallel()
	rec := newSyncSSERecorder()
	startStream(t, newDispatchFixtureWithStore(t, nil).h.StreamTasks, rec, "/api/tasks/stream")
	if !waitForBody(rec, "event: active_groups\n", testwait.Limit) || strings.Contains(rec.body(), "event: snapshot") {
		t.Errorf("sent %q, want only the counts", rec.body())
	}
}

// TestStreamRoute_CountsAfterReplay reconnects with the last event seen. The
// counts of the workspace groups may have changed while the client was away, so
// they come without waiting for the next change.
func TestStreamRoute_CountsAfterReplay(t *testing.T) {
	t.Parallel()
	f := newDispatchFixture(t)
	seedTask(t, f.store, store.TaskStatusWaiting)
	rec := newSyncSSERecorder()
	startStream(t, f.h.StreamTasks, rec, "/api/tasks/stream?last_event_id="+f.h.currentBoard().eventID(0))
	if !waitForBody(rec, "event: active_groups\n", testwait.Limit) {
		t.Errorf("sent %q, want the counts", rec.body())
	}
	if strings.Contains(rec.body(), "event: snapshot") {
		t.Errorf("sent %q, want a replay", rec.body())
	}
}

// TestStreamRoute_TaskStreamClientLeaves ends the task stream when the client
// is gone at the snapshot, after it, at a replayed change, at a heartbeat and
// at a new change.
func TestStreamRoute_TaskStreamClientLeaves(t *testing.T) {
	const target = "/api/tasks/stream"
	f := newDispatchFixture(t)
	id := uuid.MustParse(seedTask(t, f.store, store.TaskStatusBacklog))
	for _, tc := range []struct{ name, after, query string }{
		{"at the snapshot", "", ""},
		{"after the snapshot", "]\n\n", ""},
		{"at a replayed change", "", "?last_event_id=" + f.h.currentBoard().eventID(0)},
	} {
		client := newDroppedClient(tc.after)
		done, _ := startStream(t, f.h.StreamTasks, client, target+tc.query)
		waitClosed(t, done)
		if strings.Contains(client.text(), "event: active_groups") {
			t.Errorf("%s: the stream went on: %q", tc.name, client.text())
		}
	}

	client := newDroppedClient("(stays until told to leave)")
	done, _ := startStream(t, f.h.StreamTasks, client, target)
	waittest.For(t, testwait.Limit, func() bool { return strings.Contains(client.text(), "event: active_groups") })
	client.leave()
	if err := f.store.UpdateTaskTitle(t.Context(), id, "new title"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, done)

	setKeepalive(t, 5*time.Millisecond)
	client = newDroppedClient("event: heartbeat")
	done, _ = startStream(t, f.h.StreamTasks, client, target)
	waitClosed(t, done)
}

// TestStreamRoute_Unavailable answers a log without a board and a task stream
// over a connection that cannot stream.
func TestStreamRoute_Unavailable(t *testing.T) {
	t.Parallel()
	noStore := newDispatchFixtureWithStore(t, nil).h
	logs := func(w http.ResponseWriter, r *http.Request) { noStore.StreamLogs(w, r, uuid.New()) }
	wantResponse(t, callRoute(t, logs, http.MethodGet, "/api/tasks/x/logs", ""), http.StatusServiceUnavailable, "")

	w := newNonFlushingWriter()
	newTestHandler(t).StreamTasks(w, httptest.NewRequest(http.MethodGet, "/api/tasks/stream", nil))
	if w.code != http.StatusInternalServerError {
		t.Errorf("status without streaming = %d, want 500", w.code)
	}
}
