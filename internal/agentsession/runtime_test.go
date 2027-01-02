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

// The agent of a chat works in the first folder of the workspace, as it is when it is asked.
func TestWhereAChatIsAnswered(t *testing.T) {
	first := t.TempDir()
	p := New(Config{Folders: folders(" ", first, t.TempDir()), Fingerprint: "abcdef123456789"})
	run := p.runOf(harness.Claude, harness.Request{Prompt: "hello"})
	if run.Harness != harness.Claude || run.Prompt != "hello" || run.Cwd != first || run.Name != "wallfacer-agent-abcdef123456" || run.Task != agentSessionTaskID {
		t.Errorf("the agent is asked for %+v", run)
	}
	for _, c := range []Config{{}, {Folders: folders("", "  ")}} {
		if run := New(c).runOf(harness.Claude, harness.Request{}); run.Cwd != "" {
			t.Errorf("without a folder the agent works in %q", run.Cwd)
		}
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

// An agent that is started after the folders of the workspace have changed runs in
// the first of the new ones.
func TestAChatFollowsTheFoldersOfTheWorkspace(t *testing.T) {
	now := []string{"/before"}
	p := New(Config{Folders: func() []string { return now }, Fingerprint: "fp"})
	now = []string{"/after", "/before"}
	if got := p.runOf(harness.Claude, harness.Request{}).Cwd; got != "/after" {
		t.Errorf("Cwd = %q, want /after", got)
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
