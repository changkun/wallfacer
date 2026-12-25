// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"math"
	"net/http"
	"sync"
	"time"

	"latere.ai/x/pkg/authkit"
	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/trackedwg"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/oauth"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// Handler holds dependencies for all HTTP API handlers.
type Handler struct {
	workspace *workspace.Manager
	board     *Board // the open workspace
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
	// coordToggle is the coordination opt-in gate. Nil until SetCoordinationToggle.
	coordToggle CoordinationToggle
	// coordLogout clears the coordination token on sign-out so the connector
	// stops dialing and drops its live connection (nothing pulled while signed
	// out). Nil until SetCoordinationLogout.
	coordLogout func()

	// verifier drives adversarial post-run verification (review). It is set
	// once in NewHandler and never mutated; ReviewEnabled() is the runtime gate.
	verifier wadversarial.Verifier

	oauthManager *oauth.Manager

	// artifactTickets are the addresses under which artifacts can be read.
	artifactTickets artifactTickets

	// auth provides latere.ai OIDC sign-in when cloud mode is active. Nil
	// (untyped) means auth is not configured; handlers short-circuit to 503
	// or 204 accordingly. Wired via SetAuth from the CLI boot path.
	auth AuthProvider
	// cloudMode is true for a multi-tenant cloud deployment (WALLFACER_CLOUD).
	// It gates forced login and workspace data-path scoping — NOT project/task
	// visibility, which is gated on principal presence (a signed-in caller is
	// isolated to their personal/org scope; anonymous sees everything) in both
	// local and cloud runs. Wired via SetCloudMode from the CLI.
	cloudMode bool
	version   string // of this server, for /api/config
	// authURL caches the auth service base URL for /api/config responses so
	// handlers don't call back into AuthProvider for every config request.
	authURL string
	// deviceAuth, when non-nil, drives the local-mode RFC 8628 device-code
	// sign-in via /api/auth/device/{start,poll,cancel}. Wired via
	// SetDeviceAuth in local-mode wiring; nil for cloud-mode deployments
	// (cloud mode uses /login + the OAuth code flow instead).
	deviceAuth *DeviceAuth
	// redirectSignInOff is true when the authorization-code sign-in behind
	// /login cannot complete on this instance; redirectSignInDetails is the
	// developer detail its error envelope carries. Wired via
	// SetRedirectSignInOff from the CLI once the listener is bound.
	redirectSignInOff     bool
	redirectSignInDetails map[string]any

	// github backs the /api/github/* surface with a principal-scoped GitHub
	// App token provider. Nil until SetGitHub; endpoints then report the
	// GitHub surface unavailable. The live connect flow additionally needs the
	// identity-service broker (github.Provider.Broker); status and disconnect
	// work with the token store alone.
	github *github.Provider

	diffCache          *diffCache
	commitsBehindCache *commitsBehindCache
	fileIndex          *fileIndex

	// cachedMaxParallel and cachedMaxTestParallel cache the configured parallel
	// task limits so that maxConcurrentTasks/maxTestConcurrentTasks do not
	// re-parse the env file on every call. Invalidate on env config update.
	cachedMaxParallel     *lazy[int]
	cachedMaxTestParallel *lazy[int]

	// groupLimitsMu guards groupLimits, the in-memory cache of per-workspace-
	// group concurrency overrides loaded from workspace-groups.json. Refreshed
	// by reloadGroupLimits on startup and after each group save.
	groupLimitsMu sync.RWMutex
	groupLimits   map[string]groupLimitEntry

	commandRegistry *agentsession.CommandRegistry

	retentionDays int // how long a deleted task is kept

	sandboxTestMu     sync.RWMutex
	sandboxTestPassed map[harness.ID]bool
}

