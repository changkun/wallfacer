// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/newer"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestServer_SaysThatThereIsANewerRelease(t *testing.T) {
	var asked atomic.Int32
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		http.Redirect(w, r, "/releases/tag/v0.9.0", http.StatusFound)
	}))
	defer github.Close()

	dir := t.TempDir()
	env := filepath.Join(dir, ".env")
	writeFile(t, env, "WALLFACER_SERVER_API_KEY=key-1\n")
	var sc *ServerComponents
	var looker *newer.Looker
	start := func() {
		looker = newer.NewLooker(github.URL+"/releases", "0.8.0", "")
		sc = startServer(t, dir, ServerConfig{
			LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: env,
			Version: "0.8.0", Newer: looker,
		}, testFS(t), testFS(t))
	}
	ask := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer key-1")
		w := httptest.NewRecorder()
		sc.Srv.Handler.ServeHTTP(w, req)
		return w
	}
	known := func() *newer.Release {
		t.Helper()
		var settings struct {
			Newer *newer.Release `json:"newer"`
		}
		if err := json.Unmarshal(ask(http.MethodGet, "/api/config", "").Body.Bytes(), &settings, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		return settings.Newer
	}
	found := func() bool { return known() != nil }

	start()
	waittest.For(t, testwait.Limit, found)
	if got, want := *known(), (newer.Release{Version: "0.9.0", Page: github.URL + "/releases/tag/v0.9.0"}); got != want {
		t.Errorf("the console is told %+v, want %+v", got, want)
	}
	wantResponse(t, ask(http.MethodGet, "/api/env", ""), http.StatusOK, `"look_for_updates":true`)
	wantResponse(t, ask(http.MethodPut, "/api/env", `{"look_for_updates":false}`), http.StatusNoContent, "")
	if found() {
		t.Error("it is still told after that was switched off")
	}
	sc.Shutdown()

	before := asked.Load()
	start()
	wantResponse(t, ask(http.MethodGet, "/api/env", ""), http.StatusOK, `"look_for_updates":false`)
	wantResponse(t, ask(http.MethodPut, "/api/env", `{"keep_awake":"never"}`), http.StatusNoContent, "")
	sc.Shutdown() // it would end a question that was on its way
	if got := asked.Load(); got != before {
		t.Errorf("%d requests by a server that was started with the setting off", got-before)
	}

	start()
	wantResponse(t, ask(http.MethodPut, "/api/env", `{"look_for_updates":true}`), http.StatusNoContent, "")
	waittest.For(t, testwait.Limit, found)
	sc.Shutdown()
	if looker.Newer() != nil {
		t.Error("it still looks after the server has ended")
	}
}
