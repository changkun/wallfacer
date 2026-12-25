// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"encoding/json/jsontext"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/statemachine"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/harness"
)

// TaskUsage tracks token consumption and cost for a task across all turns.
// Each container invocation in -p mode reports per-invocation totals (not
// session-cumulative), so values are accumulated directly without deltas.
type TaskUsage struct {
	InputTokens          int     `json:"input_tokens"`
	OutputTokens         int     `json:"output_tokens"`
	CacheReadInputTokens int     `json:"cache_read_input_tokens"`
	CacheCreationTokens  int     `json:"cache_creation_input_tokens"`
	CostUSD              float64 `json:"cost_usd"`
}

// Add accumulates every field of other into u. Centralized so callers
// can't accidentally drop one of the cache-token fields when summing
// usage across tasks (a bug the per-bucket aggregations in
// /api/stats used to have).
func (u *TaskUsage) Add(other TaskUsage) {
	u.InputTokens += other.InputTokens
	u.OutputTokens += other.OutputTokens
	u.CacheReadInputTokens += other.CacheReadInputTokens
	u.CacheCreationTokens += other.CacheCreationTokens
	u.CostUSD += other.CostUSD
}

// ExecutionEnvironment captures the runtime environment used for a task execution.
// It is recorded once at the start of Run() and stored alongside the task for
// reproducibility auditing and debugging when results differ between runs.
type ExecutionEnvironment struct {
	ContainerImage  string     `json:"container_image"`  // e.g. "wallfacer-sandbox"
	ContainerDigest string     `json:"container_digest"` // sha256 of image, empty if unavailable
	ModelName       string     `json:"model_name"`       // e.g. "claude-opus-4-6"
	APIBaseURL      string     `json:"api_base_url"`     // empty string = default Anthropic endpoint
	Sandbox         harness.ID `json:"sandbox"`          // configured sandbox: "claude", "codex", etc.
	RecordedAt      time.Time  `json:"recorded_at"`
}

// TurnUsageRecord captures token consumption and stop reason for a single agent turn.
//
//ts:export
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

// Usage returns what the turn spent.
func (r TurnUsageRecord) Usage() TaskUsage {
	return TaskUsage{
		InputTokens:          r.InputTokens,
		OutputTokens:         r.OutputTokens,
		CacheReadInputTokens: r.CacheReadInputTokens,
		CacheCreationTokens:  r.CacheCreationTokens,
		CostUSD:              r.CostUSD,
	}
}

