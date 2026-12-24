// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package envconfig

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// TestKnownKeysIncludesHostPiBinary verifies WALLFACER_HOST_PI_BINARY is in the
// managed-keys allowlist so Update round-trips it.
func TestKnownKeysIncludesHostPiBinary(t *testing.T) {
	found := slices.Contains(knownKeys, "WALLFACER_HOST_PI_BINARY")
	if !found {
		t.Error("knownKeys missing WALLFACER_HOST_PI_BINARY")
	}
}

// TestParseEnvLinePreservesHashesInsideQuotes verifies that # characters inside
// double or single quotes are not treated as inline comments.
func TestParseEnvLinePreservesHashesInsideQuotes(t *testing.T) {
	key, value, ok := parseEnvLine(`PROMPT="Improve # parser behavior" # top-level comment`)
	if !ok {
		t.Fatal("expected env line to parse")
	}
	if key != "PROMPT" {
		t.Fatalf("key = %q, want %q", key, "PROMPT")
	}
	if value != "Improve # parser behavior" {
		t.Fatalf("value = %q, want %q", value, "Improve # parser behavior")
	}

	_, value, ok = parseEnvLine(`PROMPT='A#b # inner comment should stay' # keep outer comment`)
	if !ok {
		t.Fatal("expected single-quoted env line to parse")
	}
	if value != "A#b # inner comment should stay" {
		t.Fatalf("value = %q, want %q", value, "A#b # inner comment should stay")
	}
}

// TestStripEnvInlineComment verifies inline comment stripping for unquoted,
// double-quoted, and plain values with trailing comments.
func TestStripEnvInlineComment(t *testing.T) {
	if got := stripEnvInlineComment("value # trailing comment"); got != "value" {
		t.Fatalf("stripEnvInlineComment = %q, want %q", got, "value")
	}
	if got := stripEnvInlineComment(`"value with hash # and escaped \#` + ` chars"`); got != `"value with hash # and escaped \# chars"` {
		t.Fatalf("stripEnvInlineComment double-quoted value = %q, want original", got)
	}
	if got := stripEnvInlineComment("  plain # comment"); got != "plain" {
		t.Fatalf("stripEnvInlineComment = %q, want %q", got, "plain")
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

// TestUpdateSandboxSettings verifies that UpdateSandboxSettings correctly updates
// the default sandbox, sets specified per-activity overrides, clears unmentioned
// activities, and preserves unrelated keys in the file.
func TestUpdateSandboxSettings(t *testing.T) {
	path := t.TempDir() + "/.env"
	initial := strings.Join([]string{
		"WALLFACER_DEFAULT_SANDBOX=claude",
		"WALLFACER_SANDBOX_IMPLEMENTATION=claude",
		"WALLFACER_SANDBOX_TESTING=codex",
		"UNRELATED=keep",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	defaultSandbox := harness.Codex
	if err := UpdateSandboxSettings(path, &defaultSandbox, map[store.SandboxActivity]harness.ID{
		store.SandboxActivityImplementation: harness.Codex,
		store.SandboxActivityTitle:          harness.Claude,
		store.SandboxActivityCommitMessage:  "",
	}); err != nil {
		t.Fatalf("UpdateSandboxSettings: %v", err)
	}

	cfg, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if cfg.DefaultSandbox != "codex" {
		t.Errorf("DefaultSandbox = %q, want codex", cfg.DefaultSandbox)
	}
	if cfg.ImplementationSandbox != "codex" {
		t.Errorf("ImplementationSandbox = %q, want codex", cfg.ImplementationSandbox)
	}
	if cfg.TestingSandbox != "" {
		t.Errorf("TestingSandbox should be cleared, got %q", cfg.TestingSandbox)
	}
	if cfg.CommitMessageSandbox != "" {
		t.Errorf("CommitMessageSandbox should be cleared, got %q", cfg.CommitMessageSandbox)
	}
	if cfg.TitleSandbox != "claude" {
		t.Errorf("TitleSandbox = %q, want claude", cfg.TitleSandbox)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read updated env file: %v", err)
	}
	if !strings.Contains(string(raw), "UNRELATED=keep") {
		t.Fatalf("expected unrelated env key to remain, got: %s", raw)
	}
}
