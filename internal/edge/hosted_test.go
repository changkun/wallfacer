// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/atlatere/atlateretest"
)

// The agent at latere.ai can be chosen as soon as the folder with the work of the tasks is shared
// with it. Its state is that of now, without a restart.
func TestHosted_IsReadyOnceTheComputerIsConnected(t *testing.T) {
	_, s := atLatere(t)
	s.start()
	wantResponse(t, s.ask(http.MethodGet, "/api/config"), http.StatusOK, `"agent":{"ready":false,"missing":"This computer is not connected to latere.ai."`)
	computer := atlateretest.Connect(t, filepath.Join(s.configDir, "worktrees"))
	t.Setenv("XDG_STATE_HOME", computer.State)
	wantResponse(t, s.ask(http.MethodGet, "/api/config"), http.StatusOK, `"agent":{"ready":true}`)
	computer.Is("paused")
	wantResponse(t, s.ask(http.MethodGet, "/api/config"), http.StatusOK, `"command":"latere devices resume"`)
}
