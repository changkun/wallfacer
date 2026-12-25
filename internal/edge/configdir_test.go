// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInitConfigDir_CreatesEnvTemplate verifies that initConfigDir creates the
// .env template on first call and leaves it untouched on subsequent calls.
func TestInitConfigDir_CreatesEnvTemplate(t *testing.T) {
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")

	if err := initConfigDir(configDir, envFile); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, "CLAUDE_CODE_OAUTH_TOKEN") {
		t.Fatalf("expected env template, got: %s", content)
	}
	if _, err := os.Stat(envFile); err != nil {
		t.Fatalf("expected env file exists: %v", err)
	}

	// Calling again should keep existing file intact.
	if err := initConfigDir(configDir, envFile); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(envFile); err != nil {
		t.Fatalf("expected env file after second call: %v", err)
	}
}
