// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/store"
)

var (
	failTaskLogUnreadable = newFailure(http.StatusInternalServerError, "task_log_unreadable",
		"The output of this task could not be read. The server log has the reason.")
	failTaskLogQuery = newFailure(http.StatusBadRequest, "task_log_query_invalid",
		"The output of a task can be read from a turn or up to a length, and both are numbers.")
)

// logQuery is what a client wants of the output of a task.
type logQuery struct {
	turns  turnRange
	events bool
	last   int // about how many bytes from the end, or 0 for all
}

// StreamLogs sends the output of a task: what is stored of its turns, then what
// the agent writes in the present one.
//
// ?phase=impl leaves out the turns that tested the work, and ?phase=test the
// ones before them once the task has stopped. ?after= is for a client that has the
// turns up to this one, and ?last= for one that shows only so many bytes of the end.
//
// With ?format=events it is what the agents did, one event a line in a form that is the
// same for every program. Each turn begins with a line of its number, and the present one
// with a line that has none, see [harness.KindTurn].
func (b *Board) StreamLogs(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.store
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}
	running := task.Status == store.TaskStatusInProgress || task.Status == store.TaskStatusCommitting
	q, wrong := readLogQuery(r.URL.Query(), task.TestRunStartTurn, running)
	if wrong != "" {
		failWith(w, r, failTaskLogQuery, nil, map[string]any{"field": wrong})
		return
	}
	read, follow := s.TurnPrinted, b.runner.TaskLogReader
	if q.events {
		read, follow = s.TurnEvents, b.runner.TaskEventsReader
	}
	// The reader comes first, so that a turn that ends now is not missing.
	var live *livelog.Reader
	if running && q.turns.last == 0 {
		live = follow(id)
	}
	stored, err := s.Turns(id)
	if err != nil {
		fail(w, r, failTaskLogUnreadable, err)
		return
	}
	turns := slices.DeleteFunc(stored, func(turn int) bool { return !q.turns.has(turn) })

	flusher, ok := openTextStream(w, r)
	if !ok {
		return
	}
	wrote, err := q.write(r.Context(), w, turns, func(ctx context.Context, turn int) []byte {
		content, err := read(ctx, id, turn)
		if err != nil {
			logger.Handler.Warn("task log: a turn is not complete", "task", id, "turn", turn, "err", err)
		}
		return content
	})
	if err != nil {
		return // the client has gone
	}
	if live == nil {
		if !wrote && !q.events {
			_, _ = io.WriteString(w, noOutput+"\n") // it fails when the client has gone
		}
		return
	}
	if q.events {
		if err := writeTurnLine(w, 0); err != nil {
			return
		}
	}
	flusher.Flush()
	relayLiveChunks(r.Context(), w, flusher, live)
}

const (
	noOutput = "(no output saved for this task)"
	// earlierLeftOut stands before the end of an output, in the form of the line that stands
	// where a turn was cut.
	earlierLeftOut = `{"type":"system","subtype":"earlier_left_out"}`
)

// readLogQuery reads the parameters of a request, or names the one that is wrong.
func readLogQuery(query url.Values, testsFrom int, running bool) (q logQuery, wrong string) {
	q.events = query.Get("format") == "events"
	for name, to := range map[string]*int{"after": &q.turns.after, "last": &q.last} {
		text := query.Get(name)
		if text == "" {
			continue
		}
		n, err := strconv.Atoi(text)
		if err != nil || n < 0 {
			return q, name
		}
		*to = n
	}
	switch phase := query.Get("phase"); {
	case phase == "impl":
		q.turns.last = testsFrom
	case phase == "test" && !running:
		q.turns.after = max(q.turns.after, testsFrom)
	}
	return q, ""
}

// readTurn returns what there is of a turn.
type readTurn func(ctx context.Context, turn int) []byte

// write sends what these turns have put out, and reports whether there was anything.
func (q logQuery) write(ctx context.Context, w io.Writer, turns []int, read readTurn) (wrote bool, err error) {
	skip := 0
	if q.last > 0 {
		all := len(turns)
		if turns, skip = endOf(ctx, turns, q.last, read); skip > 0 || len(turns) < all {
			if _, err := io.WriteString(w, earlierLeftOut+"\n"); err != nil {
				return false, err
			}
		}
	}
	for i, turn := range turns {
		if q.events {
			if err := writeTurnLine(w, turn); err != nil {
				return wrote, err
			}
		}
		content := read(ctx, turn)
		if i == 0 {
			content = content[min(skip, len(content)):]
		}
		if len(bytes.TrimSpace(content)) == 0 {
			continue
		}
		if _, err := w.Write(append(content, '\n')); err != nil {
			return wrote, err
		}
		wrote = true
	}
	return wrote, nil
}

// endOf returns the last turns that have so many bytes together, and how many bytes of the
// first of them come before these and the beginning of a line.
func endOf(ctx context.Context, turns []int, size int, read readTurn) (rest []int, skip int) {
	for i, turn := range slices.Backward(turns) {
		content := read(ctx, turn)
		over := len(content) - size
		if over < 0 {
			size -= len(content)
			continue
		}
		if over > 0 {
			if line := bytes.IndexByte(content[over-1:], '\n'); line >= 0 {
				over += line
			}
		}
		return turns[i:], over
	}
	return turns, 0
}

// writeTurnLine writes the line before the events of a turn, with 0 for the present one.
func writeTurnLine(w io.Writer, turn int) error {
	line, err := json.Marshal(harness.Event{Kind: harness.KindTurn, Turn: turn}, jsonopt.Answer)
	if err != nil {
		return err
	}
	_, err = w.Write(append(line, '\n'))
	return err
}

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
