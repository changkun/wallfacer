// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"io"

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
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/preview"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// Interface is the set of methods on *Runner that internal/core and internal/handler call. Tests
// put a stand-in from runnertest in its place, which starts no agent.
type Interface interface {
	// Task execution.
	RunBackground(taskID uuid.UUID)
	HooksBackground(taskID uuid.UUID, again string)
	ReviewBackground(taskID uuid.UUID, method hooks.Method)
	HookReader(run string) *livelog.Reader
	HookFiles(ctx context.Context, key, folder string, commits ...string) ([]*hookfile.File, error)
	HooksHold(ctx context.Context, task *store.Task) (bool, error)
	NewWorkHeld(ctx context.Context, key string) (*hookfile.File, error)

	// Hooks once the work is with others.
	GoOnAfterLanding(taskID uuid.UUID) error
	RunAgainAfterLanding(ctx context.Context, taskID uuid.UUID, run store.HookRun) error
	MayRelease(ctx context.Context, key, folder, commit string) error
	Released(ctx context.Context, key, folder, version string) error
	RunAgainAfterRelease(ctx context.Context, key string, run store.HookRun) error

	SyncWorktreesBackground(taskID uuid.UUID, prevStatus store.TaskStatus, onDone ...func())

	// What the agent of a chat sees of the board.
	BoardForChat(ctx context.Context, key, project string) ([]byte, error)

	// Previews are the apps that run in the working copies and in the folders. Those of
	// a task end before its copies are deleted.
	Previews() *preview.Previews

	// Accepted work.
	Land(taskID uuid.UUID)
	TakeOut(ctx context.Context, taskID uuid.UUID) error
	Question(ctx context.Context, folder string) *Question
	Settle(ctx context.Context, s BranchSync) (Synced, error)
	SyncBranch(ctx context.Context, s BranchSync) (Synced, error)
	Syncing(ctx context.Context, folder string) bool
	ToLookAt(ctx context.Context, task *store.Task) ([]look.File, error)
	TakeBack(ctx context.Context, id uuid.UUID, task *store.Task) (TakenBack, error)
	TakeOver(ctx context.Context, id uuid.UUID, folder, target string, pull github.Pull) (store.Work, error)
	HandOver(ctx context.Context, task *store.Task) (map[string]teamboard.Work, error)
	TakeUp(ctx context.Context, id uuid.UUID, folders []string, handed map[string]teamboard.Work) (work store.Work, lost []string, err error)
	DropBranch(ctx context.Context, folder string, w teamboard.Work)
	HoldRepository(ctx context.Context, folder string) (release func(), err error)

	// Worktree management.
	UseFiles(task *store.Task) (release func(), err error)
	MakeReady(ctx context.Context, taskID uuid.UUID, repeat bool, beside io.Writer) error
	PutFilesAway(ctx context.Context, taskID uuid.UUID) error
	DiskUse(ctx context.Context) (known []TaskFiles, others int64, err error)
	CleanupWorktrees(taskID uuid.UUID, worktreePaths map[string]string, branchName string)

	// The agents that run.
	ListProcesses() ([]executor.Process, error)
	TaskLogReader(taskID uuid.UUID) *livelog.Reader
	TaskEventsReader(taskID uuid.UUID) *livelog.Reader
	StopAgents(taskID uuid.UUID)
	MaxAgents() int

	// SandboxBackend starts the agents of the chats, which are about no task.
	SandboxBackend() executor.Backend

	// AtWork are the agents that work.
	AtWork() *atwork.Agents

	// The circuit breaker of launches.
	LaunchBreakerAllow() bool
	LaunchBreakerOpen() bool
	LaunchBreakerState() string
	LaunchBreakerFailures() int

	// Background goroutine tracking.
	PendingGoroutines() []string

	// Title & oversight generation.
	GenerateTitleBackground(taskID uuid.UUID, prompt string)
	GenerateOversightBackground(taskID uuid.UUID)

	// GenerateCommitMessage has an agent write the message for a change that no task has made.
	GenerateCommitMessage(ctx context.Context, job Job, data prompts.CommitData) (string, error)

	// AssessDrift has an agent compare a spec with the changes of the task that built it.
	AssessDrift(ctx context.Context, in spec.DriftTestInput) (spec.DriftVerdict, error)

	// CheckAccount asks an agent of an account one question, with these
	// settings, to see whether the harness works. It belongs to no task.
	CheckAccount(ctx context.Context, account account.ID, with envconfig.Settings, prompt string) (AccountCheck, error)

	// Answer has an agent without tools answer a question, which may hold the text of people
	// whom nobody knows.
	Answer(ctx context.Context, turn AnswerTurn) (string, error)

	// GenerateAgentSessionTitle has an agent write the title of a chat after its first message.
	GenerateAgentSessionTitle(ctx context.Context, job Job, firstUserMessage string) (string, error)

	// Computer returns what decides which models agents can use, as the settings are now. For work
	// in a workspace, by its ID, it knows whose work that is, and for work in some folders it has
	// only the accounts that the organization lets read them.
	Computer(in string, folders ...string) harness.Computer

	// Configuration accessors.
	EnvFile() string
	Prompts() *prompts.Manager

	// Agents catalog accessors (merged built-in + user-authored).
	AgentsRegistry() *agents.Registry
	AgentsDir() string
	ReloadAgents() error

	// Flows catalog accessors (merged built-in + user-authored).
	FlowsRegistry() *flow.Registry
	FlowsDir() string
	ReloadFlows() error

	// WatchDefinitions tells of every change of both catalogs, also of a file that
	// somebody has edited.
	WatchDefinitions() (changed <-chan struct{}, stop func())
}

// compile-time assertion: *Runner satisfies Interface.
var _ Interface = (*Runner)(nil)
