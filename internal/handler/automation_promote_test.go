// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// newTestHandlerWithRegistry creates a Handler backed by a temp-dir store,
// a minimal runner, and a real metrics registry for counter assertions.
func newTestHandlerWithRegistry(t *testing.T) (*Board, *metrics.Registry) {
	t.Helper()
	storeDir := t.TempDir()
	s, err := storetest.NewFileStore(t, storeDir)
	if err != nil {
		t.Fatal(err)
	}
	r := runner.NewRunner(s, runner.RunnerConfig{WorktreesDir: t.TempDir()})
	t.Cleanup(s.WaitCompaction)
	t.Cleanup(r.Shutdown)

	reg := metrics.NewRegistry()
	// Pre-register the counter so it appears in exposition even before any
	// increments occur.
	reg.Counter(
		"wallfacer_autoimplement_actions_total",
		"Total number of autonomous actions taken by autoimplement watchers, by watcher and outcome.",
	)
	h := newHandler(t, s, r, t.TempDir(), nil, reg)
	return h, reg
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
	if _, err := h.store.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: "test task", Timeout: 30, Kind: store.TaskKindTask}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	h.tryAutoPromote(ctx)

	got := autoimplementCounterValue(t, reg, "auto_promoter", "promoted")
	if got != 1 {
		t.Errorf("expected promoted counter = 1, got %v", got)
	}
}

// promptRunner tells with which prompt a task is started.
type promptRunner struct {
	*runnertest.MockRunner
	tasks   *store.Store
	started chan string
}

func (r promptRunner) RunBackground(id uuid.UUID) {
	task, err := r.tasks.GetTask(context.Background(), id)
	if err != nil {
		panic(err)
	}
	r.started <- task.Prompt
}

// Automation finds the tasks to start without the lock that a person's changes
// take. What counts is how a task is when it starts.
func TestTryAutoPromote_LooksAgainUnderTheLock(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*store.Store, uuid.UUID) error
		want   []string
	}{
		"the prompt was edited": {func(s *store.Store, id uuid.UUID) error {
			prompt := "as edited"
			return s.EditTask(t.Context(), id, store.TaskEdit{Prompt: &prompt})
		}, []string{"as edited"}},
		"the task was cancelled": {func(s *store.Store, id uuid.UUID) error {
			return s.ForceUpdateTaskStatus(t.Context(), id, store.TaskStatusCancelled)
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s, err := storetest.NewFileStore(t, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			reg := metrics.NewRegistry()
			r := promptRunner{&runnertest.MockRunner{}, s, make(chan string, 2)}
			h := newHandler(t, s, r, t.TempDir(), nil, reg)
			h.SetAutoimplement(true)
			ready, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "as listed", Timeout: 15})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{
				Prompt: "waits for the other", Timeout: 15, DependsOn: []string{ready.ID.String()},
			}); err != nil {
				t.Fatal(err)
			}

			promoteMu.Lock()
			done := make(chan struct{})
			go func() { defer close(done); h.tryAutoPromote(t.Context()) }()
			// The second task is only passed over once the tasks were listed.
			waittest.For(t, testwait.Limit, func() bool {
				return autoimplementCounterValue(t, reg, "auto_promoter", "skipped_dependency") == 1
			})
			err = tc.change(s, ready.ID)
			promoteMu.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			testwait.Closed(t, done)

			close(r.started)
			var got []string
			for prompt := range r.started {
				got = append(got, prompt)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("started with %q, want %q", got, tc.want)
			}
			if h.breakers["auto-promote"].isOpen() {
				t.Error("a change by a person counts as a failure of automation")
			}
		})
	}
}
