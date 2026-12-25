# Data & Storage

Wallfacer uses filesystem-first persistence with no external database. Every task is a directory containing JSON files, and the server maintains an in-memory mirror of all task state for fast reads. The `Store` delegates all persistence to a `StorageBackend` seam; the default `FilesystemBackend` writes via temp file + `os.Rename` for atomicity, and all in-memory state is guarded by a `sync.RWMutex`.

The store implementation lives in `internal/store/`.

## Directory Layout

Task data is scoped by workspace. Each workspace record in `~/.wallfacer/workspaces.json` carries a stable `DataKey` (a 16-hex-character storage handle, decoupled from the folder set), and the data root is `~/.wallfacer/data/<data-key>/`. Workspaces migrated from the legacy `workspace-groups.json` keep the SHA-256 path-set hash that already named their directory as their initial `DataKey`; workspaces created explicitly get a random key. Editing a workspace's folders does not change its `DataKey`, so task history stays attached. See [Workspaces & Configuration](workspaces-and-config.md).

Within the scoped data directory, each task gets its own UUID-named directory:

```
data/<data-key>/
├── <uuid-1>/
│   ├── task.json              # Core task state (Task struct)
│   ├── traces/                # Event sourcing audit trail
│   │   ├── 0001.json          # Individual trace events
│   │   ├── 0002.json
│   │   ├── ...
│   │   └── compact.ndjson     # Compacted events from completed sessions
│   ├── outputs/               # Per-turn agent output
│   │   ├── turn-0001.json     # Stdout (NDJSON from Claude Code -p mode)
│   │   ├── turn-0001.stderr.txt
│   │   ├── turn-0002.json
│   │   └── ...
│   ├── turn-usage.jsonl       # Per-turn token usage log (append-only)
│   ├── oversight.json         # Oversight summary (generated async)
│   ├── oversight-test.json    # Test-agent oversight summary
│   ├── summary.json           # Immutable completion snapshot (cost dashboard)
│   └── tombstone.json         # Soft-delete marker (only if deleted)
├── <uuid-2>/
│   └── ...
└── ...
```

## Task Data Model

The `Task` struct (`internal/store/models.go`) is the core domain model. All fields are serialized to `task.json`.

### Identity and Display

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `SchemaVersion` | `int` | `schema_version` | On-disk schema version (currently `2`) |
| `ID` | `uuid.UUID` | `id` | Unique task identifier |
| `Title` | `string` | `title` | Display title (auto-generated or user-set) |
| `Kind` | `TaskKind` | `kind` | Execution mode. `""` for a standard task, `"routine"` for routine cards. Old rows may hold `"planning"` or `"idea-agent"`, which are no longer written and play no role in flow resolution. |
| `FlowID` | `string` | `flow_id` | Flow slug the runner dispatches this task against. Resolution (`flow.Registry.ResolveForTask`) uses `FlowID` when it names a registered flow and falls back to `implement` otherwise (empty, or pinned to a since-removed slug like `brainstorm`). The only built-in slug is `implement`. See [Agent Graph](../guide/agent-graph.md). |
| `Tags` | `[]string` | `tags` | Labels for categorization (e.g. `"priority:1"`) |

### State and Lifecycle

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `Status` | `TaskStatus` | `status` | Current lifecycle state (see below) |
| `Archived` | `bool` | `archived` | Whether task is archived (done/cancelled only) |
| `Position` | `int` | `position` | Board column sort position |
| `CreatedAt` | `time.Time` | `created_at` | Task creation timestamp |
| `StartedAt` | `*time.Time` | `started_at` | First transition to `in_progress` |
| `UpdatedAt` | `time.Time` | `updated_at` | Last mutation timestamp |
| `ScheduledAt` | `*time.Time` | `scheduled_at` | Optional future time before auto-promotion |
| `DependsOn` | `[]string` | `depends_on` | UUIDs of tasks that must reach `done` first |

`TaskStatus` values: `backlog`, `in_progress`, `waiting`, `committing`, `done`, `failed`, `cancelled`.

