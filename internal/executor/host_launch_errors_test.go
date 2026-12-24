// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
)

// TestEdge_LaunchFailureLeavesNothingBehind launches every subprocess harness
// with no binary, and with a binary that is gone by the time it starts. Each
// launch reports the cause, frees its slot of a budget of one, is not listed
// as running, and leaves no temp folder.
func TestEdge_LaunchFailureLeavesNothingBehind(t *testing.T) {
	tmp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	b, err := NewHostBackend(HostBackendConfig{AgentNice: -1, MaxAgents: 1})
	if err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "gone")
	for id, unresolved := range map[harness.ID]string{
		harness.Claude:   "claude binary not resolved",
		harness.Codex:    "codex binary not resolved",
		harness.Cursor:   "cursor-agent binary not resolved",
		harness.OpenCode: "opencode binary not resolved",
		harness.Pi:       "pi binary not resolved",
	} {
		for path, want := range map[string]string{"": unresolved, gone: "start host agent"} {
			b.SetBinaryForTest(id, path)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			h, err := b.Launch(ctx, ContainerSpec{
				Name:    "wallfacer-edge-" + string(id),
				Env:     map[string]string{"WALLFACER_AGENT": string(id)},
				Cmd:     []string{"-p", "hello"},
				WorkDir: t.TempDir(),
			})
			cancel()
			if h != nil || err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s with binary %q: Launch = %v, %v, want an error with %q", id, path, h, err, want)
			}
		}
	}
	if infos, err := b.List(context.Background()); err != nil || len(infos) != 0 {
		t.Errorf("List = %v, %v, want nothing running", infos, err)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("left in the temp folder: %v", left)
	}
}
