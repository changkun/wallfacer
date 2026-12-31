// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package runnertest has a stand-in for the runner, for the tests of packages
// that use one.
package runnertest

import (
	"context"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/account"
	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/atwork"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/flow"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/look"
	"latere.ai/x/wallfacer/internal/pkg/bell"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// MockRunner is a lightweight test double that implements [runner.Interface]. It records
// calls to the most useful methods so tests can assert that handlers triggered
// the expected side-effects (e.g. RunBackground, StopAgents). All other
// methods are no-ops that return safe zero values.
type MockRunner struct {
	mu sync.Mutex

	// Configuration fields — set these before calling NewHandler.
	EnvFilePath string
	AgentLimit  int              // what MaxAgents returns
	Backend     executor.Backend // starts the agents of the chats
	HookLive    *livelog.Log     // what the hook prints that runs

	// Recorded call arguments (mutex-protected for race-safety).
	RunBackgroundCalls    []uuid.UUID
	Reviews               []hooks.Method
	StopAgentsCalls       []uuid.UUID
	CleanupWorktreesCalls []uuid.UUID
	GenerateTitleCalls    []uuid.UUID
	LandCalls             []uuid.UUID
	TakeOutCalls          []uuid.UUID
	SettleCalls           []string
	SyncCalls             []runner.BranchSync
	held                  map[string]int
	previews              *preview.Previews
	defined               bell.Bell
	atWork                *atwork.Agents

	// GenerateCommitMessageFn lets tests stub the task-free commit-message
	// generator. When nil the method returns an empty string and a nil
	// error so callers fall back to their deterministic path.
	GenerateCommitMessageFn func(ctx context.Context, job runner.Job, data prompts.CommitData) (string, error)

	// TakenBack and TakeBackErr are what TakeBack answers.
	TakenBack   runner.TakenBack
	TakeBackErr error

	// On is what Computer answers; no program is on the zero one.
	On harness.Computer
	// Only are the accounts that may read the code in a folder; Computer then has no others.
	Only map[string][]account.ID
	// OfOrganization are the IDs of the workspaces that belong to an organization.
	OfOrganization []string
	// ReadBy has the folders whose code the agents outside of tasks were told that they read.
	ReadBy [][]string

	// What HandOver and TakeUp answer, and what TakeUp and DropBranch were asked.
	Handed      map[string]teamboard.Work
	HandOverErr error
	Lost        []string
	TakenUp     []map[string]teamboard.Work
	Dropped     []string

	// TakeOverErr is what TakeOver and TakeUp fail with.
	TakeOverErr error

	// HoldErr is what HoldRepository fails with.
	HoldErr error

	// FilesErr is what the methods about the files of a task fail with, and Disk what DiskUse
	// answers.
	FilesErr error
	Disk     []runner.TaskFiles

	// FilesStay is why the files of a task are not put away, and PutAway the tasks whose are.
	FilesStay map[uuid.UUID]error
	PutAway   []uuid.UUID

	// MakeReadyFn answers MakeReady when it is set.
	MakeReadyFn func(taskID uuid.UUID, repeat bool, beside io.Writer) error

	// Syncs has the folders for which Syncing answers with true. SyncBranch answers with Synced
	// and SyncErr, and begins the task for Conflict before.
	Syncs    map[string]bool
	Synced   runner.Synced
	SyncErr  error
	Conflict *runner.SyncWork

	// Questions has what Question answers, by folder.
	Questions map[string]*runner.Question

	// Files has what HookFiles answers, by folder, HeldTasks the tasks for which HooksHold is
	// true, and HeldNew what NewWorkHeld answers.
	Files     map[string][]*hookfile.File
	HeldTasks map[uuid.UUID]bool
	HeldNew   *hookfile.File

	// FilesAt are what HookFiles answers besides for a commit. Again are the runs that were to
	// run again once work was with others, and Releases the folder and the tag of each release
	// that hooks follow. AfterErr is what these and MayRelease fail with, ReleasedErr is that
	// of Released.
	FilesAt     map[string]*hookfile.File
	Again       []store.HookRun
	Releases    []string
	AfterErr    error
	ReleasedErr error
	wentOn      []uuid.UUID

	// Looks has what ToLookAt answers, by task, and LooksErr what it fails with.
	Looks    map[uuid.UUID][]look.File
	LooksErr error

	// AssessDriftFn lets tests stub the drift-assessment agent call.
	AssessDriftFn func(ctx context.Context, in spec.DriftTestInput) (spec.DriftVerdict, error)

	// CheckAccountFn answers CheckAccount when it is set.
	CheckAccountFn func(ctx context.Context, account account.ID, with envconfig.Settings, prompt string) (runner.AccountCheck, error)

	// AnswerFn answers Answer when it is set.
	AnswerFn func(ctx context.Context, turn runner.AnswerTurn) (string, error)

	// GenerateAgentSessionTitleFn lets tests stub the task-free agent-session
	// thread title generation. When nil, the method returns ("", nil).
	GenerateAgentSessionTitleFn func(ctx context.Context, job runner.Job, firstUserMessage string) (string, error)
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
func (m *MockRunner) RunBackground(taskID uuid.UUID) {
	m.mu.Lock()
	m.RunBackgroundCalls = append(m.RunBackgroundCalls, taskID)
	m.mu.Unlock()
}

// HooksBackground records the hooks as a run, too.
func (m *MockRunner) HooksBackground(taskID uuid.UUID, _ string) { m.RunBackground(taskID) }

// ReviewBackground records the review as a run, too.
func (m *MockRunner) ReviewBackground(taskID uuid.UUID, method hooks.Method) {
	m.mu.Lock()
	m.Reviews = append(m.Reviews, method)
	m.mu.Unlock()
	m.RunBackground(taskID)
}

// HookFiles returns the Files of a folder, and the FilesAt the commits.
func (m *MockRunner) HookFiles(_ context.Context, _, folder string, commits ...string) ([]*hookfile.File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all := slices.Clone(m.Files[folder])
	for _, commit := range commits {
		if file := m.FilesAt[commit]; file != nil {
			all = append(all, file)
		}
	}
	return all, nil
}

// GoOnAfterLanding records the task for TakeWentOn.
func (m *MockRunner) GoOnAfterLanding(taskID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.wentOn = append(m.wentOn, taskID)
	return nil
}

// TakeWentOn returns the tasks of GoOnAfterLanding since the last time.
func (m *MockRunner) TakeWentOn() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	taken := m.wentOn
	m.wentOn = nil
	return taken
}

// RunAgainAfterLanding records the run in Again, or fails with AfterErr.
func (m *MockRunner) RunAgainAfterLanding(_ context.Context, _ uuid.UUID, run store.HookRun) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.AfterErr == nil {
		m.Again = append(m.Again, run)
	}
	return m.AfterErr
}

