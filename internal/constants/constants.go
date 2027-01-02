// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package constants

import "time"

// ---------------------------------------------------------------------------
// Timeouts
// ---------------------------------------------------------------------------

// AgentSilence is how long an agent may print nothing. One that hangs would keep its task
// in progress for good. A build or a test that an agent waits for is over long before.
const AgentSilence = 2 * time.Hour

// TitleAgentTimeout bounds the background title-generation agent. Short
// because the agent is headless and only needs to emit a 2–5 word summary.
const TitleAgentTimeout = 60 * time.Second

// OversightAgentTimeout bounds the oversight-summary agent. Generous
// because the agent opens the record of a long task file by file.
const OversightAgentTimeout = 5 * time.Minute

// CommitMessageAgentTimeout bounds the commit-message agent. Shorter than
// oversight because the input (diff stat + recent log) is small.
const CommitMessageAgentTimeout = 90 * time.Second

// ---------------------------------------------------------------------------
// Polling / watcher intervals
// ---------------------------------------------------------------------------

// HookFilesInterval is how often it is looked whether a task still waits for the hooks of a
// repository, which can have another version of them by now.
const HookFilesInterval = time.Minute

// AutoPromoteInterval is the periodic ticker interval for the auto-promoter, and for the
// auto-retrier, which waits for the same breaker.
const AutoPromoteInterval = 60 * time.Second

// NeedsInterval is how often it is looked whether work needs its person, also when no
// task has changed.
const NeedsInterval = time.Minute

// ChatNewsInterval is how often it is looked whether the agent of a chat has to hear what became
// of its tasks, also when none has changed.
const ChatNewsInterval = 15 * time.Second

// TeamBoardInterval is how often the server is asked for news of the board of a team, also
// when it has said nothing.
const TeamBoardInterval = time.Minute

// HostInterval is how often the automation asks the host of a repository about the
// work of its tasks. Whoever looks at the shipping page asks more often.
const HostInterval = 2 * time.Minute

// IssueInterval is how often it is looked whether work has landed whose issue has to be
// closed, also after its tracker could not be asked.
const IssueInterval = time.Minute

// LabelInterval is how often the trackers are asked for issues that are to become tasks.
const LabelInterval = 2 * time.Minute

// ReleaseInterval is how often it is looked whether a release is due.
const ReleaseInterval = 2 * time.Minute

// ProductionInterval is how often it is looked whether a source of errors in production has
// to be asked again. How old an answer may be depends on what has happened.
const ProductionInterval = time.Minute

// BoardIdleTimeout is how long the tasks of a workspace stay in memory after
// somebody used it last, when it has nothing to do.
const BoardIdleTimeout = time.Minute

// AutoSubmitInterval is the polling interval for the auto-submit watcher.
const AutoSubmitInterval = 30 * time.Second

// LandingStepTimeout is the limit on the time that one step of a landing takes, because
// others wait for it. A hook has a limit of its own.
const LandingStepTimeout = 10 * time.Minute

// SyncWaitsForLanding is how long a person who syncs a branch waits for work that lands on it
// before they hear of that.
const SyncWaitsForLanding = 10 * time.Second

// HookOutputLimit is how much an agent is told of what a failed hook printed,
// in bytes from its end.
const HookOutputLimit = 8 << 10

// EventTextLimit is how much the history of a task keeps of a message about a problem, in
// bytes. A hook of a repository can print megabytes.
const EventTextLimit = 64 << 10

// LineQuestionInterval is the time after which a repository is looked at again in
// which nothing lands for now.
const LineQuestionInterval = 30 * time.Second

// DefaultWorktreeHealthInterval is the interval between worktree health checks.
const DefaultWorktreeHealthInterval = 2 * time.Minute

// DefaultWorktreeGCInterval is the interval between worktree garbage collection runs.
const DefaultWorktreeGCInterval = 24 * time.Hour

// FilesStayFor is how long the files of a working copy stay when nothing happens with its task.
// They can be written again, but the packages that an agent has installed cannot.
const FilesStayFor = 7 * 24 * time.Hour

// SSEKeepaliveInterval controls how often SSE streams send keepalive comments
// to prevent proxy and OS-level TCP idle timeouts from silently closing the
// connection. Tests can lower this for faster verification.
var SSEKeepaliveInterval = 15 * time.Second

// WatcherSettleDelay is the pause after receiving a wake signal before
// calling the action. Tests can lower this for faster verification.
var WatcherSettleDelay = 1500 * time.Millisecond

// ---------------------------------------------------------------------------
// Cache TTLs
// ---------------------------------------------------------------------------

// DiffCacheTTL is the time-to-live for cached diff entries for non-terminal tasks.
const DiffCacheTTL = 10 * time.Second

// ---------------------------------------------------------------------------
// Retry / concurrency limits
// ---------------------------------------------------------------------------

// MaxAutoRetries is the global cap on automatic retries per task across all
// failure categories and retry paths (runner and handler).
const MaxAutoRetries = 3

