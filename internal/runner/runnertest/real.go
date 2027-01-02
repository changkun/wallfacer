// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runnertest

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// Real returns a runner as the program has it, with the store of its tasks and a settings file
// that is empty. All its files are in folders of the test, and none of its programs can run.
func Real(t testing.TB) (*store.Store, *runner.Runner) {
	t.Helper()
	settings := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(settings, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// The folders are removed after what the store and the runner still do has ended.
	tasks, worktrees := t.TempDir(), t.TempDir()
	s, err := storetest.NewFileStore(t, tasks)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.WaitCompaction)
	r := runner.NewRunner(s, runner.RunnerConfig{
		Code:         computer.With(executor.NewHostBackend(executor.HostBackendConfig{EnvFile: settings, Binaries: Programs()}), worktrees, ""),
		WorktreesDir: worktrees, EnvFile: settings, Binaries: Programs(),
	})
	t.Cleanup(r.Shutdown)
	return s, r
}
