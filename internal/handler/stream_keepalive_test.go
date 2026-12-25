// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// TestRelayLiveChunks_KeepaliveBetweenLines is idle in the middle of a line, for
// several keepalives, and once more after it. The line arrives in one piece,
// raw or normalized, and the client got newlines while nothing else came.
func TestRelayLiveChunks_KeepaliveBetweenLines(t *testing.T) {
	t.Parallel()
	const first, second = `{"type":"item.completed","item":{"type":"agent_`, `message","text":"whole"}}` + "\n"
	codex, _ := harness.Lookup(harness.Codex)
	for name, tc := range map[string]struct {
		wrap func(w io.Writer) io.Writer
		line string // what the client must find
		idle int    // newlines sent beside it
	}{
		"raw":        {func(w io.Writer) io.Writer { return w }, first + second, 3},
		"normalized": {func(w io.Writer) io.Writer { return &normalizingWriter{w: w, h: codex} }, `"text":"whole"`, 6},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				log := livelog.New()
				rec := httptest.NewRecorder()
				idle := func() { time.Sleep(3*constants.SSEKeepaliveInterval + time.Second) }
				go func() {
					_, _ = log.Write([]byte(first))
					idle()
					_, _ = log.Write([]byte(second))
					idle()
					log.Close()
				}()
				relayLiveChunks(t.Context(), tc.wrap(rec), rec, log.NewReader())

				got := rec.Body.String()
				if !strings.Contains(got, tc.line) {
					t.Errorf("sent %q, want the line %q in it", got, tc.line)
				}
				if n := strings.Count(got, "\n") - 1; n != tc.idle {
					t.Errorf("sent %d newlines while idle, want %d: %q", n, tc.idle, got)
				}
			})
		})
	}
}

// TestStreams_SendHeartbeatsWhileIdle has nothing to report. The console takes a
// stream that is silent for longer than two heartbeats for a dead one.
func TestStreams_SendHeartbeatsWhileIdle(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t)
	h.SetCommentRelay(NewCommentRelay())
	for path, serve := range map[string]http.HandlerFunc{
		"/api/tasks/stream":         h.StreamTasks,
		"/api/git/stream":           h.GitStatusStream,
		"/api/specs/stream":         h.SpecTreeStream,
		"/api/explorer/stream":      h.ExplorerStream,
		"/api/spec-comments/stream": h.StreamSpecComments,
	} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				rec := newSyncSSERecorder()
				startStream(t, serve, rec, path)
				time.Sleep(3*constants.SSEKeepaliveInterval + time.Second)
				if n := strings.Count(rec.body(), "event: heartbeat"); n != 3 {
					t.Errorf("sent %d heartbeats in three intervals, want 3", n)
				}
			})
		})
	}
}