### Prompt and Refinement

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `Prompt` | `string` | `prompt` | Current task prompt |
| `PromptHistory` | `[]string` | `prompt_history` | Previous prompts (pruned to last 20) |
| `RefineSessions` | `[]RefinementSession` | `refine_sessions` | Past refinement sessions (pruned to last 5) |
| `CurrentRefinement` | `*RefinementJob` | `current_refinement` | Active refinement job state |

### Execution

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `SessionID` | `*string` | `session_id` | Claude Code session identifier |
| `FreshStart` | `bool` | `fresh_start` | Start new session instead of resuming |
| `Result` | `*string` | `result` | Final agent output text |
| `StopReason` | `*string` | `stop_reason` | Why the agent stopped (`end_turn`, `max_tokens`, etc.) |
| `Turns` | `int` | `turns` | Number of agent turns completed |
| `Timeout` | `int` | `timeout` | Timeout in minutes (clamped to 1-1440, default 60) |
| `Sandbox` | `harness.ID` | `sandbox` | Workspace-level harness hint (e.g. `"claude"`, `"codex"`, `"cursor"`, `"opencode"`, `"pi"`, `"topos"`, or empty). Set on creation or via `PATCH /api/tasks/{id}`. The runner's resolver reads it below the agent's Harness pin. |
| `SandboxByActivity` | `map[SandboxActivity]harness.ID` | `sandbox_by_activity` | Harness for single activities of this task, used before the one of the task. An agent definition that names a harness wins over both. |
| `ModelOverride` | `*string` | `model_override` | Per-task model override; nil = global default |
| `Environment` | `*ExecutionEnvironment` | `environment` | Runtime environment snapshot for reproducibility |

### Budget and Retry

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `MaxCostUSD` | `float64` | `max_cost_usd` | Cost ceiling (0 = unlimited) |
| `MaxInputTokens` | `int` | `max_input_tokens` | Input token ceiling (0 = unlimited) |
| `FailureCategory` | `FailureCategory` | `failure_category` | Root cause of last failure |
| `AutoRetryBudget` | `map[FailureCategory]int` | `auto_retry_budget` | Per-category retry allowances |
| `AutoRetryCount` | `int` | `auto_retry_count` | Total auto-retries consumed (capped at 3) |
| `RetryHistory` | `[]RetryRecord` | `retry_history` | Past execution snapshots (pruned to last 10) |

### Usage

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `Usage` | `TaskUsage` | `usage` | Accumulated token/cost totals |
| `UsageBreakdown` | `map[SandboxActivity]TaskUsage` | `usage_breakdown` | Per-sub-agent usage attribution |
| `TruncatedTurns` | `[]int` | `truncated_turns` | Turns whose output was truncated by size budget |

### Ownership and Tenancy

Two principal fields scope a task to a user and an org in cloud deployments. Both are empty for anonymous tasks (local deployments, or requests without JWT claims in context). They are populated by the handler from the request principal; the store never resolves claims itself.

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `CreatedBy` | `string` | `created_by` | Principal ID (JWT `sub`) of the user who dispatched the task. Empty for anonymous tasks. |
| `OrgID` | `string` | `org_id` | Organization (JWT `org_id`) that owns the task in multi-tenant deployments. Empty for anonymous tasks and users with no current org. Cloud queries filter on this field via `TasksForPrincipal`; local queries ignore it. |

