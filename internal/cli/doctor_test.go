// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunDoctor_AllGood verifies the happy path: valid config dir, env file,
// and credential produce only [ok] lines and no issue warnings.
func TestRunDoctor_AllGood(t *testing.T) {
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envFile, []byte("ANTHROPIC_API_KEY=sk-ant-test1234\n"), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out := captureStdout(func() {
		RunDoctor(configDir, nil)
	})

	if !strings.Contains(out, "[ok] Config directory") {
		t.Errorf("expected config dir ok, got:\n%s", out)
	}
	if !strings.Contains(out, "[ok] Env file") {
		t.Errorf("expected env file ok, got:\n%s", out)
	}
	wantInReport(t, out, "ANTHROPIC_API_KEY = sk-a")
}

// TestRunDoctor_MissingConfigDir verifies that nothing is wrong before the
// first start, which makes the config directory and the env file.
func TestRunDoctor_MissingConfigDir(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "nonexistent")

	out := captureStdout(func() {
		RunDoctor(configDir, nil)
	})

	wantInReport(t, out, "[ ] No config directory yet", "[ ] No env file yet")
}

// TestRunDoctor_Settings checks which settings of an account are named: those that there are,
// with the secrets masked.
func TestRunDoctor_Settings(t *testing.T) {
	for name, tc := range map[string]struct {
		env          string
		want, absent []string
	}{
		"none":                  {"# empty\n", []string{"Model for work:          that of the first account that is ready"}, []string{"_API_KEY", "_TOKEN"}},
		"an example, no secret": {"CLAUDE_CODE_OAUTH_TOKEN=your-oauth-token-here\n", nil, []string{"_TOKEN"}},
		"a token":               {"CLAUDE_CODE_OAUTH_TOKEN=real-oauth-token-value\n", []string{"CLAUDE_CODE_OAUTH_TOKEN = real"}, []string{"real-oauth-token-value"}},
		"all accounts": {
			"ANTHROPIC_API_KEY=sk-ant-test\nOPENAI_API_KEY=sk-openai-test\nOPENAI_BASE_URL=https://llm.example.com\nCURSOR_API_KEY=key-cursor-test\nWALLFACER_MODEL=openai/gpt-5\nWALLFACER_TEST_MODEL=opus\nWALLFACER_SMALL_MODEL=haiku\n",
			[]string{"ANTHROPIC_API_KEY = ", "OPENAI_API_KEY = ", "OPENAI_BASE_URL = https://llm.example.com", "CURSOR_API_KEY = ", "work:          openai/gpt-5", "tests:         opus", "things:  haiku"},
			[]string{"sk-ant-test", "sk-openai-test", "key-cursor-test"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			out := doctorReport(t, tc.env)
			wantInReport(t, out, tc.want...)
			for _, absent := range tc.absent {
				if strings.Contains(out, absent) {
					t.Errorf("report names %q:\n%s", absent, out)
				}
			}
		})
	}
}

// TestRunDoctor_ConfigDirIsFile verifies that doctor warns when the config
// path exists but is a regular file instead of a directory.
func TestRunDoctor_ConfigDirIsFile(t *testing.T) {
	tmp := t.TempDir()
	configPath := filepath.Join(tmp, "config")
	if err := os.WriteFile(configPath, []byte("not a dir"), 0600); err != nil {
		t.Fatalf("write: %v", err)
	}
	envFile := filepath.Join(tmp, ".env")
	if err := os.WriteFile(envFile, []byte("ANTHROPIC_API_KEY=sk-ant-test\n"), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	t.Setenv("ENV_FILE", envFile)

	out := captureStdout(func() {
		RunDoctor(configPath, nil)
	})

	if !strings.Contains(out, "is not a directory") {
		t.Errorf("expected 'is not a directory' warning, got:\n%s", out)
	}
}

// TestRunDoctor_MalformedEnvLine verifies that doctor ignores env file lines
// without an = separator.
func TestRunDoctor_MalformedEnvLine(t *testing.T) {
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	content := "ANTHROPIC_API_KEY=sk-ant-test\nmalformed-line-no-equals\n"
	if err := os.WriteFile(envFile, []byte(content), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out := captureStdout(func() {
		RunDoctor(configDir, nil)
	})

	wantInReport(t, out, "ANTHROPIC_API_KEY = sk-a")
}

// TestRunDoctor_GitCheck verifies that doctor detects git on the system PATH
// (expected to be present in CI and development environments).
func TestRunDoctor_GitCheck(t *testing.T) {
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envFile, []byte("ANTHROPIC_API_KEY=sk-ant-test\n"), 0600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out := captureStdout(func() {
		RunDoctor(configDir, nil)
	})

	// Git should be found in CI and dev environments.
	if !strings.Contains(out, "[ok] git version") {
		t.Errorf("expected git ok, got:\n%s", out)
	}
}
