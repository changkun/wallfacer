// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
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
	"latere.ai/x/wallfacer/internal/store"
)

var failTaskLogUnreadable = newFailure(http.StatusInternalServerError, "task_log_unreadable",
	"The output of this task could not be read. The server log has the reason.")

// StreamLogs sends the output of a task: what is stored of its turns, then what
// the agent writes in the present one.
//
// ?phase=impl leaves out the turns that tested the work, and ?phase=test the
// ones before them once the task has stopped. ?format=normalized sends one event
// per line in a form that is the same for every harness.
func (h *Handler) StreamLogs(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s, ok := h.requireStore(w, r)
	if !ok {
		return
	}
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	query := r.URL.Query()
	running := task.Status == store.TaskStatusInProgress || task.Status == store.TaskStatusCommitting
	var turns turnRange
	switch phase := query.Get("phase"); {
	case phase == "impl":
		turns.last = task.TestRunStartTurn
	case phase == "test" && !running:
		turns.after = task.TestRunStartTurn
	}
	// The reader comes first, so that a turn that ends now is not missing.
	var live *livelog.Reader
	if running && query.Get("phase") != "impl" {
		live = h.runner.TaskLogReader(id)
	}
	stored, err := s.ListBlobs(id, "outputs/turn-")
	if err != nil {
		fail(w, r, failTaskLogUnreadable, err)
		return
	}

	flusher, ok := openTextStream(w, r)
	if !ok {
		return
	}
	var out io.Writer = w
	if known, ok := harness.Lookup(task.Sandbox); ok && query.Get("format") == "normalized" {
		events := &normalizingWriter{w: w, h: known}
		defer events.finish()
		out = events
	}
	wrote, err := writeTurns(out, s, id, stored, turns)
	if err != nil {
		return
	}
	flusher.Flush()
	if live != nil {
		relayLiveChunks(r.Context(), out, flusher, live)
	} else if !wrote {
		writeNoOutput(out)
	}
}

// turnRange selects turns by their number. The zero value selects all.
type turnRange struct {
	after int // the turns up to this one are left out
	last  int // the last one, or 0 for no end
}

func (t turnRange) has(turn int) bool {
	return (t.after == 0 || turn > t.after) && (t.last == 0 || turn <= t.last)
}

// writeTurns writes the stored output of the turns, each with an empty line
// after it, and reports whether there was any. The error is that of the
// connection.
func writeTurns(out io.Writer, s *store.Store, id uuid.UUID, stored []string, turns turnRange) (wrote bool, err error) {
	for _, key := range stored {
		name := filepath.Base(key)
		isOutput := strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".stderr.txt")
		if !isOutput || !turns.has(parseTurnNumber(name)) {
			continue
		}
		content, err := s.ReadBlob(id, key)
		if err != nil {
			logger.Handler.Warn("task log: a turn is left out", "task", id, "file", name, "err", err)
			continue
		}
		if len(bytes.TrimSpace(content)) == 0 {
			continue
		}
		if _, err := out.Write(append(content, '\n')); err != nil {
			return wrote, err
		}
		wrote = true
	}
	return wrote, nil
}

// writeNoOutput says that the task has none, in the form of the other output.
func writeNoOutput(out io.Writer) {
	const note = "(no output saved for this task)"
	if events, ok := out.(*normalizingWriter); ok {
		_ = events.send(normalizedEvent{Kind: harness.KindResult.String(), Text: note}) // it fails when the client has gone
		return
	}
	_, _ = fmt.Fprintln(out, note) // as above
}

// chunkReader is the minimal reader the live-chunk relay needs. Both the live
// log reader and the agent-session log reader satisfy it.
type chunkReader interface {
	ReadChunk(ctx context.Context) ([]byte, error)
}

// relayLiveChunks writes chunks from lr to out until the reader ends or ctx is
// cancelled. While idle it sends newlines that keep the connection open, but
// never inside a line, which would break the JSON on it.
func relayLiveChunks(ctx context.Context, out io.Writer, flusher http.Flusher, lr chunkReader) {
	ch := make(chan []byte, 4)
	go pumpChunks(ctx, lr, ch)

	keepalive := time.NewTicker(constants.SSEKeepaliveInterval)
	defer keepalive.Stop()

	inLine := false
	idle := out
	nw, wholeLines := out.(*normalizingWriter)
	if wholeLines {
		idle = nw.w
	}
	for {
		select {
		case <-ctx.Done():
			return
		case data, ok := <-ch:
			if !ok {
				return
			}
			if _, err := out.Write(data); err != nil {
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
