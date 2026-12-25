// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"sync"
	"time"

	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/trackedwg"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/oauth"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/workspace"
)

// Handler holds dependencies for all HTTP API handlers.
type Handler struct {
	workspace *workspace.Manager
	boards    *boards
	runner    runner.Interface
	configDir string
	envFile   string
	startTime time.Time
	reg       *metrics.Registry

	// background tracks the goroutines the handler starts and does not wait
	// for; see goBackground.
	background trackedwg.WaitGroup

	// commentRelay is the instance side of the spec-comment relay (cache + SSE
	// fan-out + forward-up). Nil until SetCommentRelay; the comment endpoints
	// then report coordination unavailable.
	commentRelay *CommentRelay
	// verifier drives adversarial post-run verification (review). It is set
	// once in NewHandler and never mutated; ReviewEnabled() is the runtime gate.
	verifier wadversarial.Verifier

	oauthManager *oauth.Manager

	// artifactTickets are the addresses under which artifacts can be read.
	artifactTickets artifactTickets

	version string // of this server, for /api/config
	host    Host

	// github is the connection of the person to GitHub. Nil until SetGitHub.
	github *github.Connection
	// shipped keeps what GitHub said about the branches of repositories.
	shipped *shipping.States
	// speech is what writes down what is said. Nil until SetSpeech.
	speech *speech.Choice
	// hearing is held by the one note whose sound is being written down.
	hearing chan struct{}
	// releases are those that are being made.
	releases releases

	diffCache          *diffCache
	commitsBehindCache *commitsBehindCache
	fileIndex          *fileIndex

	// crier shows a message to the person, also when they do not look. Nil until
	// SetCrier.
	crier func(context.Context, notice.Notice)
	// team is the organization that sees some workspaces. It is empty until SetTeam.
	team Team
	// wishes is what they want to be told. It is read again after the settings
	// were changed.
	wishes *lazy[wishes]

	// cachedMaxParallel and cachedMaxTestParallel cache the configured parallel
	// task limits so that maxConcurrentTasks/maxTestConcurrentTasks do not
	// re-parse the env file on every call. Invalidate on env config update.
	cachedMaxParallel     *lazy[int]
	cachedMaxTestParallel *lazy[int]

	commandRegistry *agentsession.CommandRegistry

	retentionDays int // how long a deleted task is kept

	sandboxTestMu     sync.RWMutex
	sandboxTestPassed map[harness.ID]bool
}

// EnvFile returns the path of the file that holds the settings, which is empty
// when there is none.
func (h *Handler) EnvFile() string { return h.envFile }

// NewHandler returns the handler of the workspaces that the manager has. It opens
// none of them.
func NewHandler(workspaces *workspace.Manager, r runner.Interface, configDir string, reg *metrics.Registry) *Handler {
	h := &Handler{
		commandRegistry:    agentsession.NewCommandRegistry(),
		workspace:          workspaces,
		boards:             newBoards(),
		runner:             r,
		host:               noHost{},
		configDir:          configDir,
		retentionDays:      constants.DefaultTombstoneRetentionDays,
		envFile:            r.EnvFile(),
		diffCache:          newDiffCache(),
		commitsBehindCache: newCommitsBehindCache(constants.CommitsBehindCacheTTL),
		fileIndex:          newFileIndex(),
		shipped:            shipping.NewStates(nil),
		hearing:            make(chan struct{}, 1),
		startTime:          time.Now(),
		reg:                reg,
		sandboxTestPassed: map[harness.ID]bool{
			harness.Claude: false,
			harness.Codex:  false,
		},
	}
	oauthMgr := oauth.NewManager(oauth.Providers()...)
	oauthMgr.TokenWriter = newOAuthTokenWriter(h.envFile)
	h.oauthManager = oauthMgr
	h.wishes = newLazy(func() wishes { return readWishes(h.envFile) })
	h.cachedMaxParallel = newLazy(func() int {
		cfg, err := envconfig.Parse(h.envFile)
		if err != nil || cfg.MaxParallelTasks <= 0 {
			return constants.DefaultMaxConcurrentTasks
		}
		return cfg.MaxParallelTasks
	})
	h.cachedMaxTestParallel = newLazy(func() int {
		cfg, err := envconfig.Parse(h.envFile)
		if err != nil || cfg.MaxTestParallelTasks <= 0 {
			return constants.DefaultMaxTestConcurrentTasks
		}
		return cfg.MaxTestParallelTasks
	})
	// Initialize the review verifier once; ReviewEnabled() is the runtime gate.
	// Critics rotate the configured harnesses per fork for perspective diversity.
	h.verifier = wadversarial.NewReviewVerifier(r, reviewCriticHarnessIDs...)
	workspaces.OnDelete(h.closeBoard)
	h.refreshCodexBootstrapAuthState()
	return h
}

// setSandboxTestPassed records whether the given sandbox type has passed its
// connectivity test. Protected by sandboxTestMu for concurrent access.
func (h *Handler) setSandboxTestPassed(sb harness.ID, passed bool) {
	s := normalizeSandbox(string(sb))
	h.sandboxTestMu.Lock()
	h.sandboxTestPassed[s] = passed
	h.sandboxTestMu.Unlock()
}

// sandboxTestPassedState reports whether the given sandbox type has passed
// its connectivity test.
func (h *Handler) sandboxTestPassedState(sb harness.ID) bool {
	s := normalizeSandbox(string(sb))
	h.sandboxTestMu.RLock()
	defer h.sandboxTestMu.RUnlock()
	return h.sandboxTestPassed[s]
}

// refreshCodexBootstrapAuthState checks host-level Codex authentication
// (~/.codex/auth.json) and marks the Codex sandbox as test-passed if valid.
func (h *Handler) refreshCodexBootstrapAuthState() {
	if h.runner == nil {
		return
	}
	ok, _ := h.runner.HostCodexAuthStatus(time.Now())
	if ok {
		h.setSandboxTestPassed(harness.Codex, true)
	}
}
