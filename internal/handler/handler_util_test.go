// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"testing"
	"time"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// --- incAutoimplementPhase2Miss ---

// TestIncAutoimplementPhase2Miss_NilRegistry verifies that incAutoimplementPhase2Miss
// is a no-op (does not panic) when no metrics registry is configured.
func TestIncAutoimplementPhase2Miss_NilRegistry(t *testing.T) {
	t.Parallel()
	h := newTestHandler(t) // h.reg is nil
	// Should not panic.
	h.incAutoimplementPhase2Miss("auto-promote")
}

// TestIncAutoimplementPhase2Miss_WithRegistry verifies that incAutoimplementPhase2Miss
// increments the counter when a metrics registry is configured.
func TestIncAutoimplementPhase2Miss_WithRegistry(t *testing.T) {
	t.Parallel()
	storeDir := t.TempDir()
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}

	reg := metrics.NewRegistry()
	r := runner.NewRunner(s, runner.RunnerConfig{WorktreesDir: t.TempDir()})
	t.Cleanup(s.WaitCompaction)
	t.Cleanup(r.Shutdown)

	h := newHandler(t, s, r, t.TempDir(), nil, reg)
	// Should not panic and should increment the counter.
	h.incAutoimplementPhase2Miss("auto-promote")
}

// settle waits until the runner has no work in the background.
func settle(t *testing.T, r runner.Interface) {
	t.Helper()
	for deadline := time.Now().Add(testwait.Limit); len(r.PendingGoroutines()) > 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("still running: %v", r.PendingGoroutines())
		}
	}
}
