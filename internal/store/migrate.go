// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json/v2"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// migrateTaskJSON deserializes raw JSON into a Task and applies any
// missing-value defaults, canonicalization, and schema-version stamping.
// It returns the migrated Task, whether any change was made (so the caller
// can persist the result and avoid redundant writes), and any parse error.
//
// Migration steps applied in order:
//  1. Migrate the deprecated Model field to ModelOverride (when Model is set
//     and ModelOverride is unset), then clear Model.
//  2. Default missing/zero values: Status → "backlog", missing
//     CreatedAt/UpdatedAt from file mod time.
//  3. Canonicalize DependsOn: trim whitespace, UUID-validate, deduplicate,
//     stable-sort.
//  4. Normalize Sandbox (trim) and SandboxByActivity via
//     normalizeSandboxByActivity.
//  5. Backfill AutoRetryBudget for tasks created before schema version 2.
//  6. Fold the deprecated Lineage field into Trace, renamed in schema
//     version 3.
//  7. Name the outcome of a review that was stored by its number of attacks.
//  8. Make what a failed test said a message, which it is since schema
//     version 4.
//  9. Give accepted work its landing, which it has since schema version 5. A
//     task that failed because its work could not land waits for its person.
//  10. Make a budget of the limits on time, cost and tokens, which it is since
//     schema version 6.
//  11. Stamp SchemaVersion = constants.CurrentTaskSchemaVersion.
func migrateTaskJSON(raw []byte, fileModTime time.Time) (Task, bool, error) {
	var task Task
	if err := json.Unmarshal(raw, &task, jsonopt.Read); err != nil {
		return Task{}, false, err
	}

	changed := false

	// Migrate deprecated Model field to ModelOverride.
	if task.Model != "" && task.ModelOverride == nil {
		model := task.Model // a copy: the field itself is emptied below
		task.ModelOverride = &model
		task.Model = ""
		changed = true
	}

	// (1) Default missing/zero values.
	if task.Status == "" {
		task.Status = TaskStatusBacklog
		changed = true
	}
	if task.CreatedAt.IsZero() {
		task.CreatedAt = fileModTime
		changed = true
	}
	if task.UpdatedAt.IsZero() {
		task.UpdatedAt = fileModTime
		changed = true
	}

	// (2) Canonicalize DependsOn.
	if len(task.DependsOn) > 0 {
		canon := canonicalizeDependsOn(task.DependsOn)
		if !slices.Equal(canon, task.DependsOn) {
			task.DependsOn = canon
			changed = true
		}
	}

	// (3) Normalize Sandbox and SandboxByActivity.
	if normalSandbox := harness.NormalizeID(string(task.Sandbox)); normalSandbox != task.Sandbox {
		task.Sandbox = normalSandbox
		changed = true
	}
	if normalSBA := normalizeSandboxByActivity(task.SandboxByActivity); !maps.Equal(normalSBA, task.SandboxByActivity) {
		task.SandboxByActivity = normalSBA
		changed = true
	}

	// (4) Backfill AutoRetryBudget for tasks created before schema version 2.
	// Only transient/infrastructure failures get a budget; agent_error and
	// timeout are not retried automatically because they are likely to recur.
	if task.AutoRetryBudget == nil {
		task.AutoRetryBudget = map[FailureCategory]int{
			FailureCategoryContainerCrash: 2,
			FailureCategorySyncError:      2,
			FailureCategoryWorktree:       1,
		}
		changed = true
	}

	// (5) Fold the pre-schema-3 Lineage field into Trace. A task written
	// before the rename carries the graph under the old key; a task written
	// after carries it under the new one. Trace wins if somehow both are set,
	// and the deprecated field is always cleared so it never round-trips back
	// to disk.
	if task.Lineage != nil {
		if task.Trace == nil {
			task.Trace = task.Lineage
		}
		task.Lineage = nil
		changed = true
	}

	// (6) A review stored before it had an outcome is known by its number of
	// attacks.
	if task.ReviewOutcome == "" && task.ReviewUnresolved != nil {
		task.ReviewOutcome = reviewOutcomeOf(*task.ReviewUnresolved)
		changed = true
	}

	// (7) What a failed test said waited in a field of its own.
	if task.PendingTestFeedback != "" {
		task.put(Message{
			ID: uuid.New(), From: Sender{Kind: FromWallfacer}, About: AboutTest,
			Text: task.PendingTestFeedback, Sent: task.UpdatedAt,
		})
		task.PendingTestFeedback = ""
		changed = true
	}

	// (8) Accepted work had no place in a line, and failed when it did not land.
	switch {
	case task.Status == TaskStatusCommitting && task.Landing == nil:
		task.Landing = &Landing{AcceptedAt: task.UpdatedAt}
		changed = true
	case task.Status == TaskStatusFailed && task.FailureCategory == FailureCategoryCommit && !task.Archived && len(task.WorktreePaths) > 0:
		task.Status, task.FailureCategory = TaskStatusWaiting, ""
		task.Landing = &Landing{AcceptedAt: task.UpdatedAt, Stop: &LandingStop{
			Problem: ProblemOther, Text: "The work could not land. The history of the task says why. Accept it again to try once more.",
		}}
		changed = true
	}

	// (9) What a task may use was a limit. The stamp below has the budget saved.
	if task.SchemaVersion < 6 {
		var err error
		if task.Budget, err = budgetOfLimits(raw); err != nil {
			return Task{}, false, err
		}
	}

	// (10) Guarantee SchemaVersion is current.
	if task.SchemaVersion != constants.CurrentTaskSchemaVersion {
		task.SchemaVersion = constants.CurrentTaskSchemaVersion
		changed = true
	}

	return task, changed, nil
}

// canonicalizeDependsOn trims whitespace from each element, validates UUID
// format (dropping non-UUID values), deduplicates using the 16-byte UUID value
// (so case and format variants are unified), and sorts the result in ascending
// order. Returns nil instead of an empty slice so json:"omitempty" keeps the
// field absent in JSON when there are no valid dependencies.
func canonicalizeDependsOn(deps []string) []string {
	seen := make(map[uuid.UUID]struct{}, len(deps))
	out := make([]string, 0, len(deps))
	for _, dep := range deps {
		id, err := uuid.Parse(strings.TrimSpace(dep))
		if err != nil {
			continue // drop non-UUID values
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id.String()) // canonical lowercase hyphenated form
	}
	slices.Sort(out)
	if len(out) == 0 {
		return nil
	}
	return out
}