See [Tenant Filtering](#tenant-filtering) below for the visibility rules.

### Worktree Isolation

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `WorktreePaths` | `map[string]string` | `worktree_paths` | Host repo path to worktree path |
| `BranchName` | `string` | `branch_name` | Task branch (`task/<uuid8>`) |
| `CommitHashes` | `map[string]string` | `commit_hashes` | Post-merge commit hash per repo |
| `BaseCommitHashes` | `map[string]string` | `base_commit_hashes` | Default branch HEAD before merge |
| `SnapshotDiffs` | `map[string]string` | `snapshot_diffs` | Pre-computed diffs for non-git workspaces (repoPath → diff text) |
| `CommitMessage` | `string` | `commit_message` | Generated commit message from commit pipeline |
| `MountWorktrees` | `bool` | `mount_worktrees` | Legacy flag retained for back-compat; execution is host-process with the worktree as CWD |

### Test Verification

| Field | Type | JSON Key | Description |
|---|---|---|---|
| `IsTestRun` | `bool` | `is_test_run` | True while task is running as a test verifier |
| `LastTestResult` | `string` | `last_test_result` | `"pass"`, `"fail"`, `"unknown"` (the test gave no answer), or `""` (not tested) |
| `TestRunStartTurn` | `int` | `test_run_start_turn` | Turn boundary between implementation and test phases |
| `PendingTestFeedback` | `string` | `pending_test_feedback` | Failing test outcome awaiting auto-resume |
| `TestFailCount` | `int` | `test_fail_count` | Consecutive test failures (caps auto-resume) |
| `CustomPassPatterns` | `[]string` | `custom_pass_patterns` | User regex patterns that force "pass" verdict |
| `CustomFailPatterns` | `[]string` | `custom_fail_patterns` | User regex patterns that force "fail" verdict |

## Supporting Data Models

### TaskUsage

Tracks token consumption and cost across all turns:

```go
type TaskUsage struct {
    InputTokens          int     `json:"input_tokens"`
    OutputTokens         int     `json:"output_tokens"`
    CacheReadInputTokens int     `json:"cache_read_input_tokens"`
    CacheCreationTokens  int     `json:"cache_creation_input_tokens"`
    CostUSD              float64 `json:"cost_usd"`
}
```

Values are accumulated directly from per-invocation reports (not session-cumulative), so each host-process run's output is added to the running total.

### TurnUsageRecord

Per-turn token breakdown persisted to `turn-usage.jsonl` (one JSON object per line):

```go
type TurnUsageRecord struct {
    Turn                 int             `json:"turn"`
    Timestamp            time.Time       `json:"timestamp"`
    InputTokens          int             `json:"input_tokens"`
    OutputTokens         int             `json:"output_tokens"`
    CacheReadInputTokens int             `json:"cache_read_input_tokens"`
    CacheCreationTokens  int             `json:"cache_creation_tokens"`
    CostUSD              float64         `json:"cost_usd"`
    StopReason           string          `json:"stop_reason,omitempty"`
    Sandbox              harness.ID      `json:"sandbox,omitempty"`
    SubAgent             SandboxActivity `json:"sub_agent,omitempty"`
}
```

### TaskEvent

A single entry in a task's audit trail (event sourcing). The `Data` field is polymorphic JSON whose schema depends on `EventType`:

```go
type TaskEvent struct {
    ID        int64           `json:"id"`
    TaskID    uuid.UUID       `json:"task_id"`
    EventType EventType       `json:"event_type"`
    Data      json.RawMessage `json:"data"`
    CreatedAt time.Time       `json:"created_at"`
}
```

Event types:

| EventType | Data payload | Description |
|---|---|---|
| `state_change` | `{from, to, trigger, ...}` | Task status transition with trigger source |
| `output` | Output text | Agent turn output reference |
| `feedback` | Feedback text | User feedback submitted to waiting task |
| `error` | Error message | Error during execution |
| `system` | System message | Internal system events |
| `span_start` | `SpanData{Phase, Label}` | Start of a timed execution phase |
| `span_end` | `SpanData{Phase, Label}` | End of a timed execution phase |
| `prompt_round` | `PromptRoundData` | Agent-session prompt round applied to the task |
| `prompt_round_revert` | `PromptRoundRevertData` | Revert of a previously applied prompt round |

State change triggers: `user`, `auto_promote`, `auto_retry`, `auto_test`, `auto_submit`, `feedback`, `sync`, `recovery`, `system`.

### TaskOversight / OversightPhase

Generated asynchronously when tasks reach `waiting`, `done`, or `failed`:

```go
type TaskOversight struct {
    Status      OversightStatus  `json:"status"`
    GeneratedAt time.Time        `json:"generated_at,omitempty"`
    Error       string           `json:"error,omitempty"`
    Phases      []OversightPhase `json:"phases,omitempty"`
}

type OversightPhase struct {
    Timestamp time.Time `json:"timestamp"`
    Title     string    `json:"title"`
    Summary   string    `json:"summary"`
    ToolsUsed []string  `json:"tools_used,omitempty"`
    Commands  []string  `json:"commands,omitempty"`
    Actions   []string  `json:"actions,omitempty"`
}
```

`OversightStatus` values: `pending`, `generating`, `ready`, `failed`.

Stored in `oversight.json` (implementation) and `oversight-test.json` (test agent) alongside `task.json`.

### TaskSummary

Immutable snapshot written exactly once when a task transitions to `done`:

```go
type TaskSummary struct {
    TaskID                  uuid.UUID                    `json:"task_id"`
    Title                   string                       `json:"title"`
    Status                  TaskStatus                   `json:"status"`
    CompletedAt             time.Time                    `json:"completed_at"`
    CreatedAt               time.Time                    `json:"created_at"`
    DurationSeconds         float64                      `json:"duration_seconds"`
    ExecutionDurationSeconds float64                     `json:"execution_duration_seconds"`
    TotalTurns              int                          `json:"total_turns"`
    TotalCostUSD            float64                      `json:"total_cost_usd"`
    ByActivity              map[SandboxActivity]TaskUsage `json:"by_activity"`
    TestResult              string                       `json:"test_result"`
    PhaseCount              int                          `json:"phase_count"`
    FailureCategory         FailureCategory              `json:"failure_category,omitempty"`
}
```

### RetryRecord

Snapshot of an execution lifecycle before reset. Appended to `Task.RetryHistory` by `ResetTaskForRetry`:

```go
type RetryRecord struct {
    RetiredAt       time.Time       `json:"retired_at"`
    Prompt          string          `json:"prompt"`
    Status          TaskStatus      `json:"status"`
    Result          string          `json:"result,omitempty"`     // truncated to 2000 chars
    SessionID       string          `json:"session_id,omitempty"`
    Turns           int             `json:"turns"`
    CostUSD         float64         `json:"cost_usd"`
    FailureCategory FailureCategory `json:"failure_category,omitempty"`
}
```

### RefinementSession / RefinementJob

`RefinementSession` records a completed refinement run:

```go
type RefinementSession struct {
    ID           string              `json:"id"`
    CreatedAt    time.Time           `json:"created_at"`
    StartPrompt  string              `json:"start_prompt"`
    Messages     []RefinementMessage `json:"messages,omitempty"`   // backward compat
    Result       string              `json:"result,omitempty"`
    ResultPrompt string              `json:"result_prompt,omitempty"`
}
```

`RefinementJob` tracks a currently active or recently completed refinement:

```go
type RefinementJob struct {
    ID        string              `json:"id"`
    CreatedAt time.Time           `json:"created_at"`
    Status    RefinementJobStatus `json:"status"`    // "running", "done", "failed"
    Result    string              `json:"result,omitempty"`
    Error     string              `json:"error,omitempty"`
    Source    string              `json:"source,omitempty"` // "runner" for UI-triggered
}
```

### ExecutionEnvironment

Captured once at the start of `Run()` for reproducibility auditing:

```go
type ExecutionEnvironment struct {
    ContainerImage   string     `json:"container_image"`
    ContainerDigest  string     `json:"container_digest"`
    ModelName        string     `json:"model_name"`
    APIBaseURL       string     `json:"api_base_url"`
    Sandbox          harness.ID `json:"sandbox"`
    RecordedAt       time.Time  `json:"recorded_at"`
}
```

The `ContainerImage`/`ContainerDigest` field names are legacy vocabulary; execution is host-process, so they are typically empty in the shipping runtime.

### Tombstone

Marks a task as soft-deleted:

```go
type Tombstone struct {
    DeletedAt time.Time `json:"deleted_at"`
    Reason    string    `json:"reason,omitempty"`
}
```

### SandboxActivity

Identifies which phase of a task a host-process run belongs to. Primary use today is **usage attribution**: token and cost totals roll up per activity so the cost dashboard can break spend down by role. The legacy per-activity harness routing tier (env vars like `WALLFACER_SANDBOX_IMPLEMENTATION`) still keys off these values for back-compat, but new installs should pin harness on the agent definition instead. See [Agent Graph](../guide/agent-graph.md).

| Constant | Value | Usage |
|---|---|---|
| `SandboxActivityImplementation` | `"implementation"` | Main implementation phase (routing + attribution) |
| `SandboxActivityTesting` | `"testing"` | Test execution phase (routing + attribution) |
| `SandboxActivityRefinement` | `"refinement"` | Prompt refinement (routing + attribution) |
| `SandboxActivityTitle` | `"title"` | Title generation (routing + attribution) |
| `SandboxActivityOversight` | `"oversight"` | Oversight generation (routing + attribution) |
| `SandboxActivityCommitMessage` | `"commit_message"` | Commit message generation (routing + attribution) |
| `SandboxActivityTest` | `"test"` | Attribution-only (not used for harness routing) |
| `SandboxActivityOversightTest` | `"oversight-test"` | Attribution-only (not used for harness routing) |

### FailureCategory

Machine-readable root cause classification for failed tasks:

| Constant | Value | Description |
|---|---|---|
| `FailureCategoryTimeout` | `"timeout"` | Task exceeded its timeout |
| `FailureCategoryBudget` | `"budget_exceeded"` | Cost or token budget exhausted |
| `FailureCategoryWorktree` | `"worktree_setup"` | Git worktree setup failed |
| `FailureCategoryContainerCrash` | `"container_crash"` | Agent host process exited unexpectedly |
| `FailureCategoryAgentError` | `"agent_error"` | Agent returned an error |
| `FailureCategorySyncError` | `"sync_error"` | Rebase/sync operation failed |
| `FailureCategoryModelCredential` | `"model_credential_missing"` | In-process run refused before start: no model credential configured |
| `FailureCategoryUnknown` | `"unknown"` | Unclassified failure |

The `FailureCategoryContainerCrash` symbol and its `"container_crash"` value are legacy vocabulary; the behavior they classify is a host-process exit.

### BoardManifest / BoardTask

Defined in `internal/runner/board.go` (not in the store package). A sanitized view of the task board written to `board.json` in a temp directory and made available to the agent's host process. See [task-lifecycle.md](task-lifecycle.md) for full field details.

## Persistence Mechanics

### Storage Backend Seam

The `Store` does not touch the filesystem directly. It maps domain concepts onto a narrow `StorageBackend` interface (`internal/store/backend.go`) with three concerns:

- **Tasks**: `Init`, `LoadAll`, `SaveTask`, `RemoveTask` (structured, indexed task metadata).
- **Events**: `SaveEvent`, `LoadEvents`, `CompactEvents` (ordered, append-heavy audit trail per task).
- **Blobs**: `SaveBlob`, `ReadBlob`, `DeleteBlob`, `ListBlobs`, `ListBlobOwners` (named byte payloads per task, e.g. `oversight.json`, `summary.json`, `outputs/`).

The store maps higher-level operations onto these primitives (for example `SaveOversight` → `SaveBlob(id, "oversight.json", data)`, `SaveSummary` → `SaveBlob(id, "summary.json", data)`). The default and only shipping implementation is `FilesystemBackend`; the seam exists so the atomicity and layout guarantees below are a backend property, not a store-wide assumption.

### Saving a Task

Writes funnel through `Store.saveTask` (`internal/store/io.go`), which is called with `s.mu` held for writing:

```go
func (s *Store) saveTask(id uuid.UUID, task *Task) error {
    task.SchemaVersion = constants.CurrentTaskSchemaVersion
    // Shallow copy so pruning bounds the disk copy while the in-memory
    // task keeps its full-length slices.
    pruned := *task
    s.pruneTaskPayload(&pruned)
    return s.backend.SaveTask(&pruned)
}
```

It stamps the schema version (`constants.CurrentTaskSchemaVersion`, see [Migration System](#migration-system)), prunes the unbounded slice fields on a shallow copy (see [Payload Pruning](#payload-pruning)), then delegates to the backend.

### Atomic Writes (FilesystemBackend)

`FilesystemBackend.SaveTask` and all blob/event writes go through `atomicfile.WriteJSON` (`latere.ai/x/pkg/atomicfile`), which marshals with `json.MarshalIndent`, writes to a random `.tmp-*` file created in the destination directory, then `os.Rename`s it into place:

```go
func (b *FilesystemBackend) SaveTask(t *Task) error {
    path := filepath.Join(b.dir, t.ID.String(), "task.json")
    return atomicfile.WriteJSON(path, t, 0644)
}
```

`os.Rename` within a single filesystem is atomic on POSIX, so readers never see a partially written file. If the process crashes mid-write, only the `.tmp-*` file is left and the original remains intact.

### Concurrency Model

The `Store` struct holds a single `sync.RWMutex` (`s.mu`) that protects all in-memory state:

```mermaid
flowchart LR
    subgraph Readers["Read path (RLock)"]
        R1["GetTask"]
        R2["ListTasks"]
        R3["SearchTasks"]
        R4["GetEvents"]
    end
    subgraph Writers["Write path (Lock)"]
        W1["mutateTask"]
        W2["CreateTaskWithOptions"]
        W3["UpdateTaskStatus"]
        W4["DeleteTask"]
    end
    Readers -->|"concurrent"| DB["In-memory maps<br/>tasks, events, searchIndex"]
    Writers -->|"exclusive"| DB
```

- **Read path**: Acquires `s.mu.RLock()`, reads from in-memory maps, returns deep-cloned `Task` values so callers cannot mutate store state.
- **Write path**: Acquires `s.mu.Lock()`, mutates the in-memory task, calls `saveTask()` (which delegates the atomic write to the backend), then calls `notify()` to push changes to SSE subscribers.
- **Deep cloning**: All outward-facing reads go through `cloneTask()` / `deepCloneTask()` (generated by `scripts/gen-clone.go`) which duplicates all slices, maps, and pointer fields.

The `mutateTask` helper encapsulates the common write pattern:

```go
func (s *Store) mutateTask(id uuid.UUID, fn func(t *Task) error) error {
    s.mu.Lock()
    defer s.mu.Unlock()
    t, ok := s.tasks[id]       // find task
    if !ok {
        return fmt.Errorf("task not found: %s", id)
    }
    if err := fn(t); err != nil { // mutate in-place
        return err
    }
    t.UpdatedAt = time.Now()
    if err := s.saveTask(id, t); err != nil { // persist via backend
        return err
    }
    s.notify(t, false)         // push to SSE subscribers
    return nil
}
```

### Subscriber Notification

After every write, `notify()` stamps a monotonically increasing sequence number on the change (`pubsub.Sequenced[TaskDelta]`) and fans it out:

1. Appends to a bounded replay buffer (512 entries) so reconnecting SSE clients can catch up without a full snapshot.
2. Non-blocking send to all active subscriber channels (capacity 256, `pubsub.DefaultChannelSize`). If a subscriber's buffer is full, the delta is dropped for that subscriber.
3. Wake signal to lightweight wake-only subscribers (capacity 1, coalesces bursts).

## Tenant Filtering

In multi-tenant cloud deployments the store filters task reads by the calling principal. The `Principal` type (`internal/store/principal.go`) is the minimal identity surface the store needs; it carries only `Sub` (JWT `sub`, used for attribution) and `OrgID` (JWT `org_id`, used for tenant isolation). It is defined in the store package so the domain layer never imports the HTTP or JWT packages; handlers translate `auth.Claims` to `*store.Principal` at the request boundary.

`TasksForPrincipal(ctx, p, includeArchived)` returns the tasks visible to a principal. Three task shapes get different visibility:

| Task shape | Who sees it |
|---|---|
| `CreatedBy=""`, `OrgID=""` (legacy) | Any signed-in user plus local mode |
| `CreatedBy=U`, `OrgID=""` (self) | Only user U |
| `CreatedBy=*`, `OrgID=X` (org) | Anyone whose `claims.OrgID = X` |

Legacy tasks (created before the cloud/org concept) have no recorded owner and are treated as deployment-shared, so single-user upgrades to cloud mode keep their history. A `nil` principal (local mode or anonymous call) bypasses filtering entirely and sees all tasks. Sort order matches `ListTasks` (position, then creation time).

A request about one task applies the same table through `FindTask`, for live, archived and deleted tasks. `Handler.WithTask` (`internal/handler/request.go`) wraps every route under `/api/tasks/{id}` with it and answers 404 `task_not_found`, so that a task somebody may not see looks like one that does not exist. Routines and tasks named in a request body are looked up the same way, and a chat about a hidden task is hidden with it.

## Event Sourcing

### Trace Files

Events are the append-only audit trail for each task, stored in `traces/`:

```
traces/
├── 0001.json      # First event (typically state_change: backlog → in_progress)
├── 0002.json      # Second event
├── ...
└── compact.ndjson # Compacted events from completed sessions
```

Each file is a single `TaskEvent` serialized as JSON. The filename sequence number (`%04d.json`) matches the event's `ID` field.

### Event Lifecycle

```mermaid
flowchart TD
    A["InsertEvent()"] --> B["Assign sequence number"]
    B --> C["backend.SaveEvent to traces/NNNN.json"]
    C --> D["Append to in-memory events slice"]
    D --> E["Increment nextSeq"]
    F["Task reaches done/failed/cancelled"] --> G["Capture maxSeq under lock"]
    G --> H["Background goroutine: compactTaskEvents()"]
    H --> I["Merge numbered files ≤ maxSeq into compact.ndjson"]
    I --> J["Delete individual numbered files"]
```

### Compaction

When a task reaches a terminal state (`done`, `failed`, `cancelled`), the store compacts all numbered trace files up to the current sequence number into a single `compact.ndjson` file (one JSON object per line). Files beyond the compaction boundary are preserved for the next session if the task is retried.

On startup, `loadEvents()` reads `compact.ndjson` first, then merges any numbered trace files with sequence numbers beyond the compacted range.

### SpanData

Span events (`span_start`/`span_end`) carry structured phase data:

```go
type SpanData struct {
    Phase string `json:"phase"`  // e.g. "worktree_setup", "agent_turn", "commit"
    Label string `json:"label"`  // e.g. "agent_turn_1", "agent_turn_2"
}
```

`ComputeSpans()` pairs start/end events by `(Phase, Label)` key and returns `[]SpanResult` with duration in milliseconds. Unclosed spans are included with zero `EndedAt`.

## Soft Delete

Tasks are not immediately removed from disk. Instead, `DeleteTask` writes a `tombstone.json` marker:

```mermaid
flowchart LR
    A["DELETE /api/tasks/{id}"] --> B["Write tombstone.json"]
    B --> C["Move task from s.tasks to s.deleted"]
    C --> D["Remove from search index"]
    D --> E["Notify SSE subscribers (deleted=true)"]
    F["PATCH /api/tasks/{id} {deleted:false}"] --> G["Remove tombstone.json"]
    G --> H["Move task back to s.tasks"]
    H --> I["Rebuild search index entry"]
```

- **Retention**: `PurgeExpiredTombstones` runs when a workspace's store is opened and removes task directories whose tombstone `DeletedAt` exceeds the retention window. Configured via `WALLFACER_TOMBSTONE_RETENTION_DAYS` (default 7).
- **Listing deleted tasks**: `GET /api/tasks/deleted` returns the deleted tasks, the last deleted first. Each has `deleted_at` and `purge_at`, the end of its retention window.
- **Restoring**: `PATCH /api/tasks/{id}` with `{"deleted": false}` removes the tombstone file and moves the task back into the active set.
- **Purging**: After the retention window, `purgeTaskLocked` calls `RemoveTask` on the backend (deleting the whole task directory) and removes all in-memory state.

## Task Summaries

`summary.json` is an immutable snapshot written atomically when a task transitions to `done` (inside `buildAndSaveSummary`, called while the store lock is held). It captures:

- Task identity (ID, title, status)
- Timing (created_at, completed_at, wall-clock duration, execution duration)
- Cost and usage (total cost, per-activity breakdown via `ByActivity`)
- Quality signals (total turns, test result, oversight phase count, failure category)

The cost dashboard endpoint (`GET /api/tasks/summaries`) reads `summary.json` files directly from disk via `ListSummaries()`, scanning all task directories without loading full `task.json` files. Tasks that completed before this feature was introduced simply have no summary entry.

## Search Index

The store maintains an in-memory full-text search index for fast substring matching without per-query disk I/O.

### Indexed Fields

Each task entry holds pre-lowercased copies of searchable text:

| Field | Source |
|---|---|
| `title` | `Task.Title` |
| `prompt` | `Task.Prompt` |
| `tags` | `strings.Join(Task.Tags, " ")` |
| `oversight` | Concatenated phase titles and summaries from `oversight.json` |

### Index Maintenance

- **On startup**: `loadAll()` builds index entries for every task, including oversight text loaded from disk.
- **On mutation**: Each write method that touches a search-indexed field (e.g. `UpdateTaskTitle`, `EditTask`, `UpdateTaskTags`, `ApplyRefinement`) updates the corresponding index entry inline.
- **On oversight save**: `SaveOversight()` updates the oversight text in the index after writing to disk.
- **On delete**: `DeleteTask()` removes the entry; `RestoreTask()` rebuilds it.
- **Manual rebuild**: `POST /api/admin/rebuild-index` calls `RebuildSearchIndex()`, which re-reads oversight from disk for every task and reports how many entries changed.

### Search Execution

`SearchTasks()` performs case-insensitive substring matching under a single `RLock`, checking fields in cheapest-first order (title, prompt, tags, oversight). Each task produces at most one result (first matching field). Results are capped at 50 entries with HTML-escaped snippet context.

## Payload Pruning

Three unboundedly-growing slice fields on `Task` are pruned to configurable limits on every disk write (via `pruneTaskPayload`). The in-memory copy retains full history for the current server lifetime; only the persisted file is bounded:

| Field | Default Limit | Env Override |
|---|---|---|
| `RetryHistory` | 10 | `WALLFACER_RETRY_HISTORY_LIMIT` |
| `RefineSessions` | 5 | `WALLFACER_REFINE_SESSIONS_LIMIT` |
| `PromptHistory` | 20 | `WALLFACER_PROMPT_HISTORY_LIMIT` |

Turn output files are also subject to a per-turn size budget (`WALLFACER_MAX_TURN_OUTPUT_BYTES`, default 8 MB). When truncation occurs, a `truncation_notice` NDJSON sentinel is appended and the turn number is recorded in `Task.TruncatedTurns`.

## Migration System

The store uses a forward-only migration system in `internal/store/migrate.go`. Every `task.json` is passed through `migrateTaskJSON()` on load, which applies migration steps in order:

1. Default missing values: `Status` to `"backlog"`, `Timeout` to `60`, `CreatedAt`/`UpdatedAt` from file mod time.
2. Canonicalize `DependsOn`: trim whitespace, validate UUIDs, deduplicate, sort.
3. Normalize `Sandbox` and `SandboxByActivity` via validation helpers.
4. Backfill `AutoRetryBudget` for tasks created before schema version 2.
5. Stamp `SchemaVersion = constants.CurrentTaskSchemaVersion`.

If any migration step modifies the task, the migrated version is persisted back to disk so future loads skip migration. The `CurrentTaskSchemaVersion` constant lives in `internal/constants` (currently `2`) and is incremented whenever a new migration step is added.

Migration also handles the deprecated `Model` field by moving its value to `ModelOverride`.

## Spec Document Model

The `internal/spec/` package provides parsing, tree building, and validation for design spec documents stored in `specs/`. Each spec file has YAML frontmatter with fields like `title`, `status`, `depends_on`, `affects`, `effort`, `created`, `updated`, `author`, and `dispatched_task_id`. The package builds a dependency tree from these specs, computes progress metrics, and supports impact analysis (which specs are affected by changes to a given package).

The spec types are separate from the task data model. Specs describe planned work and its dependencies, while tasks represent execution units on the board. `internal/spec/model.go` is the authority on the document model; the original design note is archived at `specs/.archive/local/spec-coordination/spec-coordination/spec-document-model.md`.

## See Also

- [architecture.md](architecture.md) -- System architecture overview
- [task-lifecycle.md](task-lifecycle.md) -- Task state machine, turn loop, and board manifest
- [api-and-transport.md](api-and-transport.md) -- HTTP API and SSE transport
- [git-worktrees.md](git-worktrees.md) -- Worktree isolation and commit pipeline
