// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
)

// folders is a workspace that keeps these folders.
func folders(list ...string) func() []string {
	return func() []string { return list }
}

func TestRuntimeStartStop(t *testing.T) {
	p := New(Config{})

	p.Start()
	if !p.IsRunning() {
		t.Error("IsRunning() = false after Start")
	}

	p.Stop()
	if p.IsRunning() {
		t.Error("IsRunning() = true after Stop")
	}
}

func TestBuildSpec(t *testing.T) {
	// Create a temp workspace with a specs/ subdirectory.
	tmpDir := t.TempDir()
	specsDir := filepath.Join(tmpDir, "specs")
	if err := os.Mkdir(specsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	p := New(Config{
		Folders:     folders(tmpDir),
		EnvFile:     "/tmp/test.env",
		Fingerprint: "abc123",
	})

	spec := p.buildSpec("wallfacer-agent-test", harness.Claude, harness.Request{})

	// Basic fields.
	if spec.Name != "wallfacer-agent-test" {
		t.Errorf("Name = %q, want %q", spec.Name, "wallfacer-agent-test")
	}
	if spec.Harness != harness.Claude {
		t.Errorf("Harness = %q, want %q", spec.Harness, harness.Claude)
	}
	if spec.EnvFile != "/tmp/test.env" {
		t.Errorf("EnvFile = %q, want %q", spec.EnvFile, "/tmp/test.env")
	}

	// Check labels for backend worker routing.
	if spec.Labels["wallfacer.task.id"] != agentSessionTaskID {
		t.Errorf("task.id label = %q, want %q", spec.Labels["wallfacer.task.id"], agentSessionTaskID)
	}
	if spec.Labels["wallfacer.task.activity"] != "agent-session" {
		t.Errorf("task.activity label = %q, want %q", spec.Labels["wallfacer.task.activity"], "agent-session")
	}

	// Working directory is the host workspace path, not a container path.
	if spec.Cwd != tmpDir {
		t.Errorf("Cwd = %q, want host path %q", spec.Cwd, tmpDir)
	}
}

func TestTruncFingerprint(t *testing.T) {
	if got := truncFingerprint("abcdef123456789"); got != "abcdef123456" {
		t.Errorf("truncFingerprint long = %q, want %q", got, "abcdef123456")
	}
	if got := truncFingerprint("short"); got != "short" {
		t.Errorf("truncFingerprint short = %q, want %q", got, "short")
	}
}

// --- buildSpec workspace selection ---

// An agent that is started after the folders of the workspace have changed runs in
// the first of the new ones.
func TestBuildSpec_FollowsTheFoldersOfTheWorkspace(t *testing.T) {
	now := []string{"/before"}
	p := New(Config{Folders: func() []string { return now }, Fingerprint: "fp"})
	now = []string{"/after", "/before"}
	if got := p.buildSpec("test", harness.Claude, harness.Request{}).Cwd; got != "/after" {
		t.Errorf("Cwd = %q, want /after", got)
	}
}

func TestBuildSpec_EmptyWorkspace(t *testing.T) {
	p := New(Config{
		Folders:     folders("", "  "),
		Fingerprint: "fp",
	})

	spec := p.buildSpec("test", harness.Claude, harness.Request{})
	// Empty workspaces should be skipped, so Cwd should be empty.
	if spec.Cwd != "" {
		t.Errorf("Cwd = %q, want empty for all-blank workspaces", spec.Cwd)
	}
}

func TestNew_WithoutAWorkspace(t *testing.T) {
	p := New(Config{ConfigDir: t.TempDir()})
	if p.Sessions() != nil || p.SessionsError() != nil {
		t.Errorf("chats %v, error %v, want neither", p.Sessions(), p.SessionsError())
	}
}

func TestNew_ChatsThatCannotBeOpened(t *testing.T) {
	configDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDir, sessionsDirName), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p := New(Config{ConfigDir: configDir, Fingerprint: "first"})
	if p.Sessions() != nil || p.SessionsError() == nil {
		t.Errorf("chats %v, error %v, want no chats and the reason", p.Sessions(), p.SessionsError())
	}
}
