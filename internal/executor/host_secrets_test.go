// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package executor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/harness"
)

func TestHostKeyringCredentialsRefreshBetweenLaunches(t *testing.T) {
	keyring.MockInit()
	bin := buildFakeAgent(t, "fakeagent")
	b := NewHostBackend(HostBackendConfig{AgentNice: -1, Binaries: harness.Binaries{harness.Claude: bin, harness.Codex: bin, harness.OpenCode: bin}})
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("ANTHROPIC_API_KEY=first-secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mode := "keyring"
	if err := envconfig.Update(path, envconfig.Updates{SecretStore: &mode}); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Name: "secret-refresh", EnvFile: path, Harness: harness.Claude, Prompt: "hi", Cwd: t.TempDir()}
	for _, token := range []string{"first-secret", "second-secret"} {
		if err := envconfig.Update(path, envconfig.Updates{APIKey: &token}); err != nil {
			t.Fatal(err)
		}
		got := launchAndDrain(t, b, spec)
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
