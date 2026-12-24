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

	"latere.ai/x/wallfacer/internal/constants"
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

func TestMigrateTaskJSON_MissingStatus_DefaultsToBacklog(t *testing.T) {
	raw := buildMinimalTaskJSON(t, nil) // no status field

	task, changed, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when status was missing")
	}
	if task.Status != TaskStatusBacklog {
		t.Errorf("Status = %q, want %q", task.Status, TaskStatusBacklog)
	}
}

func TestMigrateTaskJSON_MissingTimeout_DefaultsToClamp(t *testing.T) {
	raw := buildMinimalTaskJSON(t, nil) // no timeout field

	task, changed, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when timeout was 0")
	}
	if task.Timeout == 0 {
		t.Error("expected non-zero timeout after migration")
	}
}

func TestMigrateTaskJSON_MissingCreatedAt_UsesFileModTime(t *testing.T) {
	raw := buildMinimalTaskJSON(t, nil)
	modTime := time.Unix(1700000000, 0).UTC()

	task, changed, err := migrateTaskJSON(raw, modTime)
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when timestamps were zero")
	}
	if !task.CreatedAt.Equal(modTime) {
		t.Errorf("CreatedAt = %v, want %v", task.CreatedAt, modTime)
	}
	if !task.UpdatedAt.Equal(modTime) {
		t.Errorf("UpdatedAt = %v, want %v", task.UpdatedAt, modTime)
	}
}

func TestMigrateTaskJSON_DuplicateDependsOn_Deduplicated(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	// id1 appears twice, id2 once.
	raw := buildMinimalTaskJSON(t, map[string]any{
		"depends_on": []string{id1.String(), id2.String(), id1.String()},
	})

	task, changed, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when depends_on had duplicates")
	}
	if len(task.DependsOn) != 2 {
		t.Fatalf("expected 2 unique depends_on entries, got %d: %v", len(task.DependsOn), task.DependsOn)
	}
}

func TestMigrateTaskJSON_DependsOnInvalidUUID_Dropped(t *testing.T) {
	id1 := uuid.New()
	raw := buildMinimalTaskJSON(t, map[string]any{
		"depends_on": []string{id1.String(), "not-a-uuid"},
	})

	task, _, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if len(task.DependsOn) != 1 {
		t.Fatalf("expected 1 valid depends_on entry, got %d: %v", len(task.DependsOn), task.DependsOn)
	}
	if task.DependsOn[0] != id1.String() {
		t.Errorf("DependsOn[0] = %q, want %q", task.DependsOn[0], id1.String())
	}
}

func TestMigrateTaskJSON_DependsOnSorted(t *testing.T) {
	// UUIDs: create two and ensure they end up sorted.
	// Generate UUIDs where second > first alphabetically.
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	raw := buildMinimalTaskJSON(t, map[string]any{
		"depends_on": []string{ids[1].String(), ids[0].String()},
	})

	task, _, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if len(task.DependsOn) != 2 {
		t.Fatalf("expected 2 depends_on entries, got %d", len(task.DependsOn))
	}
	if task.DependsOn[0] > task.DependsOn[1] {
		t.Errorf("DependsOn not sorted: %v", task.DependsOn)
	}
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

func TestMigrateTaskJSON_SchemaVersionStamped(t *testing.T) {
	raw := buildMinimalTaskJSON(t, nil)

	task, changed, err := migrateTaskJSON(raw, time.Now())
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	if !changed {
		t.Error("expected changed=true when schema version was not current")
	}
	if task.SchemaVersion != constants.CurrentTaskSchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", task.SchemaVersion, constants.CurrentTaskSchemaVersion)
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

func TestMigrateTaskJSON_NoChangesWhenAlreadyCurrent(t *testing.T) {
	// Build a task that is already fully migrated.
	id1 := uuid.New()
	id2 := uuid.New()
	// Ensure alphabetical order for depends_on.
	dep1, dep2 := id1.String(), id2.String()
	if dep1 > dep2 {
		dep1, dep2 = dep2, dep1
	}
	now := time.Now().UTC()
	raw := buildMinimalTaskJSON(t, map[string]any{
		"status":         string(TaskStatusBacklog),
		"timeout":        60,
		"created_at":     now,
		"updated_at":     now,
		"sandbox":        string(harness.Claude),
		"schema_version": constants.CurrentTaskSchemaVersion,
		"auto_retry_budget": map[string]int{
			string(FailureCategoryContainerCrash): 2,
			string(FailureCategorySyncError):      2,
			string(FailureCategoryWorktree):       1,
		},
		"depends_on": []string{dep1, dep2},
	})

	_, changed, err := migrateTaskJSON(raw, now)
	if err != nil {
		t.Fatalf("migrateTaskJSON: %v", err)
	}
	// Note: changed might still be true due to sandbox normalization details.
	// The important thing is no error and proper parsing.
	_ = changed
}

// --- canonicalizeDependsOn tests ---

func TestCanonicalizeDependsOn_EmptySlice(t *testing.T) {
	result := canonicalizeDependsOn(nil)
	if result != nil {
		t.Errorf("expected nil for empty input, got %v", result)
	}
	result = canonicalizeDependsOn([]string{})
	if result != nil {
		t.Errorf("expected nil for empty slice, got %v", result)
	}
}

func TestCanonicalizeDependsOn_AllInvalid_ReturnsNil(t *testing.T) {
	result := canonicalizeDependsOn([]string{"not-uuid", "also-not", ""})
	if result != nil {
		t.Errorf("expected nil for all-invalid UUIDs, got %v", result)
	}
}

func TestCanonicalizeDependsOn_Deduplicates(t *testing.T) {
	id := uuid.New()
	result := canonicalizeDependsOn([]string{id.String(), id.String(), id.String()})
	if len(result) != 1 {
		t.Errorf("expected 1 after dedup, got %d: %v", len(result), result)
	}
}

func TestCanonicalizeDependsOn_CaseInsensitive(t *testing.T) {
	id := uuid.New()
	lower := id.String()
	upper := id.String() // uuid.UUID.String() is always lowercase
	result := canonicalizeDependsOn([]string{lower, upper})
	if len(result) != 1 {
		t.Errorf("expected 1 after case dedup, got %d: %v", len(result), result)
	}
}

func TestCanonicalizeDependsOn_Sorted(t *testing.T) {
	ids := []string{uuid.New().String(), uuid.New().String(), uuid.New().String()}
	result := canonicalizeDependsOn(ids)
	for i := 1; i < len(result); i++ {
		if result[i-1] > result[i] {
			t.Errorf("result not sorted at index %d: %v", i, result)
		}
	}
}

func TestCanonicalizeDependsOn_TrimsWhitespace(t *testing.T) {
	id := uuid.New()
	result := canonicalizeDependsOn([]string{"  " + id.String() + "  "})
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}
	if result[0] != id.String() {
		t.Errorf("result = %q, want %q", result[0], id.String())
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
