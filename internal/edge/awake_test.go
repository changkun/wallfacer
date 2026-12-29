// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/awake"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
)

type aHold struct{ ended chan struct{} }

func (h aHold) Ended() <-chan struct{} { return h.ended }
func (h aHold) Release()               { close(h.ended) }

// TestServer_KeepsTheComputerAwake checks that the computer stays awake while an agent works,
// and always or never where somebody has set that.
func TestServer_KeepsTheComputerAwake(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the agent is a shell script")
	}
	dir := t.TempDir()
	env, agent := filepath.Join(dir, ".env"), filepath.Join(dir, "agent")
	if err := os.WriteFile(agent, []byte("#!/bin/sh\nexec sleep 600\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env, []byte("WALLFACER_SERVER_API_KEY=key-1\nWALLFACER_HOST_CLAUDE_BINARY="+agent+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var refuses atomic.Bool
	keeper := awake.NewKeeper(func() (awake.Hold, error) {
		if refuses.Load() {
			return nil, errors.New("no bus")
		}
		return aHold{make(chan struct{})}, nil
	})
	start := func() *ServerComponents {
		return startServer(t, dir, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: env, Awake: keeper}, testFS(t), testFS(t))
	}
	sc := start()
	ask := func(method, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, "/api/env", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer key-1")
		w := httptest.NewRecorder()
		sc.Srv.Handler.ServeHTTP(w, req)
		return w
	}
	check := func(when string, set awake.When, want bool) {
		t.Helper()
		if got := ask(http.MethodGet, "").Body.String(); keeper.Awake() != want || !strings.Contains(got, fmt.Sprintf(`"keep_awake":%q`, set)) {
			t.Errorf("%s: awake %v, want %v; the settings are %s", when, keeper.Awake(), want, got)
		}
	}

	check("before any agent", awake.WhileWorking, false)
	running, err := sc.Runner.SandboxBackend().Launch(t.Context(), executor.Spec{Harness: harness.Claude, Request: harness.Request{Prompt: "Go"}, Name: "one"})
	if err != nil {
		t.Fatal(err)
	}
	waittest.For(t, 30*time.Second, keeper.Awake)
	check("while an agent works", awake.WhileWorking, true)
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":"never"}`), http.StatusNoContent, "")
	check("set to never", awake.Never, false)
	if err := running.Kill(); err != nil {
		t.Fatal(err)
	}
	_, _ = running.Wait() // it was killed
	sc.Shutdown()

	sc = start()
	check("started with never", awake.Never, false)
	refuses.Store(true)
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":"always"}`), http.StatusServiceUnavailable, "settings_awake")
	check("set to always where that is refused", awake.Never, false)
	refuses.Store(false)
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":"always"}`), http.StatusNoContent, "")
	check("set to always", awake.Always, true)
	sc.Shutdown()
	if keeper.Awake() {
		t.Error("the computer is still kept awake after the server has ended")
	}

	sc = start()
	check("started with always", awake.Always, true)
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":"sometimes"}`), http.StatusBadRequest, "")
	wantResponse(t, ask(http.MethodPut, `{"keep_awake":"working"}`), http.StatusNoContent, "")
	check("back to the default", awake.WhileWorking, false)
	sc.Shutdown()
	if saved, err := os.ReadFile(env); err != nil || strings.Contains(string(saved), "KEEP_AWAKE=true") {
		t.Errorf("the settings file is %s, %v", saved, err)
	}
}
