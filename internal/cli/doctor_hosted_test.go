// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/atlatere/atlateretest"
	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/harness"
)

// The report says what is missing for the agent at latere.ai, up to a computer on which it works.
func TestRunDoctor_AgentAtLatere(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	harness.IAm(self)
	t.Cleanup(func() { harness.IAm("") })
	const none = "WALLFACER_HOST_CLAUDE_BINARY=/no/such/agent\nWALLFACER_HOST_CODEX_BINARY=/no/such/agent\n"
	service, file := lateretest.NewService(t), filepath.Join(t.TempDir(), "auth-token.json")
	t.Setenv("LATERE_AUTH_TOKEN_FILE", file)
	t.Setenv("AUTH_URL", service.URL)
	t.Setenv("ENV_FILE", "")
	config := t.TempDir()
	worktrees := filepath.Join(config, "worktrees")
	for _, err := range []error{os.Mkdir(worktrees, 0o700), os.WriteFile(filepath.Join(config, ".env"), []byte(none), 0o600)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	report := func() string { return captureStdout(func() { RunDoctor(config, nil) }) }

	wantInReport(t, report(), "Latere is not connected. Sign in or add an API key")
	service.SaveSignIn(file, "latere-cli")
	wantInReport(t, report(), atlateretest.NotConnected())
	computer := atlateretest.Connect(t, worktrees)
	wantInReport(t, report(), "Run latere devices connect --folder "+worktrees+" in a terminal.")
	t.Setenv("WALLFACER_CONNECT_LATERE", "true") // the server connects the computer when it starts
	wantInReport(t, report(), "[ok] Latere, with the agent of latere.ai")
	t.Setenv("WALLFACER_CONNECT_LATERE", "")
	t.Setenv("XDG_STATE_HOME", computer.State)
	if out := report(); !strings.Contains(out, "[ok] Latere, with the agent of latere.ai") {
		t.Errorf("the agent can work, and the report is:\n%s", out)
	}
}