// RunAgainAfterRelease is RunAgainAfterLanding for a release.
func (m *MockRunner) RunAgainAfterRelease(ctx context.Context, _ string, run store.HookRun) error {
	return m.RunAgainAfterLanding(ctx, uuid.Nil, run)
}

// MayRelease fails with AfterErr.
func (m *MockRunner) MayRelease(context.Context, string, string, string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.AfterErr
}

// Released records the release in Releases, or fails with ReleasedErr.
func (m *MockRunner) Released(_ context.Context, _, folder, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ReleasedErr == nil {
		m.Releases = append(m.Releases, folder+" "+version)
	}
	return m.ReleasedErr
}

// HooksHold looks in HeldTasks.
func (m *MockRunner) HooksHold(_ context.Context, task *store.Task) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.HeldTasks[task.ID], nil
}

// NewWorkHeld returns HeldNew.
func (m *MockRunner) NewWorkHeld(context.Context, string) (*hookfile.File, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.HeldNew, nil
}

// HoldHooks sets HeldTasks and HeldNew while the server works.
func (m *MockRunner) HoldHooks(tasks map[uuid.UUID]bool, starts *hookfile.File) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.HeldTasks, m.HeldNew = tasks, starts
}

// HookReader reads HookLive, whichever run is asked for.
func (m *MockRunner) HookReader(string) *livelog.Reader {
	if m.HookLive == nil {
		return nil
	}
	return m.HookLive.NewReader()
}

