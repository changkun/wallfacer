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

// A key that somebody has once exported in the shell stands before every sign-in for the
// programs. It must not decide against what the person has chosen in the settings.
func TestWhatAnAgentGetsInWith(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	const elsewhere = "ANTHROPIC_BASE_URL=https://ai.example.com\n"
	for name, c := range map[string]struct {
		on       harness.ID
		shell    map[string]string
		settings string
		signedIn bool
		want     map[string]string
	}{
		"the token of the settings": {
			on: harness.Claude, shell: map[string]string{"ANTHROPIC_API_KEY": "old", "ANTHROPIC_AUTH_TOKEN": "older"},
			settings: "CLAUDE_CODE_OAUTH_TOKEN=mine\nANTHROPIC_API_KEY=key\n",
			want:     map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "mine"},
		},
		"the key of the settings": {
			on: harness.Claude, shell: map[string]string{"ANTHROPIC_API_KEY": "old", "ANTHROPIC_AUTH_TOKEN": "older"},
			settings: "ANTHROPIC_API_KEY=mine\n",
			want:     map[string]string{"ANTHROPIC_API_KEY": "mine"},
		},
		"the sign-in of the program": {
			on: harness.Claude, shell: map[string]string{"ANTHROPIC_API_KEY": "old"}, signedIn: true,
			want: map[string]string{},
		},
		"the shell, when there is nothing else": {
			on: harness.Claude, shell: map[string]string{"ANTHROPIC_API_KEY": "old"},
			want: map[string]string{"ANTHROPIC_API_KEY": "old"},
		},
		"the key for another address": {
			on: harness.Claude, settings: elsewhere + "CLAUDE_CODE_OAUTH_TOKEN=token\nANTHROPIC_API_KEY=key\n", signedIn: true,
			want: map[string]string{"ANTHROPIC_API_KEY": "key"},
		},
		"the shell for another address": {
			on: harness.Claude, shell: map[string]string{"ANTHROPIC_AUTH_TOKEN": "gateway"}, settings: elsewhere, signedIn: true,
			want: map[string]string{"ANTHROPIC_AUTH_TOKEN": "gateway"},
		},
		"a setting that has no field": {
			on: harness.Claude, shell: map[string]string{"ANTHROPIC_API_KEY": "old"}, settings: "ANTHROPIC_AUTH_TOKEN=mine\n", signedIn: true,
			want: map[string]string{"ANTHROPIC_API_KEY": "old", "ANTHROPIC_AUTH_TOKEN": "mine"},
		},
		// Codex reads its key from a variable of its own.
		"the key of OpenAI": {
			on: harness.Codex, shell: map[string]string{"CODEX_API_KEY": "old"}, settings: "OPENAI_API_KEY=mine\n",
			want: map[string]string{"CODEX_API_KEY": "mine"},
		},
		"the sign-in of Codex": {
			on: harness.Codex, shell: map[string]string{"CODEX_API_KEY": "old"}, signedIn: true,
			want: map[string]string{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, variable := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CODEX_API_KEY", "ANTHROPIC_BASE_URL"} {
				t.Setenv(variable, c.shell[variable])
			}
			if c.signedIn {
				t.Setenv("FAKEAGENT_SIGNED_IN", "1")
			}
			path := filepath.Join(t.TempDir(), ".env")
			if err := os.WriteFile(path, []byte(c.settings), 0o600); err != nil {
				t.Fatal(err)
			}
			b := NewHostBackend(HostBackendConfig{AgentNice: -1, EnvFile: path, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin}})
			spec := Spec{Name: "access", Harness: c.on, Prompt: "hi", Cwd: t.TempDir()}
			var said map[string]any
			if c.on == harness.Codex {
				lines, _ := launchCodexAndDrain(t, b, spec)
				said = lines[0]
			} else {
				said = launchAndDrain(t, b, spec)
			}
			got := map[string]string{}
			echo, _ := said["env_echo"].(map[string]any)
			for name, value := range echo {
				if name != "WALLFACER_AGENT" && name != "PYTHONDONTWRITEBYTECODE" {
					got[name], _ = value.(string)
				}
			}
			if !maps.Equal(got, c.want) {
				t.Errorf("the agent has %v, want %v", got, c.want)
			}
		})
	}
}

// Codex reads the address of the API from no variable.
func TestCodexGetsTheAddressOfTheSettings(t *testing.T) {
	bin := buildFakeAgent(t, "codex")
	path := filepath.Join(t.TempDir(), ".env")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, EnvFile: path, Binaries: harness.Binaries{harness.Codex: bin}})
	for settings, want := range map[string]string{
		"OPENAI_BASE_URL=https://ai.example.com/v1\n": `openai_base_url="https://ai.example.com/v1"`,
		"": "",
	} {
		if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
		lines, _ := launchCodexAndDrain(t, b, Spec{Name: "address", Harness: harness.Codex, Prompt: "hi", Cwd: t.TempDir()})
		if got := lines[0]["config"]; got != want {
			t.Errorf("with %q codex gets the setting %q, want %q", settings, got, want)
		}
	}
}
