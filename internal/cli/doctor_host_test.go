// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDoctor_ClaudeMissing(t *testing.T) {
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	// Explicit bogus claude path; codex intentionally unset.
	if err := os.WriteFile(envFile, []byte("WALLFACER_HOST_CLAUDE_BINARY=/no/such/claude\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	out := captureStdout(func() {
		RunDoctor(configDir, nil)
	})

	if !strings.Contains(out, "[!]") || !strings.Contains(out, "claude") {
		t.Errorf("expected [!] claude line:\n%s", out)
	}
	if !strings.Contains(out, "issue(s) found") {
		t.Errorf("expected issue summary:\n%s", out)
	}
	wantInReport(t, out, "there is no program at /no/such/claude, which WALLFACER_HOST_CLAUDE_BINARY names", "Install Claude Code: npm i -g @anthropic-ai/claude-code")
}