// Land records the call. The task stays as it is.
func (m *MockRunner) Land(taskID uuid.UUID) {
	m.mu.Lock()
	m.LandCalls = append(m.LandCalls, taskID)
	m.mu.Unlock()
}

// Landing returns a race-safe snapshot of the Land call IDs.
func (m *MockRunner) Landing() []uuid.UUID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.LandCalls)
}

// TakeOut records the call.
func (m *MockRunner) TakeOut(_ context.Context, taskID uuid.UUID) error {
	m.mu.Lock()
	m.TakeOutCalls = append(m.TakeOutCalls, taskID)
	m.mu.Unlock()
	return nil
}

// Question answers from Questions.
func (m *MockRunner) Question(_ context.Context, folder string) *runner.Question {
	return m.Questions[folder]
}

// Settle records the call.
func (m *MockRunner) Settle(_ context.Context, s runner.BranchSync) (runner.Synced, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.SettleCalls = append(m.SettleCalls, s.Folder)
	return runner.Synced{}, nil
}

// SyncBranch records the call and answers with what it was given.
func (m *MockRunner) SyncBranch(ctx context.Context, s runner.BranchSync) (runner.Synced, error) {
	m.mu.Lock()
	m.SyncCalls = append(m.SyncCalls, s)
	m.mu.Unlock()
	if m.Conflict != nil && m.SyncErr == nil {
		return m.Synced, s.Begin(ctx, *m.Conflict)
	}
	return m.Synced, m.SyncErr
}

// Syncing answers from Syncs.
func (m *MockRunner) Syncing(_ context.Context, folder string) bool { return m.Syncs[folder] }

// ToLookAt answers from Looks.
func (m *MockRunner) ToLookAt(_ context.Context, task *store.Task) ([]look.File, error) {
	if task == nil {
		return nil, m.LooksErr
	}
	return m.Looks[task.ID], m.LooksErr
}

// TakeBack answers with what it was given.
func (m *MockRunner) TakeBack(context.Context, uuid.UUID, *store.Task) (runner.TakenBack, error) {
	return m.TakenBack, m.TakeBackErr
}

// TakeOver answers with a worktree that is not there.
func (m *MockRunner) TakeOver(_ context.Context, id uuid.UUID, folder, target string, pull github.Pull) (store.Work, error) {
	return store.Work{
		Branch: "task/" + id.String()[:8], Worktrees: map[string]string{folder: "/worktrees/" + id.String()}, Targets: map[string]string{folder: target},
		Pulls: map[string]store.PullRef{folder: {ID: pull.ID, Number: pull.Number, URL: pull.URL, Branch: pull.Branch}},
	}, m.TakeOverErr
}

// HandOver answers with Handed.
func (m *MockRunner) HandOver(context.Context, *store.Task) (map[string]teamboard.Work, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Handed, m.HandOverErr
}

// TakeUp answers with worktrees that are not there, and keeps its calls.
func (m *MockRunner) TakeUp(_ context.Context, id uuid.UUID, folders []string, handed map[string]teamboard.Work) (work store.Work, lost []string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.TakenUp = append(m.TakenUp, handed)
	work = store.Work{Branch: "task/" + id.String()[:8], Worktrees: map[string]string{}}
	for _, folder := range folders {
		work.Worktrees[folder] = "/worktrees/" + id.String()
	}
	return work, m.Lost, m.TakeOverErr
}

// DropBranch keeps the branch in Dropped.
func (m *MockRunner) DropBranch(_ context.Context, _ string, w teamboard.Work) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Dropped = append(m.Dropped, w.Branch)
}

// HoldRepository holds the folder until release is called, or fails with HoldErr.
func (m *MockRunner) HoldRepository(_ context.Context, folder string) (release func(), err error) {
	if m.HoldErr != nil {
		return nil, m.HoldErr
	}
	m.setHeld(folder, 1)
	return sync.OnceFunc(func() { m.setHeld(folder, -1) }), nil
}

func (m *MockRunner) setHeld(folder string, by int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.held == nil {
		m.held = map[string]int{}
	}
	m.held[folder] += by
}