// RefinementMessage is a single turn in a refinement chat session.
// Kept for backward compatibility with older chat-based refinement sessions.
type RefinementMessage struct {
	Role      string    `json:"role"` // "user" or "assistant"
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

// RefinementSession records a single sandbox-based refinement run.
// StartPrompt is the task prompt at the beginning of the session.
// Result is the raw spec produced by the sandbox agent.
// ResultPrompt is the prompt the user applied (may differ from Result if edited).
// Messages is kept for backward compatibility with older chat-based sessions.
type RefinementSession struct {
	ID           string              `json:"id"`
	CreatedAt    time.Time           `json:"created_at"`
	StartPrompt  string              `json:"start_prompt"`
	Messages     []RefinementMessage `json:"messages,omitempty"`
	Result       string              `json:"result,omitempty"`
	ResultPrompt string              `json:"result_prompt,omitempty"`
}

// RetryRecord captures the execution outcome of one task lifecycle before it
// is reset for a retry. Appended to Task.RetryHistory by ResetTaskForRetry.
type RetryRecord struct {
	RetiredAt       time.Time       `json:"retired_at"`
	Prompt          string          `json:"prompt"`
	Status          TaskStatus      `json:"status"`
	Result          string          `json:"result,omitempty"` // truncated to 2000 chars
	SessionID       string          `json:"session_id,omitempty"`
	Turns           int             `json:"turns"`
	CostUSD         float64         `json:"cost_usd"`
	FailureCategory FailureCategory `json:"failure_category,omitempty"` // root cause of the retired run
}

// RefinementJobStatus represents the lifecycle state of a refinement job.
type RefinementJobStatus string

// RefinementJobStatus constants.
const (
	RefinementJobStatusRunning RefinementJobStatus = "running"
	RefinementJobStatusDone    RefinementJobStatus = "done"
	RefinementJobStatusFailed  RefinementJobStatus = "failed"
)

// RefinementJob tracks the state of an active or recently completed
// sandbox refinement run for a backlog task.
type RefinementJob struct {
	ID        string              `json:"id"`
	CreatedAt time.Time           `json:"created_at"`
	Status    RefinementJobStatus `json:"status"`
	Result    string              `json:"result,omitempty"`
	Error     string              `json:"error,omitempty"`
	// source indicates who created the job. "runner" jobs originate from the
	// UI-triggered refinement flow and may be briefly treated as in-flight while
	// async startup/failure races settle.
	Source string `json:"source,omitempty"`
}

// TaskKind identifies the execution mode for a task.
// The zero value ("") and "task" both mean a standard implementation task.
type TaskKind string

// TaskKind constants.
const (
	TaskKindTask     TaskKind = ""         // default; regular implementation task
	TaskKindPlanning TaskKind = "planning" // spec planning session task
	TaskKindRoutine  TaskKind = "routine"  // scheduler template; spawns instance tasks on its interval
)

// SandboxActivity identifies which phase of a task a container run belongs to.
// The routing constants (Implementation through AgentSession) are used for
// sandbox-per-activity configuration. Test and OversightTest are
// usage-attribution-only values that appear in UsageBreakdown and turn logs.
type SandboxActivity string

// SandboxActivity constants for routing and usage attribution.
const (
	// SandboxActivityImplementation is the main implementation phase.
	SandboxActivityImplementation SandboxActivity = "implementation"
	// SandboxActivityTesting is the automated test-execution phase.
	SandboxActivityTesting SandboxActivity = "testing"
	// SandboxActivityRefinement is the prompt-refinement phase.
	SandboxActivityRefinement SandboxActivity = "refinement"
	// SandboxActivityTitle is the background title-generation phase.
	SandboxActivityTitle SandboxActivity = "title"
	// SandboxActivityOversight is the oversight summary generation phase.
	SandboxActivityOversight SandboxActivity = "oversight"
	// SandboxActivityCommitMessage is the commit-message generation phase.
	SandboxActivityCommitMessage SandboxActivity = "commit_message"
	// SandboxActivityAgentSession is the interactive agent-session (chat) phase.
	SandboxActivityAgentSession SandboxActivity = "agent-session"

	// SandboxActivityTest is a usage-attribution-only activity (not used for sandbox routing).
	SandboxActivityTest SandboxActivity = "test"
	// SandboxActivityOversightTest is a usage-attribution-only activity for test oversight generation.
	SandboxActivityOversightTest SandboxActivity = "oversight-test"
	// SandboxActivityReview is a usage-attribution-only activity for review
	// adversarial verification (proposer + critics), so its cost is visible in
	// the task's usage breakdown rather than untracked.
	SandboxActivityReview SandboxActivity = "review"
)

// SandboxActivities lists activities that support per-activity sandbox routing.
var SandboxActivities = []SandboxActivity{
	SandboxActivityImplementation,
	SandboxActivityTesting,
	SandboxActivityRefinement,
	SandboxActivityTitle,
	SandboxActivityOversight,
	SandboxActivityCommitMessage,
	SandboxActivityAgentSession,
}

// TaskStatus represents the lifecycle state of a task.
type TaskStatus string

// TaskStatus constants. See allowedTransitions for the full state machine.
const (
	TaskStatusBacklog    TaskStatus = "backlog"     // initial state; not yet started
	TaskStatusInProgress TaskStatus = "in_progress" // agent is running in a container
	TaskStatusWaiting    TaskStatus = "waiting"     // agent stopped, waiting for user feedback
	TaskStatusCommitting TaskStatus = "committing"  // commit pipeline running (merge, push)
	TaskStatusDone       TaskStatus = "done"        // completed successfully
	TaskStatusFailed     TaskStatus = "failed"      // execution failed; eligible for retry
	TaskStatusCancelled  TaskStatus = "cancelled"   // user-cancelled; can be retried to backlog
)

// FailureCategory identifies the root cause of a task failure.
type FailureCategory string

// FailureCategory constants.
const (
	FailureCategoryTimeout        FailureCategory = "timeout"
	FailureCategoryBudget         FailureCategory = "budget_exceeded"
	FailureCategoryWorktree       FailureCategory = "worktree_setup"
	FailureCategoryContainerCrash FailureCategory = "container_crash"
	FailureCategoryAgentError     FailureCategory = "agent_error"
	FailureCategorySyncError      FailureCategory = "sync_error"
	// FailureCategoryModelCredential marks an in-process run that was refused
	// because no model credential is configured. Nothing ran, and a retry
	// cannot succeed until a credential is set, so it has no auto-retry budget.
	FailureCategoryModelCredential FailureCategory = "model_credential_missing"
	FailureCategoryUnknown         FailureCategory = "unknown"
)

// ParseFailureCategory normalizes a string into a known failure category.
func ParseFailureCategory(raw string) (FailureCategory, bool) {
	category := FailureCategory(strings.TrimSpace(raw))
	switch category {
	case FailureCategoryTimeout,
		FailureCategoryBudget,
		FailureCategoryWorktree,
		FailureCategoryContainerCrash,
		FailureCategoryAgentError,
		FailureCategorySyncError,
		FailureCategoryModelCredential,
		FailureCategoryUnknown:
		return category, true
	default:
		return "", false
	}
}

// TaskMachine encodes the complete task state machine. Only transitions
// present in this map are accepted by UpdateTaskStatus; all others are rejected.
var TaskMachine = statemachine.New(map[TaskStatus][]TaskStatus{
	TaskStatusBacklog:    {TaskStatusInProgress},
	TaskStatusInProgress: {TaskStatusBacklog, TaskStatusWaiting, TaskStatusFailed, TaskStatusCancelled},
	TaskStatusCommitting: {TaskStatusDone, TaskStatusFailed},
	TaskStatusWaiting:    {TaskStatusInProgress, TaskStatusCommitting, TaskStatusCancelled},
	TaskStatusFailed:     {TaskStatusBacklog, TaskStatusCancelled},
	TaskStatusDone:       {TaskStatusCancelled},
	TaskStatusCancelled:  {TaskStatusBacklog},
})

// PayloadLimits holds the effective pruning limits for the three
// unboundedly-growing task slice fields. Values are exposed via GET /api/config
// so the UI can display "showing last N entries" contextual messages.
type PayloadLimits struct {
	RetryHistory   int `json:"retry_history"`
	RefineSessions int `json:"refine_sessions"`
	PromptHistory  int `json:"prompt_history"`
}

//go:generate go run ../../scripts/gen-clone.go

// Task is the core domain model: a unit of work executed by an agent.
//
//ts:export
type Task struct {
	SchemaVersion   int       `json:"schema_version"`
	ID              uuid.UUID `json:"id"`
	Title           string    `json:"title,omitempty"`
	TitleGenerating bool      `json:"title_generating,omitzero"`
	Prompt          string    `json:"prompt"`
	// Criteria is user-defined free-form acceptance criteria for the test
	// verification agent (and review critics). When non-empty it renders into the
	// test prompt's "Acceptance Criteria" section. Interpreted by the agent, not
	// a hard gate. omitempty keeps existing task.json files deserializing clean.
	Criteria      string        `json:"criteria,omitempty"`
	PromptHistory []string      `json:"prompt_history,omitempty"`
	RetryHistory  []RetryRecord `json:"retry_history,omitempty"`
	// ExecutionAttempt survives pruning of older retry records. Zero uses the legacy history length.
	ExecutionAttempt  int                 `json:"execution_attempt,omitzero"`
	RefineSessions    []RefinementSession `json:"refine_sessions,omitempty"`
	CurrentRefinement *RefinementJob      `json:"current_refinement,omitzero"`
	Status            TaskStatus          `json:"status"`
	Archived          bool                `json:"archived,omitzero"`
	SessionID         *string             `json:"session_id"`
	FreshStart        bool                `json:"fresh_start,omitzero"`
	Result            *string             `json:"result"`
	// Trace holds the JSON-marshaled agentgraph.Trace (nodes + edges),
	// produced by an agentic-flow run through internal/agentgraph. Nil
	// for every non-agentic task. Persisted as an opaque string so the
	// store does not depend on the topos package; the graph endpoint
	// (M5) unmarshals it. See specs/local/topos-runtime-integration.md.
	Trace *string `json:"trace,omitzero"`
	// Lineage is the pre-schema-3 name of Trace, kept only so a task.json
	// written before the rename still loads. migrateTaskJSON folds it into
	// Trace and clears it, so it is always nil on a migrated task.
	//
	// Deprecated: use Trace.
	Lineage           *string                        `json:"lineage,omitzero"`
	StopReason        *string                        `json:"stop_reason"`
	Turns             int                            `json:"turns"`
	Timeout           int                            `json:"timeout"`                   // of one run, in minutes
	MaxCostUSD        float64                        `json:"max_cost_usd,omitzero"`     // 0 = unlimited
	MaxInputTokens    int                            `json:"max_input_tokens,omitzero"` // 0 = unlimited; counts input+cache_read+cache_creation
	Usage             TaskUsage                      `json:"usage"`
	Sandbox           harness.ID                     `json:"sandbox,omitempty"`
	SandboxByActivity map[SandboxActivity]harness.ID `json:"sandbox_by_activity,omitempty"`
	// UsageBreakdown tracks token/cost per sub-agent activity.
	UsageBreakdown map[SandboxActivity]TaskUsage `json:"usage_breakdown,omitempty"`
	// Environment records the runtime environment captured at the start of execution.
	Environment *ExecutionEnvironment `json:"environment,omitzero"`
	Position    int                   `json:"position"`
	CreatedAt   time.Time             `json:"created_at"`
	StartedAt   *time.Time            `json:"started_at,omitempty"`
	UpdatedAt   time.Time             `json:"updated_at"`

	// CreatedBy is the principal ID (JWT `sub`) of the user who dispatched
	// the task. Empty for tasks created anonymously (local deployments, or
	// requests without claims in context). Populated by handler.createTask
	// from auth.PrincipalFromContext; the store itself never resolves
	// claims.
	CreatedBy string `json:"created_by,omitempty"`

	// OrgID is the organization (JWT `org_id`) that owns this task in
	// multi-tenant cloud deployments. Empty for anonymous tasks and for
	// users with no current org context. Cloud queries filter on this
	// field via TasksForPrincipal; local queries ignore it.
	OrgID string `json:"org_id,omitempty"`

	// Worktree isolation fields (populated when task moves to in_progress).
	WorktreePaths    map[string]string `json:"worktree_paths,omitempty"`     // host repoPath → worktree path
	BranchName       string            `json:"branch_name,omitempty"`        // "task/<uuid8>"
	CommitHashes     map[string]string `json:"commit_hashes,omitempty"`      // host repoPath → commit hash after merge
	BaseCommitHashes map[string]string `json:"base_commit_hashes,omitempty"` // host repoPath → defBranch HEAD before merge
	SnapshotDiffs    map[string]string `json:"snapshot_diffs,omitempty"`     // repoPath → diff text (non-git workspaces only)
	CommitMessage    string            `json:"commit_message,omitempty"`     // generated commit message from the commit pipeline
	MountWorktrees   bool              `json:"mount_worktrees,omitzero"`
	Model            string            `json:"model,omitempty"`         // deprecated: retained for migration compatibility
	ModelOverride    *string           `json:"model_override,omitzero"` // per-task model override; nil means use global default

	// Test verification fields.
	IsTestRun           bool   `json:"is_test_run,omitzero"`            // true while the task is running as a test verifier
	LastTestResult      string `json:"last_test_result,omitempty"`      // "pass", "fail", "unknown" (the test gave no answer), or "" (not yet tested)
	TestRunStartTurn    int    `json:"test_run_start_turn,omitzero"`    // turn count when the test run started (implementation turn boundary)
	PendingTestFeedback string `json:"pending_test_feedback,omitempty"` // failing test outcome awaiting auto-resume as feedback

	// CustomPassPatterns are user-supplied regex patterns applied to test output
	// before its verdict line is read. A match on any pattern returns "pass".
	CustomPassPatterns []string `json:"custom_pass_patterns,omitempty"`
	// CustomFailPatterns are checked first; a match returns "fail" immediately.
	CustomFailPatterns []string `json:"custom_fail_patterns,omitempty"`

	// Kind identifies the execution mode (e.g. TaskKindTask, TaskKindRoutine).
	// Empty string and "task" are equivalent: a standard implementation task.
	Kind TaskKind `json:"kind,omitempty"`

	// FlowID is the slug of the flow this task runs against (see
	// internal/flow). Empty means the runner falls back to the legacy
	// Kind→Flow resolver so pre-flow-migration task records keep
	// working without data migration. Resolved at read-time via
	// (*Task).ResolvedFlowID.
	FlowID string `json:"flow_id,omitempty"`

	// Tags are labels attached to a task for categorization (e.g.
	// "spawned-by:<routine-id>" for tasks created by a routine).
	Tags []string `json:"tags,omitempty"`

	// SpecSourcePath is the relative path of the spec file this task was
	// dispatched from (e.g. "specs/local/foo.md"). Empty for tasks created
	// directly on the board. Enables reverse navigation from task → spec.
	SpecSourcePath string `json:"spec_source_path,omitempty"`

	// DependsOn lists UUIDs of tasks that must all reach TaskStatusDone
	// before this task is eligible for auto-promotion.
	// Nil/empty means no dependencies (backward-compatible default).
	DependsOn []string `json:"depends_on,omitempty"`

	// ScheduledAt is an optional future time before which the task will not
	// be auto-promoted from backlog. Nil means "run as soon as there is
	// capacity" (the existing default behavior).
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`

	// FailureCategory records the machine-readable root cause of the last
	// failure transition. Set automatically by the runner at every
	// TaskStatusFailed transition. Empty when the task has not failed.
	FailureCategory FailureCategory `json:"failure_category,omitempty"`

	// TruncatedTurns records turn numbers whose stdout or stderr was truncated
	// by the server-side WALLFACER_MAX_TURN_OUTPUT_BYTES budget. Set
	// automatically by SaveTurnOutput when truncation occurs.
	TruncatedTurns []int `json:"truncated_turns,omitempty"`

	// AutoRetryBudget maps each FailureCategory to the number of automatic
	// retries remaining for that category. Spent by AutoRetryTask.
	// Nil or missing key means zero budget (no auto-retry for that category).
	AutoRetryBudget map[FailureCategory]int `json:"auto_retry_budget,omitempty"`

	// AutoRetryCount is the total number of auto-retries consumed across all
	// categories. Capped at MaxAutoRetries.
	AutoRetryCount int `json:"auto_retry_count,omitzero"`

	// TestFailCount tracks the number of consecutive test failures for this task.
	// Used to cap the auto-resume cycle and prevent infinite test-fail loops.
	// Reset when the user manually provides feedback or when a test passes.
	TestFailCount int `json:"test_fail_count,omitzero"`

	// LastFetchError is the most recent git fetch error message, cleared on success.
	LastFetchError string `json:"last_fetch_error,omitempty"`
	// LastFetchErrorAt is when the last fetch failure was recorded.
	LastFetchErrorAt *time.Time `json:"last_fetch_error_at,omitempty"`

	// Routine fields — only set when Kind == TaskKindRoutine. A routine card is
	// a schedule template, not an executable task; the scheduler engine in
	// internal/routine fires it at RoutineNextRun and spawns a fresh instance
	// task of RoutineSpawnKind with the routine's prompt.

	// RoutineIntervalSeconds is the fixed interval between scheduled fires.
	// Zero means the routine is paused. Must be >= 60 when set via the API.
	RoutineIntervalSeconds int `json:"routine_interval_seconds,omitzero"`
	// RoutineEnabled toggles the schedule without discarding the interval, so
	// users can pause and resume a routine without re-entering its config.
	RoutineEnabled bool `json:"routine_enabled,omitzero"`
	// RoutineNextRun is the next scheduled fire time. Written by the handler
	// whenever the engine re-arms; displayed in the UI as a countdown. Nil
	// when the routine is disabled or paused.
	RoutineNextRun *time.Time `json:"routine_next_run,omitempty"`
	// RoutineLastFiredAt records when the routine most recently spawned an
	// instance task (successful or not). Used by the UI to show "fired Xm ago".
	RoutineLastFiredAt *time.Time `json:"routine_last_fired_at,omitempty"`
	// RoutineSpawnKind is the legacy Kind assigned to tasks spawned by this
	// routine. Kept for back-compat with records written before the Flow
	// migration; new writers populate RoutineSpawnFlow instead and the
	// runner resolves via ResolvedRoutineFlow. Whitelisted at the API
	// boundary. Deprecated: use RoutineSpawnFlow.
	RoutineSpawnKind TaskKind `json:"routine_spawn_kind,omitempty"`

	// RoutineSpawnFlow is the flow slug assigned to tasks spawned by this
	// routine. When non-empty it takes precedence over RoutineSpawnKind;
	// empty records continue to resolve via the legacy Kind mapper. The
	// resolution helper is ResolvedRoutineFlow, which lives on
	// *flow.Registry (the store package cannot import flow without a
	// cycle).
	RoutineSpawnFlow string `json:"routine_spawn_flow,omitempty"`

	// ReviewOutcome is what the last review of the task's work came to; empty
	// when none has ended since the work last changed.
	ReviewOutcome ReviewOutcome `json:"review_outcome,omitempty"`
	// ReviewReason says why a review is not finished, in a sentence for the
	// person who reads the task.
	ReviewReason string `json:"review_reason,omitempty"`
	// ReviewUnresolved is the number of attacks that stand. It is absent unless
	// the outcome is clean or attacks.
	ReviewUnresolved *int `json:"review_unresolved,omitzero"`
	// ReviewHeadline is the claim of the most disputed attack that stands.
	ReviewHeadline   string `json:"review_headline,omitempty"`
	ReviewSessionDir string `json:"review_session_dir,omitempty"`
}

// ReviewOutcome is what a review of a task's work came to.
type ReviewOutcome string

const (
	// ReviewClean means that the critics finished and nothing they raised
	// stands. It is the only outcome that lets work be submitted.
	ReviewClean ReviewOutcome = "clean"
	// ReviewAttacks means that something the critics raised stands.
	ReviewAttacks ReviewOutcome = "attacks"
	// ReviewUnfinished means that the review ended before it could judge.
	ReviewUnfinished ReviewOutcome = "unfinished"
)

// IsAutoRetryEligible reports whether task t is eligible for an automatic retry
// given the failure category that caused it to fail. It returns false when:
//   - the per-category budget in AutoRetryBudget is zero or missing
//   - the total AutoRetryCount has reached constants.MaxAutoRetries
func IsAutoRetryEligible(t Task, category FailureCategory) bool {
	return t.AutoRetryBudget[category] > 0 && t.AutoRetryCount < constants.MaxAutoRetries
}

// EffectiveModel returns the per-task model pin, or "" when the task uses the
// global default. ModelOverride is the live field; Model is the deprecated
// pre-migration spelling, read only as a fallback for tasks that have not
// passed through migrateTaskJSON.
func (t *Task) EffectiveModel() string {
	if t.ModelOverride != nil {
		return *t.ModelOverride
	}
	return t.Model
}

// IsRoutine reports whether the task is a routine schedule template.
// Routine cards live outside the normal lifecycle — they stay in backlog
// forever and are filtered out of autoimplement, archiving, and dep-graph walks.
func (t *Task) IsRoutine() bool {
	return t.Kind == TaskKindRoutine
}

// IsHarnessTest reports whether the task is the record of a harness test. Such
// tests ran as archived tasks once; they are not work and appear in no count.
func (t *Task) IsHarnessTest() bool {
	return slices.Contains(t.Tags, "sandbox-test")
}

// Label names the task for a person: its title or, as long as it has none, the
// first line of its prompt.
func (t *Task) Label() string {
	if t.Title != "" {
		return t.Title
	}
	first, _, _ := strings.Cut(strings.TrimSpace(t.Prompt), "\n")
	return strings.TrimSpace(first)
}

// cloneRefinementSessionSlice deep-copies a []RefinementSession, duplicating
// each element's Messages slice so the clone does not share backing arrays with
// the original.  It is called by the generated deepCloneTask function.
func cloneRefinementSessionSlice(src []RefinementSession) []RefinementSession {
	if src == nil {
		return nil
	}

	dst := make([]RefinementSession, len(src))
	for i := range src {
		dst[i] = src[i]
		dst[i].Messages = slices.Clone(src[i].Messages)
	}
	return dst
}

// Tombstone records when and why a task was soft-deleted.
// A tombstone.json file in the task directory marks the task as deleted but
// retains all data on disk until the retention period expires.
type Tombstone struct {
	DeletedAt time.Time `json:"deleted_at"`
	Reason    string    `json:"reason,omitempty"`
}

// TaskSummary is an immutable snapshot written exactly once when a task
// transitions to TaskStatusDone. It captures the final cost, usage breakdown,
// and key metadata so that analytics endpoints can avoid re-reading the full
// task.json for completed tasks.
//
//ts:export
type TaskSummary struct {
	TaskID                   uuid.UUID                     `json:"task_id"`
	Title                    string                        `json:"title"`
	Status                   TaskStatus                    `json:"status"`
	CompletedAt              time.Time                     `json:"completed_at"`
	CreatedAt                time.Time                     `json:"created_at"`
	DurationSeconds          float64                       `json:"duration_seconds"`
	ExecutionDurationSeconds float64                       `json:"execution_duration_seconds"`
	TotalTurns               int                           `json:"total_turns"`
	TotalCostUSD             float64                       `json:"total_cost_usd"`
	ByActivity               map[SandboxActivity]TaskUsage `json:"by_activity"`
	TestResult               string                        `json:"test_result"`
	PhaseCount               int                           `json:"phase_count"`
	FailureCategory          FailureCategory               `json:"failure_category,omitempty"`
}

// TaskSearchResult wraps a Task with search match metadata.
//
//ts:export
type TaskSearchResult struct {
	*Task
	MatchedField string `json:"matched_field"` // "title" | "prompt" | "tags" | "oversight"
	Snippet      string `json:"snippet"`       // HTML-escaped context around the match
}

// OversightStatus represents the generation state of a task's aggregated oversight summary.
type OversightStatus string

// OversightStatus constants.
const (
	OversightStatusPending    OversightStatus = "pending"
	OversightStatusGenerating OversightStatus = "generating"
	OversightStatusReady      OversightStatus = "ready"
	OversightStatusFailed     OversightStatus = "failed"
)

// OversightPhase is a logical grouping of related agent activities within a task run.
type OversightPhase struct {
	Timestamp time.Time `json:"timestamp"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	ToolsUsed []string  `json:"tools_used,omitempty"`
	Commands  []string  `json:"commands,omitempty"`
	Actions   []string  `json:"actions,omitempty"`
}

// TaskOversight holds the aggregated high-level summary of a task's agent execution trace.
// It is generated asynchronously when a task transitions to waiting, done, or failed.
//
//ts:export
type TaskOversight struct {
	Status      OversightStatus  `json:"status"`
	GeneratedAt time.Time        `json:"generated_at"`
	Error       string           `json:"error,omitempty"`
	Phases      []OversightPhase `json:"phases,omitempty"`
}

// EventType identifies the kind of event stored in a task's audit trail.
type EventType string

// EventType constants.
const (
	EventTypeStateChange       EventType = "state_change"
	EventTypeOutput            EventType = "output"
	EventTypeFeedback          EventType = "feedback"
	EventTypeError             EventType = "error"
	EventTypeSystem            EventType = "system"
	EventTypeSpanStart         EventType = "span_start"
	EventTypeSpanEnd           EventType = "span_end"
	EventTypePromptRound       EventType = "prompt_round"
	EventTypePromptRoundRevert EventType = "prompt_round_revert"
)

// Trigger identifies what caused a state_change event. Used in the Data payload
// of EventTypeStateChange events for audit trail attribution.
type Trigger string

// Trigger constants.
const (
	TriggerUser        Trigger = "user"         // explicit user action (UI button, API call)
	TriggerAutoPromote Trigger = "auto_promote" // auto-promoter moved task from backlog
	TriggerAutoRetry   Trigger = "auto_retry"   // auto-retrier re-queued a failed task
	TriggerAutoTest    Trigger = "auto_test"    // auto-tester initiated a test run
	TriggerAutoSubmit  Trigger = "auto_submit"  // auto-submitter marked a waiting task as done
	TriggerFeedback    Trigger = "feedback"     // user feedback resumed a waiting task
	TriggerSync        Trigger = "sync"         // worktree sync/rebase operation
	TriggerRecovery    Trigger = "recovery"     // server startup recovery of orphaned tasks
	TriggerSystem      Trigger = "system"       // internal system action
)

// NewStateChangeData builds the canonical payload for a state_change event.
func NewStateChangeData(from, to TaskStatus, trigger Trigger, extra map[string]string) map[string]string {
	data := map[string]string{
		"from":    string(from),
		"to":      string(to),
		"trigger": string(trigger),
	}
	maps.Copy(data, extra)
	return data
}

// PromptRoundData is the payload for EventTypePromptRound events.
// It records one agent-session round: the thread that drove the change,
// the round counter, the old and new prompt text, and whether the agent
// should be resumed immediately after the update.
type PromptRoundData struct {
	ThreadID   string `json:"thread_id"`
	Round      int    `json:"round"`
	PrevPrompt string `json:"prev_prompt"`
	NewPrompt  string `json:"new_prompt"`
	ResumeHint bool   `json:"resume_hint"`
}

// NewPromptRoundEvent constructs a PromptRoundData payload. ResumeHint
// defaults to false; set it to true when the caller intends to immediately
// resume the task after the prompt change.
func NewPromptRoundEvent(threadID string, round int, prevPrompt, newPrompt string, resumeHint bool) PromptRoundData {
	return PromptRoundData{
		ThreadID:   threadID,
		Round:      round,
		PrevPrompt: prevPrompt,
		NewPrompt:  newPrompt,
		ResumeHint: resumeHint,
	}
}

// PromptRoundRevertData is the payload for EventTypePromptRoundRevert events.
// It records which thread issued the revert and which round was undone.
type PromptRoundRevertData struct {
	ThreadID      string `json:"thread_id"`
	RevertedRound int    `json:"reverted_round"`
}

// NewPromptRoundRevertEvent constructs a PromptRoundRevertData payload.
func NewPromptRoundRevertEvent(threadID string, revertedRound int) PromptRoundRevertData {
	return PromptRoundRevertData{
		ThreadID:      threadID,
		RevertedRound: revertedRound,
	}
}

// SpanData holds metadata for a span_start or span_end event.
// Phase identifies the execution phase (e.g. "worktree_setup", "agent_turn",
// "container_run", "commit"). Label allows differentiating multiple spans of
// the same phase (e.g. "agent_turn_1", "agent_turn_2").
type SpanData struct {
	Phase string `json:"phase"`
	Label string `json:"label"`
}

// TaskEvent is a single event in a task's audit trail (event sourcing).
//
//ts:export
type TaskEvent struct {
	ID        int64          `json:"id"`
	TaskID    uuid.UUID      `json:"task_id"`
	EventType EventType      `json:"event_type"`
	Data      jsontext.Value `json:"data"`
	CreatedAt time.Time      `json:"created_at"`

	// ActorSub is the principal ID (JWT `sub`) of the caller who caused
	// this event. Empty for events written on anonymous calls, by the
	// runner's background goroutines (see ActorType "system"), or on
	// pre-Phase-2 records deserialized from disk. Populated by
	// InsertEvent when the context carries a resolved principal.
	ActorSub string `json:"actor_sub,omitempty"`

	// ActorType categorizes who caused the event. Values: "user" (a
	// signed-in human), "service" (a service account JWT), "apikey" (a
	// request gated only by WALLFACER_SERVER_API_KEY), "system" (the
	// runner / a background goroutine with no request context), or
	// empty (legacy / anonymous local deployment).
	ActorType string `json:"actor_type,omitempty"`
}
