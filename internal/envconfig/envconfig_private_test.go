// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/store"
)

func TestLegacyPlaceholderDoesNotOverrideNativeClaudeLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("export CLAUDE_CODE_OAUTH_TOKEN='your-oauth-token-here' # old template\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OAuthToken != "" {
		t.Fatal("legacy placeholder was treated as a credential")
	}
	raw, err := ReadRaw(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := raw["CLAUDE_CODE_OAUTH_TOKEN"]; exists {
		t.Fatal("legacy placeholder would be passed to the host harness")
	}
}

// The path of every program is a setting that the server may write.
func TestKnownKeysNameEveryProgram(t *testing.T) {
	for _, id := range harness.All() {
		h, _ := harness.Lookup(id)
		if setting := h.Program().Setting; setting != "" && !slices.Contains(knownKeys, setting) {
			t.Errorf("knownKeys lacks %s of %s", setting, id)
		}
	}
}

// TestSandboxByActivity verifies that SandboxByActivity returns a map of all
// non-empty sandbox overrides, and nil when no overrides are configured.
func TestSandboxByActivity(t *testing.T) {
	cfg := Config{
		ImplementationSandbox: "claude",
		TestingSandbox:        "codex",
		TitleSandbox:          "claude",
		OversightSandbox:      "codex",
		CommitMessageSandbox:  "codex",
	}
	got := cfg.SandboxByActivity()
	want := map[store.SandboxActivity]string{
		store.SandboxActivityImplementation: "claude",
		store.SandboxActivityTesting:        "codex",
		store.SandboxActivityTitle:          "claude",
		store.SandboxActivityOversight:      "codex",
		store.SandboxActivityCommitMessage:  "codex",
	}
	if len(got) != len(want) {
		t.Fatalf("SandboxByActivity size = %d, want %d", len(got), len(want))
	}
	for k, v := range want {
		if string(got[k]) != v {
			t.Errorf("SandboxByActivity[%q] = %q, want %q", k, got[k], v)
		}
	}

	emptyCfg := Config{}
	if got := emptyCfg.SandboxByActivity(); got != nil {
		t.Fatalf("expected nil for empty sandbox config, got %#v", got)
	}
}
