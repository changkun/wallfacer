// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
)

// newTestHandlerWithRegistry returns a board with a store in a temporary folder, a
// minimal runner, and a real registry of metrics whose counters a test reads.
func newTestHandlerWithRegistry(t *testing.T) (*Board, *metrics.Registry) {
	t.Helper()
	s, r := runnertest.Real(t)
	reg := metrics.NewRegistry()
	// Pre-register the counter so it appears in exposition even before any
	// increments occur.
	reg.Counter(
		"wallfacer_autoimplement_actions_total",
		"Total number of autonomous actions taken by autoimplement watchers, by watcher and outcome.",
	)
	return newHandler(t, s, r, t.TempDir(), nil, reg), reg
}

// autoimplementCounterValue returns the current value of the
// wallfacer_autoimplement_actions_total counter for the given watcher/outcome pair
// by parsing the Prometheus text exposition from the registry.
func autoimplementCounterValue(t *testing.T, reg *metrics.Registry, watcher, outcome string) float64 {
	t.Helper()
	var sb strings.Builder
	reg.WritePrometheus(&sb)
	body := sb.String()

	// Prometheus text format labels are sorted alphabetically, so outcome comes
	// before watcher in the label set.
	target := fmt.Sprintf(`outcome="%s",watcher="%s"`, outcome, watcher)
	for line := range strings.SplitSeq(body, "\n") {
		if !strings.HasPrefix(line, "wallfacer_autoimplement_actions_total{") {
			continue
		}
		if !strings.Contains(line, target) {
			continue
		}
		// Line format: metric_name{labels} value
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		var v float64
		if _, err := fmt.Sscanf(parts[len(parts)-1], "%f", &v); err == nil {
			return v
		}
	}
	return 0
}

// TestTryAutoPromote_PromotedCounterIncrements verifies that successfully
// promoting a backlog task increments the
// wallfacer_autoimplement_actions_total{watcher="auto_promoter",outcome="promoted"}
// counter by exactly 1.
func TestTryAutoPromote_PromotedCounterIncrements(t *testing.T) {
	t.Parallel()
	h, reg := newTestHandlerWithRegistry(t)
	h.SetAutoimplement(true)
	ctx := context.Background()

	// Create a single backlog task.
	if _, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task", Kind: store.TaskKindTask}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	h.tryAutoPromote(ctx)

	got := autoimplementCounterValue(t, reg, "auto_promoter", "promoted")
	if got != 1 {
		t.Errorf("expected promoted counter = 1, got %v", got)
	}
}