// How often accepted work is tried before a person is asked.
const (
	// MaxLandingReturns is how often the agent is told that its work does not land.
	MaxLandingReturns = 3
	// MaxLandingTries is how often work is put on a target that moves meanwhile.
	MaxLandingTries = 3
)

// MaxHookRounds is how many times in a row hooks can fail on the work of an agent that is done
// before its person is asked.
const MaxHookRounds = 3

// DefaultMaxConcurrentTasks is how many tasks run at once in a workspace when the settings do not
// say. Their agents share the sign-in in ~/.claude and ~/.codex; Claude Code locks it while it
// renews it.
const DefaultMaxConcurrentTasks = 3

// DefaultMaxAgents is how many agents run at once in the whole server when the
// settings do not say. The automation of every workspace runs at the same time,
// so the limits of the single workspaces do not bound their sum.
const DefaultMaxAgents = 8

// DefaultAgentNice is by how much the programs of agents yield the processor to others when the
// settings do not say: enough for the apps in front, and not so much that agents starve.
const DefaultAgentNice = 10

// DefaultMaxChecks is how many commands of hooks run at the same time in a workspace.
const DefaultMaxChecks = 2

// DefaultCBThreshold is how many agents in a row cannot be started before the
// circuit breaker opens.
const DefaultCBThreshold = 5

// ---------------------------------------------------------------------------
// Size limits
// ---------------------------------------------------------------------------

// Request body size limits.
const (
	BodyLimitDefault  int64 = 1 << 20   // 1 MiB
	BodyLimitFeedback int64 = 512 << 10 // 512 KiB
	// BodyLimitWhiteboard caps the whiteboard scene PUT. Excalidraw scenes are
	// typically well under 1 MiB, but embedding images inlines them as base64
	// data URLs in the scene's files map, which can push a single save to many
	// megabytes. The whiteboard is a local single-user feature, so a generous
	// cap is acceptable.
	BodyLimitWhiteboard int64 = 32 << 20 // 32 MiB
	// BodyLimitFile caps saving a file in the explorer, which takes files of up
	// to 2 MiB. A character can take six bytes in JSON.
	BodyLimitFile int64 = 13 << 20 // 13 MiB
	// BodyLimitSound caps a part of a recording. The console sends 32,000 bytes for each
	// second, and more at once after the server was away.
	BodyLimitSound int64 = 2 << 20 // 2 MiB
	// BodyLimitDictation caps what somebody says in place of typing: 5 minutes.
	BodyLimitDictation int64 = 10 << 20 // 10 MiB
)

// ExplorerMaxFileSize is the maximum file size the explorer will read (2 MiB).
const ExplorerMaxFileSize int64 = 2 * 1024 * 1024

// ExplorerMaxPictureSize is the maximum size of a picture that the explorer shows. A
// screenshot of a large display has several MiB.
const ExplorerMaxPictureSize int64 = 20 << 20

// DefaultMaxTurnOutputBytes is the default per-turn stdout/stderr output size
// budget. Outputs exceeding this limit are truncated server-side.
const DefaultMaxTurnOutputBytes = 8 * 1024 * 1024 // 8 MB

// DefaultTurnsAlone is how many turns in a row a task takes on messages alone
// before it waits for its person. A workspace can have a number of its own.
const DefaultTurnsAlone = 5

// MaxLetterBytes is the length of what the agent of one task can write to another
// one at once.
const MaxLetterBytes = 16 * 1024

// MaxLettersPerTurn is how many of them it can send in one turn.
const MaxLettersPerTurn = 20

// LetterInterval is how often the folder of a task is looked at while its agent
// works. A file is taken at the second look.
const LetterInterval = time.Second

// ChangedFilesInterval is how long the list of the files that a task has changed
// is good for while its agent works.
const ChangedFilesInterval = 10 * time.Second

// MaxBoardManifestBytes is the maximum size for a board manifest JSON.
const MaxBoardManifestBytes = 64 * 1024

// MaxFileListSize caps the total number of files returned to keep responses fast.
const MaxFileListSize = 8000

// MaxImmutableDiffEntries caps the number of retained terminal-task diff entries.
const MaxImmutableDiffEntries = 256

// MaxSearchResults caps the number of task search results returned.
const MaxSearchResults = 50

// SnippetPadding is the number of context characters shown on each side of a
// search match in task search results.
const SnippetPadding = 60

// LogValueMaxLen is the maximum length for value truncation in pretty logging.
const LogValueMaxLen = 200

// ---------------------------------------------------------------------------
// Pagination / defaults
// ---------------------------------------------------------------------------

// DefaultTombstoneRetentionDays is the default number of days before
// pruning soft-deleted tasks.
const DefaultTombstoneRetentionDays = 7

// ---------------------------------------------------------------------------
// Task pruning limits
// ---------------------------------------------------------------------------

// DefaultRetryHistoryLimit and DefaultPromptHistoryLimit cap the number of entries
// persisted for the two unboundedly-growing task slice fields.
const (
	DefaultRetryHistoryLimit  = 10
	DefaultPromptHistoryLimit = 20
)