// IsHeld reports whether somebody holds the folder now.
func (m *MockRunner) IsHeld(folder string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.held[folder] > 0
}

// SyncWorktreesBackground is a no-op mock.
func (m *MockRunner) SyncWorktreesBackground(_ uuid.UUID, _ store.TaskStatus, _ ...func()) {
}

// UseFiles notes that somebody works with the files of the task until release is called, or
// fails with FilesErr.
func (m *MockRunner) UseFiles(task *store.Task) (release func(), err error) {
	if m.FilesErr != nil {
		return nil, m.FilesErr
	}
	folder := task.ID.String()
	m.setHeld(folder, 1)
	return sync.OnceFunc(func() { m.setHeld(folder, -1) }), nil
}

// MakeReady is MakeReadyFn, or finds that everything is ready.
func (m *MockRunner) MakeReady(_ context.Context, taskID uuid.UUID, repeat bool, beside io.Writer) error {
	if m.MakeReadyFn == nil {
		return nil
	}
	return m.MakeReadyFn(taskID, repeat, beside)
}

// PutFilesAway answers with what FilesStay has for the task, or puts it into PutAway.
func (m *MockRunner) PutFilesAway(_ context.Context, taskID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.FilesStay[taskID]; err != nil {
		return err
	}
	m.PutAway = append(m.PutAway, taskID)
	return nil
}

// DiskUse answers with Disk.
func (m *MockRunner) DiskUse(context.Context) (known []runner.TaskFiles, others int64, err error) {
	return m.Disk, 0, m.FilesErr
}

// CleanupWorktrees records the call for later assertions.
func (m *MockRunner) CleanupWorktrees(taskID uuid.UUID, _ map[string]string, _ string) {
	m.mu.Lock()
	m.CleanupWorktreesCalls = append(m.CleanupWorktreesCalls, taskID)
	m.mu.Unlock()
}

// ListProcesses returns an empty list.
func (m *MockRunner) ListProcesses() ([]executor.Process, error) { return nil, nil }

// BoardForChat names the project in place of the tasks.
func (m *MockRunner) BoardForChat(_ context.Context, _, project string) ([]byte, error) {
	return []byte(`{"project":"` + project + `"}`), nil
}

// TaskLogReader returns nil in the mock (no live logs).
func (m *MockRunner) TaskLogReader(_ uuid.UUID) *livelog.Reader { return nil }

// TaskEventsReader returns nil in the mock (no live logs).
func (m *MockRunner) TaskEventsReader(_ uuid.UUID) *livelog.Reader { return nil }

// StopAgents records the call.
func (m *MockRunner) StopAgents(taskID uuid.UUID) {
	m.mu.Lock()
	m.StopAgentsCalls = append(m.StopAgentsCalls, taskID)
	m.mu.Unlock()
}

// Previews returns real ones. A test that starts one closes them.
func (m *MockRunner) Previews() *preview.Previews {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.previews == nil {
		m.previews = preview.New()
	}
	return m.previews
}

// AtWork returns a list on which a test puts agents.
func (m *MockRunner) AtWork() *atwork.Agents {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.atWork == nil {
		m.atWork = atwork.New()
	}
	return m.atWork
}

// MaxAgents returns AgentLimit.
func (m *MockRunner) MaxAgents() int { return m.AgentLimit }

// SandboxBackend returns Backend.
func (m *MockRunner) SandboxBackend() executor.Backend { return m.Backend }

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

// Programs are the places of programs that are on this computer and that no test starts:
// those of the harnesses, and of all of them when none is named.
func Programs(ids ...harness.ID) harness.Binaries {
	self, err := os.Executable()
	if err != nil {
		panic(err)
	}
	if len(ids) == 0 {
		ids = harness.All()
	}
	places := harness.Binaries{}
	for _, id := range ids {
		places[id] = self
	}
	return places
}

// Ready is a computer that has every program and a key for each account.
func Ready() harness.Computer {
	keys := map[account.ID]bool{}
	for _, p := range harness.Providers() {
		keys[p.Account] = true
	}
	return harness.Computer{Binaries: Programs(), Keys: keys}
}

