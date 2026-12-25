// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// buildFakeAgentForTest compiles the sandbox package's fakeagent helper into
// a temp binary. Used to stand in for a real claude/codex install so the host
// backend's NewHostBackend resolves its binaries.
func buildFakeAgentForTest(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fakeagent")
	// Run the build from the sandbox package so the relative `testdata/...`
	// path resolves.
	cmd := exec.Command("go", "build", "-o", bin, "../executor/testdata/fakeagent/main.go")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fakeagent: %v\n%s", err, out)
	}
	return bin
}

func newStoreForTest(t *testing.T) *store.Store {
	t.Helper()
	dataDir := t.TempDir()
	s, err := storetest.NewFileStore(t, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// TestSandboxForTaskActivity_PassesCodexThrough verifies that codex routing is
// not coerced — the host backend supports codex natively, so explicit or
// env-routed codex choices pass through to the backend's codex launcher.
func TestSandboxForTaskActivity_PassesCodexThrough(t *testing.T) {
	s := newStoreForTest(t)
	r := NewRunner(s, RunnerConfig{})
	t.Cleanup(func() { r.Shutdown() })

	task := &store.Task{Sandbox: "codex"}
	got := r.sandboxForTaskActivity(task, activityImplementation)
	if string(got) != "codex" {
		t.Errorf("codex should pass through; got %q", got)
	}
}
