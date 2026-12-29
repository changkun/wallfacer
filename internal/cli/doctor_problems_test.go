// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// doctorReport runs doctor on a config directory whose env file holds env.
func doctorReport(t *testing.T, env string) string {
	t.Helper()
	t.Setenv("ENV_FILE", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	return captureStdout(func() { RunDoctor(dir, nil) })
}

func wantInReport(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, want := range parts {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
}

// agentEnv is an env file with credentials and bin as every agent CLI.
func agentEnv(bin string) string {
	return "ANTHROPIC_API_KEY=sk-ant-test1234\nOPENAI_API_KEY=sk-openai-test1234\nWALLFACER_HOST_CLAUDE_BINARY=" + bin +
		"\nWALLFACER_HOST_CODEX_BINARY=" + bin + "\nWALLFACER_HOST_CURSOR_BINARY=" + bin + "\n"
}

// TestCommand_DoctorAllGreen lets git stand for each agent CLI: it is there on
// every platform and answers --version.
func TestCommand_DoctorAllGreen(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	out := doctorReport(t, agentEnv(git))
	wantInReport(t, out,
		"[ok] Claude, with Claude Code: "+git+"\n     git version",
		"[ok] OpenAI, with Codex: "+git+"\n     git version",
		"[ok] Cursor, with Cursor CLI: "+git+"\n     git version",
		"All checks passed. Ready to run.")
	if strings.Contains(out, "[!]") || strings.Contains(out, "sk-ant-test1234") || strings.Contains(out, "earlier version") {
		t.Errorf("a clean report marks a problem, shows the credential or takes the new folder for an old one:\n%s", out)
	}
}

// TestCommand_DoctorCLIThatFails lets the test binary stand for each agent
// CLI: it refuses --version. Only the account that agents use when nobody
// chooses is required, so only it counts as an issue.
func TestCommand_DoctorCLIThatFails(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for env, marks := range map[string][3]string{"": {"[!]", "[ ]", "[ ]"}, "WALLFACER_MODEL=gpt-5\n": {"[ ]", "[!]", "[ ]"}} {
		wantInReport(t, doctorReport(t, agentEnv(exe)+env),
			marks[0]+" Claude, with Claude Code: "+exe+"\n    It does not say its version",
			marks[1]+" OpenAI, with Codex: "+exe+"\n    It does not say its version",
			marks[2]+" Cursor, with Cursor CLI: "+exe+"\n    It does not say its version",
			"1 issue(s) found")
	}
}

// TestCommand_DoctorOneAccountIsEnough checks that a computer with the program of one account
// is in order, whichever account that is.
func TestCommand_DoctorOneAccountIsEnough(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	out := doctorReport(t, "OPENAI_API_KEY=sk-openai-test\nWALLFACER_HOST_CODEX_BINARY="+git+"\n")
	wantInReport(t, out, "[ ] Claude cannot be used yet", "[ok] OpenAI, with Codex", "All checks passed. Ready to run.")
}

func TestCommand_DoctorWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	wantInReport(t, doctorReport(t, "ANTHROPIC_API_KEY=sk-ant-test1234\n"),
		"[!] Git not found", "[!] Claude cannot be used yet: claude was not found in PATH", "One account is enough", "2 issue(s) found")
}

func TestCommand_DoctorUnreadableEnvFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ENV_FILE", dir) // a directory, which no read succeeds on
	out := captureStdout(func() { RunDoctor(dir, nil) })
	wantInReport(t, out, "[!] Cannot read env configuration", "Model for work: ")
	if strings.Contains(out, "No env file yet") {
		t.Errorf("an unreadable env file is reported as absent:\n%s", out)
	}
}
