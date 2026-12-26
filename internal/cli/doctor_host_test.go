// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFakeCLI creates a minimal script at dir/name that echoes a version
// string and exits 0. Used to stand in for claude / codex on $PATH or via
// the WALLFACER_HOST_*_BINARY env vars.
func writeFakeCLI(t *testing.T, dir, name, version string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	script := "#!/bin/sh\necho " + version + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRunDoctor_BinariesPresent verifies the host-backend readiness
// block: both binaries resolved, [ok] lines emitted, no image/runtime
// output.
func TestRunDoctor_BinariesPresent(t *testing.T) {
	configDir := t.TempDir()
	claudePath := writeFakeCLI(t, t.TempDir(), "claude", "claude/1.2.3")
	codexPath := writeFakeCLI(t, t.TempDir(), "codex", "codex-0.99")
	cursorPath := writeFakeCLI(t, t.TempDir(), "cursor-agent", "cursor-2026.06")
	envFile := filepath.Join(configDir, ".env")
	content := "ANTHROPIC_API_KEY=sk-ant-test1234\n" +
		"WALLFACER_HOST_CLAUDE_BINARY=" + claudePath + "\n" +
		"WALLFACER_HOST_CODEX_BINARY=" + codexPath + "\n" +
		"WALLFACER_HOST_CURSOR_BINARY=" + cursorPath + "\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	out := captureStdout(func() {
		RunDoctor(configDir, nil)
	})

	if !strings.Contains(out, "[ok] Claude Code: "+claudePath) {
		t.Errorf("missing claude binary line:\n%s", out)
	}
	if !strings.Contains(out, "[ok] Codex: "+codexPath) {
		t.Errorf("missing codex binary line:\n%s", out)
	}
	if !strings.Contains(out, "[ok] Cursor CLI: "+cursorPath) {
		t.Errorf("missing cursor binary line:\n%s", out)
	}
	// Don't assert the specific version string: the `--version` probe runs
	// with a 2s timeout so a loaded test machine (parallel `go test ./...`)
	// can kill the shell wrapper before it prints, which is flaky. The
	// binary-path assertion above is enough to confirm the host branch
	// resolved the binary and emitted the right banner.
	if strings.Contains(out, "Sandbox image:") {
		t.Errorf("host mode should not print Sandbox image line:\n%s", out)
	}
	if strings.Contains(out, "Container runtime:") {
		t.Errorf("host mode should not print Container runtime line:\n%s", out)
	}
}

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
	wantInReport(t, out, "there is no program at /no/such/claude, which WALLFACER_HOST_CLAUDE_BINARY names", "Install it: npm i -g @anthropic-ai/claude-code")
}
