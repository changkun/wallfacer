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
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// TestRelayLiveChunks_KeepaliveBetweenLines is idle in the middle of a line, for
// several keepalives, and once more after it. The line arrives in one piece,
// raw or normalized, and the client got newlines while nothing else came.
func TestRelayLiveChunks_KeepaliveBetweenLines(t *testing.T) {
	const first, second = `{"type":"item.completed","item":{"type":"agent_`, `message","text":"whole"}}` + "\n"
	codex, _ := harness.Lookup(harness.Codex)
	for name, tc := range map[string]struct {
		wrap func(w http.ResponseWriter) http.ResponseWriter
		line string // what the client must find
		idle int    // newlines sent beside it
	}{
		"raw":        {func(w http.ResponseWriter) http.ResponseWriter { return w }, first + second, 3},
		"normalized": {func(w http.ResponseWriter) http.ResponseWriter { return &normalizingWriter{w: w, h: codex} }, `"text":"whole"`, 6},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				log := livelog.New()
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(t.Context())
				idle := func() { time.Sleep(3*constants.SSEKeepaliveInterval + time.Second) }
				go func() {
					_, _ = log.Write([]byte(first))
					idle()
					_, _ = log.Write([]byte(second))
					idle()
					log.Close()
				}()
				relayLiveChunks(tc.wrap(rec), rec, req, log.NewReader())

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
