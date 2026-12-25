// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/pkg/sse"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// StreamTasks sends the tasks of the open workspace and every change to them as
// server-sent events, and follows when another workspace is opened. While none
// is open it waits for one.
//
//	snapshot      all live tasks, with include_archived=true the archived ones
//	              too; the first event of a workspace
//	task-updated  a task as it is now: created, changed, archived, taken out of
//	              the archive or restored
//	task-deleted  {"id"} of a task that was deleted
//	workspace     {"id"} of the workspace that is open now, empty for none; its
//	              snapshot follows
//	active_groups task counts of every workspace with an open store
//	heartbeat     nothing has happened
//
// A client that connects again with the id of the last event it received, in
// last_event_id or the Last-Event-ID header, gets the changes since then, or a
// snapshot when they are not known.
func (h *Handler) StreamTasks(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	lastEventID := cmp.Or(query.Get("last_event_id"), r.Header.Get("Last-Event-ID"))

	stream := sse.NewWriter(w)
	if stream == nil {
		return
	}
	stream.Flush() // without an open workspace the first event may be long in coming

	// Before the open workspace is read, so that no switch falls in between.
	var switches <-chan workspace.Snapshot
	if h.workspace != nil {
		id, ch := h.workspace.Subscribe()
		defer h.workspace.Unsubscribe(id)
		switches = ch
	}
	s := boardStream{
		out: stream, h: h, viewer: principalFromRequest(r),
		includeArchived: query.Get("include_archived") == "true",
	}
	defer s.leave()
	if err := s.resume(r.Context(), h.currentBoard(), lastEventID); err != nil {
		return
	}

	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()
	for {
		var err error
		select {
		case <-r.Context().Done():
			return
		case <-switches:
			// A changed folder of the same workspace is announced here as well.
			if now := h.currentBoard(); now != s.board {
				err = s.switchTo(r.Context(), now)
			}
		case delta, ok := <-s.changes:
			if !ok { // too slow for the changes; the client connects again
				return
			}
			err = s.change(r.Context(), delta)
		case <-keepalive.C:
			err = stream.Heartbeat()
		}
		if err != nil {
			return
		}
	}
}

// StreamLogs streams live container logs for an in-progress task, or serves
// saved turn outputs for tasks that are no longer running.
// When phase=impl is specified, serves only the implementation-phase turn files
// (up to task.TestRunStartTurn) so the UI can display impl and test outputs separately.
func (h *Handler) StreamLogs(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}

	// ?format=normalized rewrites the raw harness-native stream into
	// normalized-event NDJSON via the task's harness ParseEvent, so the client
	// renders one trajectory shape across every harness. Installed before the
	// phase/live/stored branching so all serve paths inherit it. If the task's
	// harness is unregistered, fall through serving the raw stream unchanged.
	if r.URL.Query().Get("format") == "normalized" {
		if hImpl, ok := harness.Lookup(task.Sandbox); ok {
			nw := &normalizingWriter{w: w, h: hImpl}
			defer nw.finish()
			w = nw
		}
	}

	// Implementation-phase logs: serve only the turns that belong to the
	// implementation agent (before the test run started).
	if r.URL.Query().Get("phase") == "impl" {
		h.serveStoredLogsUpTo(w, r, id, task.TestRunStartTurn)
		return
	}

	// Test-phase logs: serve only the turns that belong to the test agent
	// (after the implementation turns). Only meaningful for completed tasks
	// where the test agent has already run.
	if r.URL.Query().Get("phase") == "test" && task.Status != store.TaskStatusInProgress && task.Status != store.TaskStatusCommitting {
		h.serveStoredLogsFrom(w, r, id, task.TestRunStartTurn)
		return
	}

	if task.Status != store.TaskStatusInProgress && task.Status != store.TaskStatusCommitting {
		// Container is gone (--rm). Serve saved stderr from disk instead.
		h.serveStoredLogs(w, r, id)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	// Prefer the in-process live log reader for the running turn; otherwise
	// serve the saved turn outputs from disk. (Host processes stream through
	// the live reader; there is no container log to shell out to.)
	if lr := h.runner.TaskLogReader(id); lr != nil {
		h.streamLiveLog(w, r, flusher, id, lr)
		return
	}
	h.serveStoredLogs(w, r, id)
}

// streamLiveLog streams output from the in-process live log buffer for the
// currently running turn. It first sends any stored turn outputs (completed
// turns from earlier in the execution), then streams the live turn data.
func (h *Handler) streamLiveLog(w http.ResponseWriter, r *http.Request, flusher http.Flusher, id uuid.UUID, lr *livelog.Reader) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	// Send previously completed turns from disk so the client has the
	// full history (not just the current turn).
	h.writeStoredTurns(w, id)
	flusher.Flush()

	// Stream the current turn's live output.
	relayLiveChunks(w, flusher, r, lr)
}

// chunkReader is the minimal reader the live-chunk relay needs. Both the live
// log reader and the agent-session log reader satisfy it.
type chunkReader interface {
	ReadChunk(ctx context.Context) ([]byte, error)
}

