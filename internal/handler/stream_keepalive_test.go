// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// TestRelayLiveChunks_KeepaliveBetweenLines is idle in the middle of a line, for
// several keepalives, and once more after it. The line arrives in one piece, and
// the client got newlines while nothing else came.
func TestRelayLiveChunks_KeepaliveBetweenLines(t *testing.T) {
	t.Parallel()
	const first, second = `{"kind":"assistant","text`, `":"whole"}` + "\n"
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
		relayLiveChunks(t.Context(), rec, rec, log.NewReader())
		if got, want := rec.Body.String(), first+second+"\n\n\n"; got != want {
			t.Errorf("sent %q, want %q", got, want)
		}
	})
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
		"/api/comments/stream":      h.StreamComments,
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
