// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"os"
	"testing"
)

// TestMaxConcurrentTasks checks the limit of tasks that run at once: one, unless
// the env file names another number.
func TestMaxConcurrentTasks(t *testing.T) {
	t.Parallel()
	h, envPath := newTestHandlerWithEnv(t)
	if got := h.maxConcurrentTasks(); got != 1 {
		t.Errorf("limit without a setting = %d, want 1", got)
	}
	if err := os.WriteFile(envPath, []byte("WALLFACER_MAX_PARALLEL=3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.cachedMaxParallel.Invalidate()
	if got := h.maxConcurrentTasks(); got != 3 {
		t.Errorf("limit = %d, want the 3 of the setting", got)
	}
}
