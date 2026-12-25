// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package runnertest has a stand-in for the runner, for the tests of packages
// that use one.
package runnertest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// MockRunner is a lightweight test double that implements [runner.Interface]. It records
// calls to the most useful methods so tests can assert that handlers triggered
// the expected side-effects (e.g. RunBackground, StopAgents). All other
// methods are no-ops that return safe zero values.
type MockRunner struct {
	mu sync.Mutex

	// Configuration fields — set these before calling NewHandler.
	EnvFilePath string
	WtDir       string
	CodexPath   string

	// WorkspaceMgr, when set, is returned by WorkspaceManager so integration
	// tests can drive a real (switchable) workspace manager through the handler
	// instead of the static fallback NewHandler builds when this is nil.
	WorkspaceMgr *workspace.Manager

	// Recorded call arguments (mutex-protected for race-safety).
	RunBackgroundCalls          []uuid.UUID
	StopAgentsCalls             []uuid.UUID
	CleanupWorktreesCalls       []uuid.UUID
	GenerateTitleCalls          []uuid.UUID
	MaybeAutoPushWorkspaceCalls []string
	CommitCalls                 []uuid.UUID

	// GenerateCommitMessageFn lets tests stub the task-free commit-message
	// generator. When nil the method returns an empty string and a nil
	// error so callers fall back to their deterministic path.
	GenerateCommitMessageFn func(ctx context.Context, data prompts.CommitData) (string, error)

	// AssessDriftFn lets tests stub the drift-assessment agent call.
	AssessDriftFn func(ctx context.Context, specBody string, affects, changedFiles []string, diff string) (spec.DriftVerdict, error)

	// CheckHarnessFn answers CheckHarness when it is set.
	CheckHarnessFn func(ctx context.Context, sb harness.ID, envFile, prompt string) (runner.HarnessCheck, error)

	// RunCriticRoundFn lets tests stub review critic invocations and assert the
	// working directory the critic is run in.
	RunCriticRoundFn func(ctx context.Context, prompt string, sb harness.ID, cwd string, deadline time.Duration) (runner.CriticRoundResult, error)

	// GenerateAgentSessionTitleFn lets tests stub the task-free agent-session
	// thread title generation. When nil, the method returns ("", nil).
	GenerateAgentSessionTitleFn func(ctx context.Context, firstUserMessage string) (string, error)
}

// compile-time assertion.
var _ runner.Interface = (*MockRunner)(nil)

// RunCalls returns a race-safe snapshot of the RunBackground call IDs.
func (m *MockRunner) RunCalls() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.RunBackgroundCalls)
}

// KillCalls returns a race-safe snapshot of the StopAgents call IDs.
func (m *MockRunner) KillCalls() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.StopAgentsCalls)
}

// RunBackground records the call and returns immediately.
func (m *MockRunner) RunBackground(taskID uuid.UUID, _, _ string, _ bool) {
	m.mu.Lock()
	m.RunBackgroundCalls = append(m.RunBackgroundCalls, taskID)
	m.mu.Unlock()
}

// Commit records the call and returns nil.
func (m *MockRunner) Commit(taskID uuid.UUID, _ string) error {
	m.mu.Lock()
	m.CommitCalls = append(m.CommitCalls, taskID)
	m.mu.Unlock()
	return nil
}

// CommitCallsSnapshot returns a race-safe snapshot of the Commit call IDs.
func (m *MockRunner) CommitCallsSnapshot() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.CommitCalls)
}

// SyncWorktreesBackground is a no-op mock.
func (m *MockRunner) SyncWorktreesBackground(_ uuid.UUID, _ string, _ store.TaskStatus, _ ...func()) {
}

// EnsureTaskWorktrees returns the provided worktrees unchanged.
func (m *MockRunner) EnsureTaskWorktrees(_ uuid.UUID, existing map[string]string, branchName string) (map[string]string, string, error) {
	return existing, branchName, nil
}

// CleanupWorktrees records the call for later assertions.
func (m *MockRunner) CleanupWorktrees(taskID uuid.UUID, _ map[string]string, _ string) {
	m.mu.Lock()
	m.CleanupWorktreesCalls = append(m.CleanupWorktreesCalls, taskID)
	m.mu.Unlock()
}

// CollectWorktrees is a no-op mock.
func (m *MockRunner) CollectWorktrees() {}

// ListProcesses returns an empty list.
func (m *MockRunner) ListProcesses() ([]executor.Process, error) { return nil, nil }

// TaskLogReader returns nil in the mock (no live logs).
func (m *MockRunner) TaskLogReader(_ uuid.UUID) *livelog.Reader { return nil }

// StopAgents records the call.
func (m *MockRunner) StopAgents(taskID uuid.UUID) {
	m.mu.Lock()
	m.StopAgentsCalls = append(m.StopAgentsCalls, taskID)
	m.mu.Unlock()
}

// LaunchBreakerAllow always returns true in the mock.
func (m *MockRunner) LaunchBreakerAllow() bool { return true }

// LaunchBreakerOpen always returns false in the mock.
func (m *MockRunner) LaunchBreakerOpen() bool { return false }

// LaunchBreakerState returns the circuit breaker state.
func (m *MockRunner) LaunchBreakerState() string { return "closed" }

// LaunchBreakerFailures returns the failure count.
func (m *MockRunner) LaunchBreakerFailures() int { return 0 }

// PendingGoroutines returns nil in the mock.
func (m *MockRunner) PendingGoroutines() []string { return nil }

// GenerateTitleBackground records a title-generation call.
func (m *MockRunner) GenerateTitleBackground(taskID uuid.UUID, _ string) {
	m.mu.Lock()
	m.GenerateTitleCalls = append(m.GenerateTitleCalls, taskID)
	m.mu.Unlock()
}

