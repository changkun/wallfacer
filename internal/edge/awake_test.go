// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/awake"
)

type aHold struct{ ended chan struct{} }

func (h aHold) Ended() <-chan struct{} { return h.ended }
func (h aHold) Release()               { close(h.ended) }

func TestServer_KeepsTheComputerAwake(t *testing.T) {
	dir := t.TempDir()
	env := filepath.Join(dir, ".env")
	if err := os.WriteFile(env, []byte("WALLFACER_SERVER_API_KEY=key-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var refused error
	keeper := awake.NewKeeper(func() (awake.Hold, error) { return aHold{make(chan struct{})}, refused })
	var sc *ServerComponents
	start := func() {
		sc = startServer(t, dir, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: env, Awake: keeper}, testFS(t), testFS(t))
	}
	ask := func(method, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/env", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer key-1")
		w := httptest.NewRecorder()
		sc.Srv.Handler.ServeHTTP(w, req)
		return w
	}
	check := func(when string, want bool) {
		t.Helper()
		says := map[bool]string{true: `"keep_awake":true`, false: `"keep_awake":false`}[want]
		if got := ask(http.MethodGet, "").Body.String(); keeper.Awake() != want || !strings.Contains(got, says) {
			t.Errorf("%s: awake %v, want %v; the settings say %s", when, keeper.Awake(), want, got)
		}
	}

	start()
	check("from the start", true)
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":false}`), http.StatusNoContent, "")
	check("switched off", false)
	sc.Shutdown()

	start()
	check("started with the setting off", false)
	refused = errors.New("no bus")
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":true}`), http.StatusServiceUnavailable, "settings_awake")
	check("switched on where that is refused", false)
	refused = nil
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":true}`), http.StatusNoContent, "")
	check("switched on", true)
	sc.Shutdown()
	if keeper.Awake() {
		t.Error("the computer is still kept awake after the server has ended")
	}
}
