// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
)

func TestRuntimeNew(t *testing.T) {
	cfg := Config{
		Workspaces:  []string{"/home/user/repo"},
		EnvFile:     "/home/user/.env",
		Fingerprint: "abc123def456",
	}
	p := New(cfg)
	if len(p.workspaces) != 1 || p.workspaces[0] != "/home/user/repo" {
		t.Errorf("workspaces = %v, want [/home/user/repo]", p.workspaces)
	}
	if p.fingerprint != cfg.Fingerprint {
		t.Errorf("fingerprint = %q, want %q", p.fingerprint, cfg.Fingerprint)
	}
}

func TestRuntimeIsRunningWhenNotStarted(t *testing.T) {
	p := New(Config{})
	if p.IsRunning() {
		t.Error("IsRunning() = true, want false for a new runtime")
	}
}

func TestRuntimeStartStop(t *testing.T) {
	p := New(Config{})

	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !p.IsRunning() {
		t.Error("IsRunning() = false after Start")
	}

	p.Stop()
	if p.IsRunning() {
		t.Error("IsRunning() = true after Stop")
	}
}

func TestRuntimeUpdateWorkspaces(t *testing.T) {
	p := New(Config{
		Workspaces:  []string{"/old/path"},
		Fingerprint: "old",
	})

	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	p.UpdateWorkspaces([]string{"/new/path"}, "new")
	if len(p.workspaces) != 1 || p.workspaces[0] != "/new/path" {
		t.Errorf("workspaces after update = %v, want [/new/path]", p.workspaces)
	}
	if p.fingerprint != "new" {
		t.Errorf("fingerprint after update = %q, want %q", p.fingerprint, "new")
	}
	if p.IsRunning() {
		t.Error("IsRunning() should be false after UpdateWorkspaces (calls Stop)")
	}
}

// TestBuildContainerSpec_HostBackend verifies that when the runtime is
// configured with the sandbox HostBackend, its WorkDir is a real host
// path rather than the container-only /workspace/<basename>. Without
// this, runtime execs fail with "host backend: WorkDir is a container
// path; runner must translate to a host path" as the HostBackend
// actively rejects container paths to prevent silent CWD drift.
func TestBuildContainerSpec_HostBackend(t *testing.T) {
	tmpDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmpDir, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Create a stub claude binary so NewHostBackend succeeds.
	bin := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	hb, err := executor.NewHostBackend(executor.HostBackendConfig{ClaudeBinary: bin, CodexBinary: bin})
	if err != nil {
		t.Fatalf("NewHostBackend: %v", err)
	}

	p := New(Config{
		Backend:    hb,
		Workspaces: []string{tmpDir},
	})
	spec := p.buildSpec("wallfacer-agent-test", harness.Claude)

	if spec.WorkDir != tmpDir {
		t.Errorf("host mode WorkDir = %q, want host path %q", spec.WorkDir, tmpDir)
	}
	if strings.HasPrefix(spec.WorkDir, "/workspace") {
		t.Errorf("host mode WorkDir must not be a container path, got %q", spec.WorkDir)
	}
}

func TestBuildContainerSpec(t *testing.T) {
	// Create a temp workspace with a specs/ subdirectory.
	tmpDir := t.TempDir()
	specsDir := filepath.Join(tmpDir, "specs")
	if err := os.Mkdir(specsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	p := New(Config{
		Workspaces:  []string{tmpDir},
		EnvFile:     "/tmp/test.env",
		Fingerprint: "abc123",
	})

	spec := p.buildSpec("wallfacer-agent-test", harness.Claude)

	// Basic fields.
	if spec.Name != "wallfacer-agent-test" {
		t.Errorf("Name = %q, want %q", spec.Name, "wallfacer-agent-test")
	}
	// The host backend dispatches to the right CLI based on WALLFACER_AGENT.
	// Without it, host-backend runtime execs error out with "WALLFACER_AGENT
	// is missing or unknown". Regression test for a bug where the runtime spec
	// didn't thread the agent through.
	if got := spec.Env["WALLFACER_AGENT"]; got != string(harness.Claude) {
		t.Errorf("spec.Env[WALLFACER_AGENT] = %q, want %q", got, harness.Claude)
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
	if spec.WorkDir != tmpDir {
		t.Errorf("WorkDir = %q, want host path %q", spec.WorkDir, tmpDir)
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

// --- buildSpec workspace selection, empty workspace, no env file ---

// TestBuildContainerSpec_MultiWorkspaceUsesFirst documents that the host
// runtime runs in the first configured workspace; subsequent workspaces are
// reachable as siblings but do not change the process CWD.
func TestBuildContainerSpec_MultiWorkspaceUsesFirst(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	p := New(Config{
		Workspaces:  []string{first, second},
		Fingerprint: "multi",
	})

	spec := p.buildSpec("wallfacer-agent-multi", harness.Claude)
	if spec.WorkDir != first {
		t.Errorf("WorkDir = %q, want first workspace %q", spec.WorkDir, first)
	}
}

func TestBuildContainerSpec_EmptyWorkspace(t *testing.T) {
	p := New(Config{
		Workspaces:  []string{"", "  "},
		Fingerprint: "fp",
	})

	spec := p.buildSpec("test", harness.Claude)
	// Empty workspaces should be skipped, so WorkDir should be empty.
	if spec.WorkDir != "" {
		t.Errorf("WorkDir = %q, want empty for all-blank workspaces", spec.WorkDir)
	}
}

func TestBuildContainerSpec_NoEnvFile(t *testing.T) {
	p := New(Config{
		Workspaces:  []string{t.TempDir()},
		Fingerprint: "fp",
	})

	spec := p.buildSpec("test", harness.Claude)
	if spec.EnvFile != "" {
		t.Errorf("EnvFile = %q, want empty when not configured", spec.EnvFile)
	}
}
