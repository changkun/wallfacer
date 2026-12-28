// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// settle waits until the runner has no work in the background.
func settle(t *testing.T, r runner.Interface) {
	t.Helper()
	for deadline := time.Now().Add(testwait.Limit); len(r.PendingGoroutines()) > 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("still running: %v", r.PendingGoroutines())
		}
	}
}
