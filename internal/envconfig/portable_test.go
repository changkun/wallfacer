// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"latere.ai/x/wallfacer/internal/envconfig"
)

const envWithSecrets = `# Mine
ANTHROPIC_API_KEY=sk-secret-1
WALLFACER_SERVER_API_KEY=secret-2
export MY_PASSWORD=secret-3
OPENAI_BASE_URL=https://me:secret-4@example.com
ANTHROPIC_BASE_URL=https://example.com/v1
WALLFACER_MAX_PARALLEL=7
CLAUDE_DEFAULT_MODEL="a model # 1"
`

func envFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPortable(t *testing.T) {
	got, err := envconfig.Portable(envFile(t, envWithSecrets))
	if err != nil {
		t.Fatal(err)
	}
	if want := "ANTHROPIC_BASE_URL=https://example.com/v1\nCLAUDE_DEFAULT_MODEL=\"a model # 1\"\nWALLFACER_MAX_PARALLEL=7\n"; strings.TrimLeft(string(got), "\n") != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The person goes on with their own keys and the settings of somewhere else.
func TestAdopt(t *testing.T) {
	present := "# Here\nANTHROPIC_API_KEY=mine\nWALLFACER_MAX_PARALLEL=2\nWALLFACER_AGENT_NICE=5\nMY_PASSWORD=mine\n"
	got := string(envconfig.Adopt([]byte(present), []byte("WALLFACER_MAX_PARALLEL=7\nANTHROPIC_BASE_URL=https://example.com\nANTHROPIC_API_KEY=other\n")))
	if want := "# Here\nANTHROPIC_API_KEY=mine\nWALLFACER_MAX_PARALLEL=7\nMY_PASSWORD=mine\n\nANTHROPIC_BASE_URL=https://example.com\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWithSecrets(t *testing.T) {
	keyring.MockInit()
	path := envFile(t, envWithSecrets)
	got, err := envconfig.WithSecrets(path)
	if err != nil || string(got) != envWithSecrets {
		t.Errorf("a file with its keys becomes %q, %v", got, err)
	}

	mode := "keyring"
	if err := envconfig.Update(path, envconfig.Updates{SecretStore: &mode}); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(path); err != nil || strings.Contains(string(raw), "sk-secret-1") {
		t.Fatalf("the key is still in the file: %q, %v", raw, err)
	}
	if got, err = envconfig.WithSecrets(path); err != nil {
		t.Fatal(err)
	}
	cfg, err := envconfig.Parse(envFile(t, string(got)))
	if err != nil || cfg.APIKey != "sk-secret-1" || cfg.SecretStore != "file" || cfg.MaxParallelTasks != 7 {
		t.Errorf("on another computer the settings are %+v, %v", cfg, err)
	}
}
