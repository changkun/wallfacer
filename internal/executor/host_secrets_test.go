// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
)

func TestHostKeyringCredentialsRefreshBetweenLaunches(t *testing.T) {
	keyring.MockInit()
	bin := buildFakeAgent(t, "fakeagent")
	path := filepath.Join(t.TempDir(), ".env")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, EnvFile: path, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin, harness.OpenCode: bin}})
	if err := os.WriteFile(path, []byte("ANTHROPIC_API_KEY=first-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mode := "keyring"
	if err := envconfig.Update(path, envconfig.Updates{SecretStore: &mode}); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Name: "secret-refresh", Harness: harness.Claude, Prompt: "hi", Cwd: t.TempDir()}
	for _, token := range []string{"first-secret", "second-secret"} {
		if err := envconfig.Update(path, envconfig.Updates{APIKey: &token}); err != nil {
			t.Fatal(err)
		}
		got := firstOf(launchAndDrain(t, b, spec))
		echo, _ := got["env_echo"].(map[string]any)
		if echo["ANTHROPIC_API_KEY"] != token {
			t.Fatal("agent received stale or unresolved credentials")
		}
	}
	keyring.MockInitWithError(errors.New("locked"))
	t.Setenv("ANTHROPIC_API_KEY", "unrelated-inherited-token")
	for _, agent := range []harness.ID{harness.Claude, harness.Codex, harness.OpenCode} {
		spec.Harness = agent
		if _, err := b.Launch(context.Background(), spec); !errors.Is(err, envconfig.ErrSecretStore) {
			t.Fatalf("%s launched with inaccessible credentials: %v", agent, err)
		}
	}
}

// What opens the server itself stands beside the keys of the models, in the settings or in
// the terminal that the server was started in. An agent gets only the rest.
func TestAnAgentGetsNoSecretOfTheServer(t *testing.T) {
	const own = "secret-of-the-server"
	settings := filepath.Join(t.TempDir(), ".env")
	content := "WALLFACER_SERVER_API_KEY=" + own + "\nAUTH_COOKIE_KEY=" + own + "\nOPENAI_API_KEY=key-of-openai\nMY_VALUE=1\n"
	if err := os.WriteFile(settings, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WALLFACER_SERVER_API_KEY", own)
	t.Setenv("AUTH_CLIENT_SECRET", own)
	t.Setenv("AUTH_DOMAIN", "of-the-project")

	got := filepath.Join(t.TempDir(), "environment")
	bin := filepath.Join(t.TempDir(), "agent")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nenv > '"+got+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range harness.All() {
		t.Run(string(id), func(t *testing.T) {
			b := NewHostBackend(HostBackendConfig{AgentNice: -1, EnvFile: settings, Sessions: t.TempDir(), Binaries: harness.Binaries{id: bin}})
			h, err := b.Launch(t.Context(), Spec{Name: "environment", Harness: id, Prompt: "hi", Cwd: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := h.Wait(); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(got)
			if err != nil {
				t.Fatal(err)
			}
			environment := "\n" + string(raw)
			if strings.Contains(environment, own) {
				t.Errorf("the agent has a secret of the server:\n%s", environment)
			}
			for _, want := range []string{"OPENAI_API_KEY=key-of-openai", "MY_VALUE=1", "AUTH_DOMAIN=of-the-project"} {
				if !strings.Contains(environment, "\n"+want+"\n") {
					t.Errorf("the agent lacks %s:\n%s", want, environment)
				}
			}
		})
	}
}

// ENV_FILE can name a file among the temporary ones, which the system removes after some idle days. An
// agent that starts then, as that of a schedule, gets the usual settings.
func TestSettingsFileThatIsGone(t *testing.T) {
	bin := buildFakeAgent(t, "fakeagent")
	usual, gone := filepath.Join(t.TempDir(), ".env"), filepath.Join(t.TempDir(), "gone")
	if err := os.WriteFile(usual, []byte("FAKEAGENT_A=usual\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	named := filepath.Join(t.TempDir(), "named")
	if err := os.WriteFile(named, []byte("FAKEAGENT_A=named\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, file, usual string
		entered           map[string]string
		want              any // nil for nothing
	}{
		{"the file is there", named, usual, nil, "named"},
		{"the file is gone", gone, usual, nil, "usual"},
		{"without a file", "", usual, nil, nil},
		{"settings that are tried", named, usual, map[string]string{"FAKEAGENT_A": "entered"}, "entered"},
		{"none of them are tried", named, usual, map[string]string{}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := NewHostBackend(HostBackendConfig{AgentNice: -1, EnvFile: c.file, DefaultEnvFile: c.usual, Binaries: harness.Binaries{harness.Claude: bin}})
			said := firstOf(launchAndDrain(t, b, Spec{Name: "settings", Harness: harness.Claude, Settings: c.entered, Prompt: "hi", Cwd: t.TempDir()}))
			echo, _ := said["env_echo"].(map[string]any)
			if got := echo["FAKEAGENT_A"]; got != c.want {
				t.Errorf("the agent has %v, want %v", got, c.want)
			}
		})
	}
	both := NewHostBackend(HostBackendConfig{EnvFile: gone, DefaultEnvFile: gone + "-too", Binaries: harness.Binaries{harness.Claude: bin}})
	if _, err := both.Launch(t.Context(), Spec{Name: "settings", Harness: harness.Claude, Prompt: "hi", Cwd: t.TempDir()}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("without any settings file the agent starts: %v", err)
	}
}