// Computer returns On.
func (m *MockRunner) Computer(in string, folders ...string) harness.Computer {
	c := m.On
	c.OfOrganization = slices.Contains(m.OfOrganization, in)
	for _, folder := range folders {
		c.Only = append(c.Only, m.Only[folder]...)
	}
	return c
}

func (m *MockRunner) reads(folders ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ReadBy = append(m.ReadBy, folders)
}

// Reading returns a race-safe snapshot of ReadBy.
func (m *MockRunner) Reading() [][]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.ReadBy)
}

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
func (m *MockRunner) GenerateCommitMessage(ctx context.Context, job runner.Job, data prompts.CommitData) (string, error) {
	m.reads(job.Folders...)
	if m.GenerateCommitMessageFn != nil {
		return m.GenerateCommitMessageFn(ctx, job, data)
	}
	return "", nil
}

// AssessDrift delegates to AssessDriftFn when set; the default returns a zero
// verdict and nil error so tests that don't exercise drift stay simple.
func (m *MockRunner) AssessDrift(ctx context.Context, in spec.DriftTestInput) (spec.DriftVerdict, error) {
	m.reads(in.Folder)
	if m.AssessDriftFn != nil {
		return m.AssessDriftFn(ctx, in)
	}
	return spec.DriftVerdict{}, nil
}

// CheckAccount delegates to CheckAccountFn when set; otherwise every account works.
func (m *MockRunner) CheckAccount(ctx context.Context, account account.ID, with envconfig.Settings, prompt string) (runner.AccountCheck, error) {
	if m.CheckAccountFn != nil {
		return m.CheckAccountFn(ctx, account, with, prompt)
	}
	return runner.AccountCheck{Answer: "PASS", Verdict: hooks.Passed}, nil
}

// Answer delegates to AnswerFn when set; otherwise the agent says nothing.
func (m *MockRunner) Answer(ctx context.Context, turn runner.AnswerTurn) (string, error) {
	m.reads(turn.Folders...)
	m.mu.Lock()
	answer := m.AnswerFn
	m.mu.Unlock()
	if answer != nil {
		return answer(ctx, turn)
	}
	return "", nil
}

// AnswerFrom replaces AnswerFn while the server may be asking.
func (m *MockRunner) AnswerFrom(answer func(ctx context.Context, turn runner.AnswerTurn) (string, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.AnswerFn = answer
}

// GenerateAgentSessionTitle delegates to GenerateAgentSessionTitleFn when
// set; the default returns ("", nil) so callers skip the rename.
func (m *MockRunner) GenerateAgentSessionTitle(ctx context.Context, job runner.Job, firstUserMessage string) (string, error) {
	m.reads(job.Folders...)
	if m.GenerateAgentSessionTitleFn != nil {
		return m.GenerateAgentSessionTitleFn(ctx, job, firstUserMessage)
	}
	return "", nil
}

// AgentsRegistry returns the built-in catalog. Sufficient for handler
// tests that need slug lookups without hitting the disk.
func (m *MockRunner) AgentsRegistry() *agents.Registry { return agents.NewBuiltinRegistry() }

// AgentsDir returns an empty string. Handler tests that exercise the
// write path set this via a concrete Runner instead of the mock.
func (m *MockRunner) AgentsDir() string { return "" }

// ReloadAgents only tells that there are other agents.
func (m *MockRunner) ReloadAgents() error {
	m.defined.Ring()
	return nil
}

// FlowsRegistry returns the built-in flow catalog. Mirrors
// AgentsRegistry for symmetry with the concrete Runner.
func (m *MockRunner) FlowsRegistry() *flow.Registry { return flow.NewBuiltinRegistry() }

// FlowsDir returns an empty string on the mock.
func (m *MockRunner) FlowsDir() string { return "" }

// ReloadFlows only tells that there are other flows.
func (m *MockRunner) ReloadFlows() error {
	m.defined.Ring()
	return nil
}

// WatchDefinitions tells of both.
func (m *MockRunner) WatchDefinitions() (changed <-chan struct{}, stop func()) {
	return m.defined.Watch()
}