// relayLiveChunks streams chunks from lr to w as text/plain until the reader
// ends or the request context is cancelled. While idle it sends newlines that
// keep the connection open, but never inside a line, which would break the JSON
// on it. The producer goroutine's send is guarded by the request context so a
// disconnected client with a full channel buffer cannot strand it forever.
func relayLiveChunks(w http.ResponseWriter, flusher http.Flusher, r *http.Request, lr chunkReader) {
	ch := make(chan []byte, 4)
	go pumpChunks(r.Context(), lr, ch)

	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()

	inLine := false
	idle := io.Writer(w)
	nw, wholeLines := w.(*normalizingWriter)
	if wholeLines {
		idle = nw.w
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case data, ok := <-ch:
			if !ok {
				return
			}
			if _, err := w.Write(data); err != nil {
				return
			}
			inLine = !wholeLines && !bytes.HasSuffix(data, []byte("\n"))
			flusher.Flush()
		case <-keepalive.C:
			if inLine {
				continue
			}
			if _, err := idle.Write([]byte("\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// pumpChunks reads chunks from lr and forwards them to ch until the reader
// ends or ctx is cancelled, closing ch on exit. The send is guarded by ctx so
// a cancelled (disconnected) consumer with a full buffer cannot strand this
// goroutine — ReadChunk is otherwise the only place that observes ctx, and it
// is not reached while the producer is blocked on a full channel.
func pumpChunks(ctx context.Context, lr chunkReader, ch chan<- []byte) {
	defer close(ch)
	for {
		data, err := lr.ReadChunk(ctx)
		if len(data) > 0 {
			select {
			case ch <- data:
			case <-ctx.Done():
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// writeStoredTurns writes all previously stored turn outputs to w.
// It is a non-failing best-effort helper — errors are silently ignored.
func (h *Handler) writeStoredTurns(w http.ResponseWriter, id uuid.UUID) {
	s, ok := h.currentStore()
	if !ok {
		return
	}
	keys, err := s.ListBlobs(id, "outputs/turn-")
	if err != nil {
		return
	}
	for _, key := range keys {
		name := filepath.Base(key)
		if !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".stderr.txt") {
			continue
		}
		content, readErr := s.ReadBlob(id, key)
		if readErr != nil || len(strings.TrimSpace(string(content))) == 0 {
			continue
		}
		_, _ = w.Write(content)
		_, _ = fmt.Fprintln(w)
	}
}

// serveStoredLogs serves saved turn output for tasks no longer running.
func (h *Handler) serveStoredLogs(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	h.serveStoredLogsRange(w, r, id, 0, 0)
}

// serveStoredLogsUpTo serves saved turn files up to maxTurn (inclusive).
// If maxTurn is 0, all turn files are served.
func (h *Handler) serveStoredLogsUpTo(w http.ResponseWriter, r *http.Request, id uuid.UUID, maxTurn int) {
	h.serveStoredLogsRange(w, r, id, 0, maxTurn)
}

// serveStoredLogsFrom serves saved turn files after fromTurn (exclusive).
// If fromTurn is 0, all turn files are served.
func (h *Handler) serveStoredLogsFrom(w http.ResponseWriter, r *http.Request, id uuid.UUID, fromTurn int) {
	h.serveStoredLogsRange(w, r, id, fromTurn, 0)
}

// serveStoredLogsRange serves saved turn files in the range (fromTurn, maxTurn].
// fromTurn=0 means no lower bound; maxTurn=0 means no upper bound.
func (h *Handler) serveStoredLogsRange(w http.ResponseWriter, r *http.Request, id uuid.UUID, fromTurn, maxTurn int) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	keys, err := s.ListBlobs(id, "outputs/turn-")
	if err != nil {
		http.Error(w, "no logs saved for this task", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	wrote := false
	for _, key := range keys {
		name := filepath.Base(key)
		if !strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".stderr.txt") {
			continue
		}
		turn := parseTurnNumber(name)
		if maxTurn > 0 && turn > maxTurn {
			continue
		}
		if fromTurn > 0 && turn <= fromTurn {
			continue
		}
		content, readErr := s.ReadBlob(id, key)
		if readErr != nil || len(strings.TrimSpace(string(content))) == 0 {
			continue
		}
		if _, writeErr := w.Write(content); writeErr != nil {
			return
		}
		if _, writeErr := fmt.Fprintln(w); writeErr != nil {
			return
		}
		wrote = true
	}
	if !wrote {
		const note = "(no output saved for this task)"
		var err error
		if nw, ok := w.(*normalizingWriter); ok {
			err = nw.send(normalizedEvent{Kind: harness.KindResult.String(), Text: note})
		} else {
			_, err = fmt.Fprintln(w, note)
		}
		if err != nil {
			logger.Handler.Debug("output response write failed", "error", err)
		}
	}
}

// parseTurnNumber extracts the numeric turn index from a file name like
// "turn-0001.json" or "turn-0001.stderr.txt". Returns 0 if not parseable.
func parseTurnNumber(name string) int {
	base := strings.TrimPrefix(name, "turn-")
	before, _, ok := strings.Cut(base, ".")
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(before)
	return n
}
