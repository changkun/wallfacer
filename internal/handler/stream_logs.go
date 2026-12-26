// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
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
// ones before them once the task has stopped. With ?format=events it is what the
// agents did, one event a line in a form that is the same for every program.
func (b *Board) StreamLogs(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.store
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	query := r.URL.Query()
	read, follow, none := s.TurnPrinted, b.runner.TaskLogReader, noOutput+"\n"
	if query.Get("format") == "events" {
		read, follow, none = s.TurnEvents, b.runner.TaskEventsReader, ""
	}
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
		live = follow(id)
	}
	stored, err := s.Turns(id)
	if err != nil {
		fail(w, r, failTaskLogUnreadable, err)
		return
	}

	flusher, ok := openTextStream(w, r)
	if !ok {
		return
	}
	wrote := false
	for _, turn := range stored {
		if !turns.has(turn) {
			continue
		}
		content, err := read(r.Context(), id, turn)
		if err != nil {
			logger.Handler.Warn("task log: a turn is not complete", "task", id, "turn", turn, "err", err)
		}
		if len(bytes.TrimSpace(content)) == 0 {
			continue
		}
		if _, err := w.Write(append(content, '\n')); err != nil {
			return
		}
		wrote = true
	}
	flusher.Flush()
	if live != nil {
		relayLiveChunks(r.Context(), w, flusher, live)
	} else if !wrote {
		_, _ = io.WriteString(w, none) // it fails when the client has gone
	}
}

const noOutput = "(no output saved for this task)"

// turnRange selects turns by their number. The zero value selects all.
type turnRange struct {
	after int // the turns up to this one are left out
	last  int // the last one, or 0 for no end
}

func (t turnRange) has(turn int) bool {
	return (t.after == 0 || turn > t.after) && (t.last == 0 || turn <= t.last)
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
			inLine = !bytes.HasSuffix(data, []byte("\n"))
			flusher.Flush()
		case <-keepalive.C:
			if inLine {
				continue
			}
			if _, err := out.Write([]byte("\n")); err != nil {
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
