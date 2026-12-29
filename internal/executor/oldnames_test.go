// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
)

// A conversation that goes on, and instructions that a person has written, use the old names.
func TestAnAgentGetsBothNames(t *testing.T) {
	t.Setenv("WALLFACER_TASK_DIR", "/of/another/one")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: buildFakeAgent(t, "claude")}})
	settings := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(settings, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	said := launchAndDrain(t, b, Spec{
		Name: "names", EnvFile: settings, Harness: harness.Claude, Prompt: "hi", Cwd: t.TempDir(),
		Env: map[string]string{"NEUTRON_TASK_DIR": "/its/folder", "FAKEAGENT_A": "1"},
	})
	want := map[string]any{
		"NEUTRON_TASK_DIR": "/its/folder", "WALLFACER_TASK_DIR": "/its/folder", "NEUTRON_AGENT": "claude", "WALLFACER_AGENT": "claude", "FAKEAGENT_A": "1",
	}
	if got, _ := said["env_echo"].(map[string]any); !maps.Equal(got, want) {
		t.Errorf("the agent has %v, want %v", got, want)
	}
}
