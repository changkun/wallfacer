// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"errors"
	"testing"

	"latere.ai/x/pkg/statemachine"

	"latere.ai/x/wallfacer/internal/constants"
)

// allStatuses lists every defined TaskStatus for exhaustive negative-case coverage.
var allStatuses = []TaskStatus{
	TaskStatusBacklog,
	TaskStatusInProgress,
	TaskStatusCommitting,
	TaskStatusWaiting,
	TaskStatusDone,
	TaskStatusFailed,
	TaskStatusCancelled,
}

func TestTaskMachine_Validate(t *testing.T) {
	// valid transitions derived from allowedTransitions map.
	valid := []struct {
		from, to TaskStatus
	}{
		{TaskStatusBacklog, TaskStatusInProgress},
		{TaskStatusInProgress, TaskStatusWaiting},
		{TaskStatusInProgress, TaskStatusFailed},
		{TaskStatusInProgress, TaskStatusCancelled},
		{TaskStatusCommitting, TaskStatusDone},
		{TaskStatusCommitting, TaskStatusWaiting},
		{TaskStatusCommitting, TaskStatusInProgress},
		{TaskStatusInProgress, TaskStatusCommitting},
		{TaskStatusWaiting, TaskStatusInProgress},
		{TaskStatusWaiting, TaskStatusCommitting},
		{TaskStatusWaiting, TaskStatusCancelled},
		{TaskStatusFailed, TaskStatusInProgress},
		{TaskStatusFailed, TaskStatusBacklog},
		{TaskStatusFailed, TaskStatusCancelled},
		{TaskStatusDone, TaskStatusCancelled},
		{TaskStatusCancelled, TaskStatusBacklog},
	}

	for _, tc := range valid {
		if err := TaskMachine.Validate(tc.from, tc.to); err != nil {
			t.Errorf("TaskMachine.Validate(%s, %s): expected nil, got %v", tc.from, tc.to, err)
		}
	}

	// invalid: every status → itself, plus a sampling of known-bad edges.
	for _, s := range allStatuses {
		if err := TaskMachine.Validate(s, s); err == nil {
			t.Errorf("TaskMachine.Validate(%s, %s): expected error for self-transition, got nil", s, s)
		} else if !errors.Is(err, statemachine.ErrInvalidTransition) {
			t.Errorf("TaskMachine.Validate(%s, %s): error should wrap statemachine.ErrInvalidTransition, got %v", s, s, err)
		}
	}

	// spot-check specific illegal edges
	illegal := []struct {
		from, to TaskStatus
	}{
		{TaskStatusBacklog, TaskStatusDone},
		{TaskStatusBacklog, TaskStatusCancelled},
		{TaskStatusInProgress, TaskStatusDone},
		{TaskStatusWaiting, TaskStatusDone},
		{TaskStatusCommitting, TaskStatusBacklog},
		{TaskStatusCommitting, TaskStatusFailed}, // accepted work never fails
		{TaskStatusDone, TaskStatusBacklog},
		{TaskStatusCancelled, TaskStatusDone},
	}
	for _, tc := range illegal {
		if err := TaskMachine.Validate(tc.from, tc.to); err == nil {
			t.Errorf("TaskMachine.Validate(%s, %s): expected error, got nil", tc.from, tc.to)
		} else if !errors.Is(err, statemachine.ErrInvalidTransition) {
			t.Errorf("TaskMachine.Validate(%s, %s): error should wrap statemachine.ErrInvalidTransition, got %v", tc.from, tc.to, err)
		}
	}
}

func TestNewStateChangeData_WithExtra(t *testing.T) {
	extra := map[string]string{"reason": "manual", "note": "test"}
	data := NewStateChangeData(TaskStatusFailed, TaskStatusBacklog, TriggerAutoRetry, extra)
	if data["from"] != "failed" {
		t.Errorf("from = %q, want failed", data["from"])
	}
	if data["reason"] != "manual" {
		t.Errorf("reason = %q, want manual", data["reason"])
	}
	if data["note"] != "test" {
		t.Errorf("note = %q, want test", data["note"])
	}
}

func TestParseFailureCategory(t *testing.T) {
	for raw, want := range map[string]FailureCategory{"  timeout  ": FailureCategoryTimeout, "not_a_real_category": "", "": ""} {
		if got, ok := ParseFailureCategory(raw); ok != (want != "") || ok && got != want {
			t.Errorf("ParseFailureCategory(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestIsAutoRetryEligible(t *testing.T) {
	budget := func(n int) map[FailureCategory]int { return map[FailureCategory]int{FailureCategoryTimeout: n} }
	for name, tc := range map[string]struct {
		budget map[FailureCategory]int
		count  int
		want   bool
	}{
		"budget left":              {budget(2), 0, true},
		"budget is zero":           {budget(0), 0, false},
		"category has no budget":   {map[FailureCategory]int{}, 0, false},
		"no budget at all":         {nil, 0, false},
		"count has reached max":    {budget(5), constants.MaxAutoRetries, false},
		"count is higher than max": {budget(5), constants.MaxAutoRetries + 1, false},
	} {
		if got := IsAutoRetryEligible(Task{AutoRetryBudget: tc.budget, AutoRetryCount: tc.count}, FailureCategoryTimeout); got != tc.want {
			t.Errorf("%s: eligible = %v, want %v", name, got, tc.want)
		}
	}
}

func TestTaskLabel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ title, prompt, want string }{
		{"Greet", "Say hello", "Greet"},
		{"", "# Wire the **login**\n\nIt is not there yet.", "Wire the login"},
		{"", "Repair the build. It fails since Monday.", "Repair the build"},
		{"", "| a | b |", "| a | b |"},
		{"", "", ""},
	} {
		if got := (&Task{Title: tc.title, Prompt: tc.prompt}).Label(); got != tc.want {
			t.Errorf("a task %q with the prompt %q is called %q, want %q", tc.title, tc.prompt, got, tc.want)
		}
	}
}