// NewHandler constructs a Handler with the given dependencies.
func NewHandler(s *store.Store, r runner.Interface, configDir string, workspaces []string, reg *metrics.Registry) *Handler {
	wsMgr := (*workspace.Manager)(nil)
	if r != nil {
		wsMgr = r.WorkspaceManager()
	}
	if wsMgr == nil {
		wsMgr = workspace.NewStatic(s, workspaces)
	}
	h := &Handler{
		commandRegistry:    agentsession.NewCommandRegistry(),
		workspace:          wsMgr,
		runner:             r,
		configDir:          configDir,
		retentionDays:      constants.DefaultTombstoneRetentionDays,
		envFile:            r.EnvFile(),
		diffCache:          newDiffCache(),
		commitsBehindCache: newCommitsBehindCache(constants.CommitsBehindCacheTTL),
		fileIndex:          newFileIndex(),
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
	// Populate the per-group concurrency override cache from disk.
	h.reloadGroupLimits()
	// Initialize handler state from the current workspace snapshot.
	h.board = newBoard(h)
	h.board.applySnapshot(wsMgr.Snapshot())
	h.board.followWorkspaces()
	h.refreshCodexBootstrapAuthState()
	return h
}

// Close stops following the open workspace. A change that was already made is
// still applied, which creates the folder of its chats, so nothing is written
// to the config folder on its behalf after Close returns. It can be called more
// than once.
func (h *Handler) Close() { h.board.stopFollowing() }

// groupLimitEntry caches the optional concurrency overrides for a single
// workspace group. nil means "inherit the env-file default"; 0 means
// "unlimited for this group"; positive means "hard cap".
type groupLimitEntry struct {
	maxParallel     *int
	maxTestParallel *int
}

// reloadGroupLimits re-reads workspace-groups.json and rebuilds the in-memory
// groupLimits cache. Safe to call concurrently; a read error collapses the
// cache to empty (so callers fall back to the env-file default). Called at
// handler construction and whenever the list of workspaces was stored.
func (h *Handler) reloadGroupLimits() {
	groups, err := workspace.LoadGroups(h.configDir)
	limits := make(map[string]groupLimitEntry, len(groups))
	if err == nil {
		for _, g := range groups {
			if g.MaxParallel == nil && g.MaxTestParallel == nil {
				continue
			}
			limits[workspace.GroupKey(g.Folders)] = groupLimitEntry{
				maxParallel:     g.MaxParallel,
				maxTestParallel: g.MaxTestParallel,
			}
		}
	}
	h.groupLimitsMu.Lock()
	h.groupLimits = limits
	h.groupLimitsMu.Unlock()
}

// unlimitedTasks is the limit of a workspace that has none, which is stored as
// 0: more tasks than can ever run.
const unlimitedTasks = math.MaxInt32

// RequireFolderMiddleware refuses a request while no workspace is open that the
// caller may see. The server has a store then too, so a task could be created
// that has no folder to work in, or that works in the folders of somebody else.
func (h *Handler) RequireFolderMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(h.board.currentWorkspaces()) == 0 {
			fail(w, r, failNoWorkspace, nil)
			return
		}
		if h.board.requireVisibleWorkspace(w, r) {
			next.ServeHTTP(w, r)
		}
	})
}

// RequirePrincipalMiddleware lets only a signed-in caller through, wherever
// sign-in is set up. That is so by default in a local run too. The console
// cannot be the one to ask: this instance keeps the token of the last sign-in
// and the comments it fetched with it, so it could serve them to a browser that
// is signed out. Without sign-in there is nobody to tell apart, and every
// caller passes.
func (h *Handler) RequirePrincipalMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.HasAuth() && principalFromRequest(r) == nil {
			fail(w, r, failSignInRequired, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

var failNotAdministrator = newFailure(http.StatusForbidden, "administrator_required",
	"Only an administrator of the platform can do this.")

// RequireSuperadmin lets only an administrator of the platform through.
func RequireSuperadmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := auth.PrincipalFromContext(r.Context())
		if !ok {
			fail(w, r, failSignInRequired, nil)
			return
		}
		if !c.Has(authkit.RolePlatformAdmin) {
			fail(w, r, failNotAdministrator, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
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

// AutopushEnabled returns whether finished work is pushed. It is a setting and
// not kept here: the runner reads it from the settings file at every commit.
func (h *Handler) AutopushEnabled() bool {
	cfg, err := envconfig.Parse(h.envFile)
	return err == nil && cfg.AutoPushEnabled
}
