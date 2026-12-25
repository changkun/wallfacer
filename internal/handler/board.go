// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"latere.ai/x/pkg/routine"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

// A Board is one open workspace with all that belongs to it alone: its tasks,
// its chats, its routines, and the switches and watchers of its automation. What
// all boards share is the Handler's.
type Board struct {
	*Handler

	autoimplement atomic.Bool
	autotest      atomic.Bool
	autosubmit    atomic.Bool
	autosync      atomic.Bool
	reviewEnabled atomic.Bool

	// reviewInFlight tracks tasks with an review run currently executing, so a
	// task that takes minutes to verify is not re-launched on every watcher
	// tick (ReviewUnresolved is only written when the run finishes). Guarded by
	// reviewMu, which also enforces the maxConcurrentReview cap atomically.
	reviewMu       sync.Mutex
	reviewInFlight map[uuid.UUID]struct{}

	// breakers holds per-watcher circuit breakers. Keyed by watcher name
	// (e.g. "auto-promote"). These are transient and auto-heal; they do not
	// affect the user-controlled toggle flags.
	breakers map[string]*watcherBreaker

	agentSession *agentsession.Runtime

	// stopFollowing ends followWorkspaces and waits for it.
	stopFollowing func()

	spanCache spanStatsCache

	// routineEngine multiplexes per-routine scheduled fires. Nil until
	// StartRoutineEngine runs at server start; guarded by routineMu so
	// tests that reinitialize the engine don't race with reconcile calls.
	routineMu     sync.Mutex
	routineEngine *routine.Engine
	// routineArmed holds the schedules given to the engine; only
	// reconcileRoutines, which runs one at a time, uses it.
	routineArmed map[uuid.UUID]sinceLastRun

	// scheduledPromoteMu guards scheduledPromoteTimer, which fires
	// tryAutoPromote precisely when the soonest scheduled task becomes due.
	scheduledPromoteMu    sync.Mutex
	scheduledPromoteTimer *time.Timer
}

func newBoard(h *Handler) *Board {
	return &Board{
		Handler: h,
		breakers: map[string]*watcherBreaker{
			"auto-promote": newWatcherBreaker(),
			"auto-retry":   newWatcherBreaker(),
			"auto-test":    newWatcherBreaker(),
			"auto-submit":  newWatcherBreaker(),
			"auto-sync":    newWatcherBreaker(),
			"auto-review":  newWatcherBreaker(),
		},
		reviewInFlight: make(map[uuid.UUID]struct{}),
	}
}

// Board returns the open workspace.
func (h *Handler) Board() *Board { return h.board }

// followWorkspaces applies every later change of the open workspace, until
// Close.
func (b *Board) followWorkspaces() {
	id, changes := b.workspace.Subscribe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for snap := range changes {
			b.applySnapshot(snap)
		}
	}()
	b.stopFollowing = func() {
		b.workspace.Unsubscribe(id)
		<-done
	}
}

// SetAgentSession sets the agent-session runtime for agent-session operations.
// Called by the server after both the handler and runtime are constructed.
func (b *Board) SetAgentSession(p *agentsession.Runtime) {
	b.agentSession = p
}

// currentStore returns the store of the open workspace. Without an open
// workspace it is a store all the same, one with no folder to work in.
func (b *Board) currentStore() *store.Store {
	return b.workspace.Snapshot().Store
}

// currentWorkspaces returns the folders of the open workspace, nil without one.
// The caller may change the slice.
func (b *Board) currentWorkspaces() []string {
	return b.workspace.Workspaces()
}

// activeDataKey returns the key of the open workspace, which names the folders
// of its data and of its chats, or "" without one. It stays the same when the
// folders of the workspace change, so the chats and the usage stay with it.
func (b *Board) activeDataKey() string {
	return b.workspace.Snapshot().Key
}

// applySnapshot does what a change of the open workspace asks for: the chats and
// the automation switches are those of the workspace.
func (b *Board) applySnapshot(snap workspace.Snapshot) {
	if b.agentSession != nil {
		b.agentSession.UpdateWorkspaces(snap.Workspaces, snap.Key)
	}
	b.applySwitches(snap)
}

// applySwitches puts the automation switches into force that are stored for the
// workspace of snap. A switch that was never set is off, so a new workspace
// starts with a person doing every step. Whether the server pushes is a setting
// for all workspaces and stays as it is.
func (b *Board) applySwitches(snap workspace.Snapshot) {
	stored, err := b.workspace.SwitchesOf(snap)
	if err != nil {
		logger.Handler.Warn("automation is off: its switches could not be read", "error", err)
	}
	b.autoimplement.Store(value(stored.Autoimplement))
	b.autotest.Store(value(stored.Autotest))
	b.autosubmit.Store(value(stored.Autosubmit))
	b.autosync.Store(value(stored.Autosync))
	b.reviewEnabled.Store(value(stored.Review))
}

// currentGroupParallelLimit returns the per-group concurrency override for
// the currently viewed workspace group, if one is set. The second return
// value reports whether an override applies; when false, callers should fall
// back to the env-file default. testRun selects between the regular
// (MaxParallel) and test-run (MaxTestParallel) overrides.
func (b *Board) currentGroupParallelLimit(testRun bool) (int, bool) {
	ws := b.currentWorkspaces()
	if len(ws) == 0 {
		return 0, false
	}
	key := workspace.GroupKey(ws)
	b.groupLimitsMu.RLock()
	entry, ok := b.groupLimits[key]
	b.groupLimitsMu.RUnlock()
	if !ok {
		return 0, false
	}
	var v *int
	if testRun {
		v = entry.maxTestParallel
	} else {
		v = entry.maxParallel
	}
	if v == nil {
		return 0, false
	}
	if *v == 0 {
		return unlimitedTasks, true
	}
	return *v, true
}

// AutoimplementEnabled returns whether autoimplement mode is active.
func (b *Board) AutoimplementEnabled() bool { return b.autoimplement.Load() }

// SetAutoimplement enables or disables autoimplement mode.
func (b *Board) SetAutoimplement(enabled bool) { b.autoimplement.Store(enabled) }

// AutotestEnabled returns whether auto-test mode is active.
func (b *Board) AutotestEnabled() bool { return b.autotest.Load() }

// SetAutotest enables or disables auto-test mode.
func (b *Board) SetAutotest(enabled bool) { b.autotest.Store(enabled) }

// ReviewEnabled returns whether adversarial verification (review) is active.
func (b *Board) ReviewEnabled() bool {
	return b.reviewEnabled.Load() && wadversarial.Supported.Load()
}

// SetReview enables or disables adversarial verification (review).
func (b *Board) SetReview(enabled bool) { b.reviewEnabled.Store(enabled) }

// AutosubmitEnabled returns whether auto-submit mode is active.
func (b *Board) AutosubmitEnabled() bool { return b.autosubmit.Load() }

// SetAutosubmit enables or disables auto-submit mode.
func (b *Board) SetAutosubmit(enabled bool) { b.autosubmit.Store(enabled) }

// AutosyncEnabled returns whether auto-sync (catch up) mode is active.
func (b *Board) AutosyncEnabled() bool { return b.autosync.Load() }

// SetAutosync enables or disables auto-sync (catch up) mode.
func (b *Board) SetAutosync(enabled bool) { b.autosync.Store(enabled) }
