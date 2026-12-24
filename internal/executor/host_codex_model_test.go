// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import "testing"

// TestEdge_CodexModelFromTheEnvironment checks that a codex launch without a
// model uses CODEX_DEFAULT_MODEL and that an explicit model wins over it.
func TestEdge_CodexModelFromTheEnvironment(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	b, err := NewHostBackend(HostBackendConfig{AgentNice: -1, CodexBinary: bin})
	if err != nil {
		t.Fatal(err)
	}
	for want, cmd := range map[string][]string{
		"from-env":  {"-p", "hi"},
		"from-task": {"-p", "hi", "--model", "from-task"},
	} {
		lines, _ := launchCodexAndDrain(t, b, ContainerSpec{
			Name:    "wallfacer-codex-model",
			Env:     map[string]string{"WALLFACER_AGENT": "codex", "CODEX_DEFAULT_MODEL": "from-env"},
			Cmd:     cmd,
			WorkDir: t.TempDir(),
		})
		if got := lines[0]["model"]; got != want {
			t.Errorf("argv %v ran model %v, want %s", cmd, got, want)
		}
	}
}
