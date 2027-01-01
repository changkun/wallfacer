// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/atlatere/atlateretest"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// The agent at latere.ai can be chosen as soon as the folder with the work of the tasks is shared
// with it. Its state is that of now, without a restart.
func TestHosted_IsReadyOnceTheComputerIsConnected(t *testing.T) {
	_, s := atLatere(t)
	s.start()
	wantResponse(t, s.ask(http.MethodGet, "/api/config"), http.StatusOK, `"agent":{"ready":false,"missing":"`)
	computer := atlateretest.Connect(t, filepath.Join(s.configDir, "worktrees"))
	t.Setenv("XDG_STATE_HOME", computer.State)
	wantResponse(t, s.ask(http.MethodGet, "/api/config"), http.StatusOK, `"agent":{"ready":true}`)
	computer.Is("paused")
	wantResponse(t, s.ask(http.MethodGet, "/api/config"), http.StatusOK, `"command":"latere devices resume"`)
}

// The server connects the computer by itself once the person has agreed to what that allows, also
// after a restart, until they switch it off.
func TestHosted_TheServerKeepsTheComputerConnected(t *testing.T) {
	_, s := atLatere(t)
	command := atlateretest.Install(t, t.Setenv)
	connect := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		return s.send(http.MethodPut, "/api/latere/connection", body)
	}
	agentIs := func(want string) {
		t.Helper()
		wantResponse(t, s.ask(http.MethodGet, "/api/config"), http.StatusOK, `"agent":`+want)
	}
	settings := filepath.Join(s.configDir, ".env")
	const (
		off   = `{"ready":false,"missing":"The agent of latere.ai cannot use this computer yet. Connect it in Settings › Models.","connection":"off"}`
		on    = `{"ready":true,"connection":"kept"}`
		saved = "WALLFACER_CONNECT_LATERE=true"
	)
	isSaved := func(want bool) {
		t.Helper()
		raw, err := os.ReadFile(settings)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), saved) != want {
			t.Errorf("the settings are %s, and that it is switched on must be there: %v", raw, want)
		}
	}
	s.start()
	agentIs(off)
	w := connect(`{"on":true}`)
	wantResponse(t, w, http.StatusOK, `"text":"`+atlateretest.Folders+`"`)
	agentIs(off)
	isSaved(false)
	var asked latereConnection
	if err := json.Unmarshal(w.Body.Bytes(), &asked, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{"on": true, "consent": asked.Terms.Consent}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	agreed := string(raw)
	command.Full(true)
	wantResponse(t, connect(agreed), http.StatusUnprocessableEntity, "latere_too_many_computers")
	command.Full(false)
	wantResponse(t, connect(agreed), http.StatusOK, "{}")
	agentIs(on)
	isSaved(true)

	s.sc.Shutdown()
	if command.Runs() {
		t.Error("the connection goes on without its server")
	}
	s.env += "\n" + saved
	s.start()
	testwait.For(t, command.Runs)
	agentIs(on)
	wantResponse(t, connect(`{"on":false}`), http.StatusOK, "{}")
	if command.Runs() {
		t.Error("the connection is switched off and goes on")
	}
	agentIs(off)
	isSaved(false)
}

// A switch that is not saved stays where it was.
func TestHosted_WhatIsNotConnected(t *testing.T) {
	service, s := atLatere(t)
	t.Setenv("AUTH_URL", service.URL)
	command := atlateretest.Install(t, t.Setenv)
	s.start()
	refused := func(status int, code string) {
		t.Helper()
		wantResponse(t, s.send(http.MethodPut, "/api/latere/connection", `{"on":true}`), status, code)
		if command.Runs() {
			t.Errorf("%s: the connection is there", code)
		}
	}
	command.Fails("No sandbox.")
	refused(http.StatusBadGateway, "latere_not_connected")
	t.Setenv("PATH", t.TempDir())
	refused(http.StatusUnprocessableEntity, "latere_command_missing")

	computer := atlateretest.Connect(t)
	t.Setenv("XDG_STATE_HOME", computer.State)
	t.Setenv("PATH", filepath.Join(command.State(), "bin"))
	computer.AsksFirst()
	refused(http.StatusUnprocessableEntity, "latere_asks_first")

	computer = atlateretest.Connect(t, filepath.Join(s.configDir, "worktrees"))
	t.Setenv("XDG_STATE_HOME", computer.State)
	settings := filepath.Join(s.configDir, ".env")
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	refused(http.StatusInternalServerError, "latere_connection_not_saved")
	if err := os.Remove(signInFile(t)); err != nil {
		t.Fatal(err)
	}
	refused(http.StatusUnauthorized, "sign_in_required")
}