// GenerateOversightBackground is a no-op in the mock.
func (m *MockRunner) GenerateOversightBackground(_ uuid.UUID) {}

// GenerateBoardManifest returns an empty manifest in the mock.
func (m *MockRunner) GenerateBoardManifest(_ context.Context, _ uuid.UUID, _ bool) (*runner.BoardManifest, error) {
	return &runner.BoardManifest{}, nil
}

// HostCodexAuthStatus returns false in the mock.
func (m *MockRunner) HostCodexAuthStatus(_ time.Time) (bool, string) { return false, "" }

// CodexAuthPath returns the configured codex auth path.
func (m *MockRunner) CodexAuthPath() string { return m.CodexPath }

// ShutdownCtx returns a background context in the mock.
func (m *MockRunner) ShutdownCtx() context.Context { return context.Background() }

// WorktreesDir returns the configured worktrees directory.
func (m *MockRunner) WorktreesDir() string { return m.WtDir }

// TmpDir returns no folder, which means the one of the system.
func (m *MockRunner) TmpDir() string { return "" }

// EnvFile returns the configured env file path.
func (m *MockRunner) EnvFile() string { return m.EnvFilePath }

// Prompts returns a default prompts manager (empty overrides dir) so tests
// that construct a Handler with a MockRunner don't panic calling
// h.runner.Prompts().PromptsDir(). Override via m.PromptsFn if a test needs
// a specific manager.
func (m *MockRunner) Prompts() *prompts.Manager { return prompts.NewManager("") }

// GenerateCommitMessage delegates to GenerateCommitMessageFn when set; the
// default returns ("", nil) so callers hit their deterministic fallback
// path without signaling an error.
func (m *MockRunner) GenerateCommitMessage(ctx context.Context, data prompts.CommitData) (string, error) {
	if m.GenerateCommitMessageFn != nil {
		return m.GenerateCommitMessageFn(ctx, data)
	}
	return "", nil
}

// AssessDrift delegates to AssessDriftFn when set; the default returns a zero
// verdict and nil error so tests that don't exercise drift stay simple.
func (m *MockRunner) AssessDrift(ctx context.Context, specBody string, affects, changedFiles []string, diff string) (spec.DriftVerdict, error) {
	if m.AssessDriftFn != nil {
		return m.AssessDriftFn(ctx, specBody, affects, changedFiles, diff)
	}
	return spec.DriftVerdict{}, nil
}

// RunCriticRound delegates to RunCriticRoundFn when set; otherwise it returns
// a zero result so callers that do not exercise the critic path are unaffected.
func (m *MockRunner) RunCriticRound(ctx context.Context, prompt string, sb harness.ID, cwd string, deadline time.Duration) (runner.CriticRoundResult, error) {
	if m.RunCriticRoundFn != nil {
		return m.RunCriticRoundFn(ctx, prompt, sb, cwd, deadline)
	}
	return runner.CriticRoundResult{}, nil
}

// CheckHarness delegates to CheckHarnessFn when set; otherwise every harness works.
func (m *MockRunner) CheckHarness(ctx context.Context, sb harness.ID, envFile, prompt string) (runner.HarnessCheck, error) {
	if m.CheckHarnessFn != nil {
		return m.CheckHarnessFn(ctx, sb, envFile, prompt)
	}
	return runner.HarnessCheck{Answer: "PASS", Verdict: "pass"}, nil
}

// GenerateAgentSessionTitle delegates to GenerateAgentSessionTitleFn when
// set; the default returns ("", nil) so callers skip the rename.
func (m *MockRunner) GenerateAgentSessionTitle(ctx context.Context, firstUserMessage string) (string, error) {
	if m.GenerateAgentSessionTitleFn != nil {
		return m.GenerateAgentSessionTitleFn(ctx, firstUserMessage)
	}
	return "", nil
}

// MaybeAutoPushWorkspace records the workspace path for later inspection by tests.
func (m *MockRunner) MaybeAutoPushWorkspace(_ context.Context, ws string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.MaybeAutoPushWorkspaceCalls = append(m.MaybeAutoPushWorkspaceCalls, ws)
}

// AutoPushWorkspaceCalls returns a race-safe snapshot of the workspaces passed to MaybeAutoPushWorkspace.
func (m *MockRunner) AutoPushWorkspaceCalls() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.MaybeAutoPushWorkspaceCalls)
}

// WorkspaceManager returns the injected manager (or nil, the default, which
// makes NewHandler fall back to a static manager).
func (m *MockRunner) WorkspaceManager() *workspace.Manager { return m.WorkspaceMgr }

// AgentsRegistry returns the built-in catalog. Sufficient for handler
// tests that need slug lookups without hitting the disk.
func (m *MockRunner) AgentsRegistry() *agents.Registry { return agents.NewBuiltinRegistry() }

// AgentsDir returns an empty string. Handler tests that exercise the
// write path set this via a concrete Runner instead of the mock.
func (m *MockRunner) AgentsDir() string { return "" }

// ReloadAgents is a no-op on the mock.
func (m *MockRunner) ReloadAgents() error { return nil }

// FlowsRegistry returns the built-in flow catalog. Mirrors
// AgentsRegistry for symmetry with the concrete Runner.
func (m *MockRunner) FlowsRegistry() *flow.Registry { return flow.NewBuiltinRegistry() }

// FlowsDir returns an empty string on the mock.
func (m *MockRunner) FlowsDir() string { return "" }

// ReloadFlows is a no-op on the mock.
func (m *MockRunner) ReloadFlows() error { return nil }
