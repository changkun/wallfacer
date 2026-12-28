// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// buildMinimalTaskJSON creates a minimal valid task JSON for migration testing.
// Override keys are merged into the base object (id + prompt); callers can
// selectively set fields like "status", "depends_on", "sandbox", etc.
func buildMinimalTaskJSON(t *testing.T, overrides map[string]any) []byte {
	t.Helper()
	base := map[string]any{
		"id":     uuid.New().String(),
		"prompt": "test prompt",
	}
	maps.Copy(base, overrides)
	data, err := json.Marshal(base, jsonopt.Write)
	if err != nil {
		t.Fatalf("marshal task JSON: %v", err)
	}
	return data
}

func TestMigrateTaskJSON_SandboxNormalized(t *testing.T) {
	raw := buildMinimalTaskJSON(t, map[string]any{
		"sandbox": "CLAUDE",
	})

	task, changed, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when sandbox needed normalization")
	}
	if task.Sandbox != harness.Claude {
		t.Errorf("Sandbox = %q, want %q", task.Sandbox, harness.Claude)
	}
}

func TestMigrateTaskJSON_AutoRetryBudgetBackfilled(t *testing.T) {
	// Task with no auto_retry_budget should get defaults.
	raw := buildMinimalTaskJSON(t, nil)

	task, changed, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when auto_retry_budget was nil")
	}
	if task.AutoRetryBudget == nil {
		t.Fatal("expected non-nil AutoRetryBudget after migration")
	}
	if task.AutoRetryBudget[FailureCategoryContainerCrash] != 2 {
		t.Errorf("ContainerCrash budget = %d, want 2", task.AutoRetryBudget[FailureCategoryContainerCrash])
	}
	if task.AutoRetryBudget[FailureCategorySyncError] != 2 {
		t.Errorf("SyncError budget = %d, want 2", task.AutoRetryBudget[FailureCategorySyncError])
	}
	if task.AutoRetryBudget[FailureCategoryWorktree] != 1 {
		t.Errorf("Worktree budget = %d, want 1", task.AutoRetryBudget[FailureCategoryWorktree])
	}
}

// TestMigrateTaskJSON_LegacyLineageFoldedIntoTrace covers the schema-3 rename:
// a task.json written when the agent graph was called "lineage" must still
// surface its graph, now under Trace, and must not carry the old key forward.
func TestMigrateTaskJSON_LegacyLineageFoldedIntoTrace(t *testing.T) {
	const graph = `{"Nodes":[{"ID":"run/lead","Name":"lead"}],"Edges":[]}`
	raw := buildMinimalTaskJSON(t, map[string]any{"lineage": graph, "schema_version": 2})

	task, changed, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when the legacy lineage key was folded")
	}
	if task.Trace == nil {
		t.Fatal("Trace is nil; the legacy lineage graph was dropped")
	}
	if *task.Trace != graph {
		t.Errorf("Trace = %q, want %q", *task.Trace, graph)
	}
	if task.Lineage != nil {
		t.Errorf("Lineage = %q, want nil so the old key never round-trips to disk", *task.Lineage)
	}

	// The migrated task must serialize under the new key only.
	out, err := json.Marshal(task, jsonopt.Write)
	if err != nil {
		t.Fatalf("marshal migrated task: %v", err)
	}
	var keys map[string]jsontext.Value
	if err := json.Unmarshal(out, &keys, jsonopt.Read); err != nil {
		t.Fatalf("unmarshal migrated task: %v", err)
	}
	if _, stale := keys["lineage"]; stale {
		t.Error("migrated task.json still writes a lineage key")
	}
	if _, ok := keys["trace"]; !ok {
		t.Error("migrated task.json does not write a trace key")
	}
}

// TestMigrateTaskJSON_TraceWinsOverLegacyLineage pins the precedence when a
// file somehow carries both keys: the current one is authoritative.
func TestMigrateTaskJSON_TraceWinsOverLegacyLineage(t *testing.T) {
	const current = `{"Nodes":[{"ID":"run/lead"}],"Edges":[]}`
	raw := buildMinimalTaskJSON(t, map[string]any{
		"lineage": `{"Nodes":[],"Edges":[]}`,
		"trace":   current,
	})

	task, _, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if task.Trace == nil || *task.Trace != current {
		t.Errorf("Trace = %v, want the value from the trace key", task.Trace)
	}
	if task.Lineage != nil {
		t.Error("Lineage should be cleared even when Trace already had a value")
	}
}

func TestMigrateTaskJSON_InvalidJSON(t *testing.T) {
	_, _, err := migrateTaskJSON([]byte("{bad json"), time.Now())
	if err == nil {
		t.Error("expected error for invalid JSON, got nil")
	}
}

// --- canonicalizeDependsOn tests ---

func TestCanonicalizeDependsOn_Sorted(t *testing.T) {
	ids := []string{uuid.New().String(), uuid.New().String(), uuid.New().String()}
	result := canonicalizeDependsOn(ids)
	for i := 1; i < len(result); i++ {
		if result[i-1] > result[i] {
			t.Errorf("result not sorted at index %d: %v", i, result)
		}
	}
}

// TestMigrateTaskJSON_NamesTheOutcomeOfAReview reads a review that was stored as
// a number of attacks only.
func TestMigrateTaskJSON_NamesTheOutcomeOfAReview(t *testing.T) {
	for field, want := range map[string]ReviewOutcome{
		`,"review_unresolved":0`: ReviewClean,
		`,"review_unresolved":2`: ReviewAttacks,
		``:                       "",
		`,"review_outcome":"unfinished","review_reason":"why"`: ReviewUnfinished,
	} {
		task, _, err := migrateTaskJSON([]byte(`{"id":"`+uuid.NewString()+`","status":"waiting"`+field+`}`), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if task.ReviewOutcome != want {
			t.Errorf("outcome with %q = %q, want %q", field, task.ReviewOutcome, want)
		}
	}
}

// A task of the old format keeps the model it was pinned to, also once its file
// is written again.
func TestMigrateTaskJSON_ModelToModelOverride(t *testing.T) {
	const model = "claude-opus-4-5"
	raw := `{"id":"` + uuid.New().String() + `","model":"` + model + `","prompt":"test","status":"backlog","timeout":60}`
	task, changed, err := migrateTaskJSON([]byte(raw), time.Now())
	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v; want a changed task", changed, err)
	}
	if task.Model != "" {
		t.Errorf("Model = %q, want it empty", task.Model)
	}
	if got := task.EffectiveModel(); got != model {
		t.Errorf("model of the task = %q, want %q", got, model)
	}

	written, err := json.Marshal(&task, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := migrateTaskJSON(written, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := again.EffectiveModel(); got != model {
		t.Errorf("model after a second load = %q, want %q", got, model)
	}
}
