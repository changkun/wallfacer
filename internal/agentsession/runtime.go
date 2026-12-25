// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package agentsession manages the agent session lifecycle. The runtime runs
// the chat agent as a host process scoped to the workspace, letting it
// read the full workspace and write to specs/. It delegates launches to
// an [executor.Backend] so the same code serves the host backend today
// and cloud backends later.
package agentsession

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// agentSessionTaskID is a fixed synthetic task ID stamped onto every
// agent-session launch via the "wallfacer.task.id" label, so the process
// monitor and usage attribution can tell agent-session runs apart from task
// runs.
const agentSessionTaskID = "agent-session"

// sessionsDirName is the per-config-dir directory holding agent-session state
// (chat threads). Must match store.agentSessionsDirName; this package stays
// free of a store dependency, so the constant is duplicated by design and
// store.MigrateAgentSessionsDir handles the one-time rename from "planning".
const sessionsDirName = "agent-sessions"

// Config holds the configuration for a Runtime.
type Config struct {
	Backend     executor.Backend // execution backend (host; cloud later)
	Workspaces  []string         // workspace directory paths
	EnvFile     string           // path to .env file for the agent process
	Fingerprint string           // workspace fingerprint for keying the agent-session workspace
	ConfigDir   string           // base config directory (~/.wallfacer/) for conversation persistence
}

// Runtime manages the singleton agent process for a workspace.
type Runtime struct {
	mu          sync.Mutex
	backend     executor.Backend
	workspaces  []string
	envFile     string
	fingerprint string

	active     bool     // true after Start, false after Stop
	turn       *Turn    // the running turn, nil when idle
	threads    *Manager // the chats of the workspace, nil without any
	threadsErr error    // why the chats of the workspace could not be opened

	configDir string // root config directory; kept so UpdateWorkspaces can open a new ThreadManager
}

// New creates a Runtime from the given configuration. If ConfigDir and
// Fingerprint are set, a [Manager] is created for multi-thread
// chat persistence; on first load, any legacy single-thread layout is
// migrated to "Chat 1".
func New(cfg Config) *Runtime {
	p := &Runtime{
		backend:     cfg.Backend,
		workspaces:  cfg.Workspaces,
		envFile:     cfg.EnvFile,
		fingerprint: cfg.Fingerprint,
		configDir:   cfg.ConfigDir,
	}
	p.openThreads()
	return p
}

// openThreads opens the chats of the workspace that fingerprint names. Without
// a workspace, and when they cannot be opened, there are none: those of the
// workspace before it must not take their place. The caller holds mu, or is the
// only one to know p.
func (p *Runtime) openThreads() {
	p.threads, p.threadsErr = nil, nil
	if p.configDir == "" || p.fingerprint == "" {
		return
	}
	threads, err := NewThreadManager(filepath.Join(p.configDir, sessionsDirName, p.fingerprint))
	if err != nil {
		p.threadsErr = fmt.Errorf("open the chats of the workspace: %w", err)
		slog.Error("the workspace has no chats until it is opened again", "fingerprint", truncFingerprint(p.fingerprint), "err", p.threadsErr)
		return
	}
	p.threads = threads
}

// Sessions returns the chats of the workspace. It is nil when no workspace is
// open, and when its chats could not be opened, see SessionsError.
func (p *Runtime) Sessions() *Manager {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.threads
}

// SessionsError returns why the chats of the open workspace could not be
// opened. It is nil when they were, and when no workspace is open.
func (p *Runtime) SessionsError() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.threadsErr
}

// Start marks the runtime as active. The agent process is spawned lazily
// by [Turn.Run].
func (p *Runtime) Start() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active = true
}

// Stop kills the agent process and marks the runtime as inactive.
func (p *Runtime) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.turn != nil {
		p.turn.stopped = true
		if p.turn.handle != nil {
			_ = p.turn.handle.Kill() // it fails when the process has already exited
		}
	}
	p.active = false
}

// IsRunning reports whether the runtime has been started and not stopped.
func (p *Runtime) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.active
}

// IsTaskLocked reports whether any task-mode thread currently has an
// in-flight turn pinned to taskID. Returns (true, threadID) when locked,
// (false, "") otherwise.
func (p *Runtime) IsTaskLocked(taskID string) (bool, string) {
	threadID := p.BusyThreadID()
	threads := p.Sessions()
	if threadID == "" || threads == nil {
		return false, ""
	}
	cs, err := threads.Store(threadID)
	if err != nil {
		return false, ""
	}
	sess, err := cs.LoadSession()
	if err != nil || sess.FocusedTask != taskID {
		return false, ""
	}
	return true, threadID
}

// BusyThreadID returns the thread of the running turn, or the empty string if
// nothing is running.
func (p *Runtime) BusyThreadID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn == nil {
		return ""
	}
	return p.turn.threadID
}

// LogReader returns a reader of the running turn's live output. It returns nil
// when nothing is running, or when threadID is given and another thread's turn
// is running.
func (p *Runtime) LogReader(threadID string) *livelog.Reader {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn == nil || (threadID != "" && p.turn.threadID != "" && threadID != p.turn.threadID) {
		return nil
	}
	return p.turn.log.NewReader()
}

// Interrupt kills the agent of the running turn, frees the runtime for the next
// one and ends the live output. The stored session ID stays, so the next
// message resumes the conversation. It reports false when nothing is running, or
// when threadID is given and another thread's turn is running.
func (p *Runtime) Interrupt(threadID string) bool {
	p.mu.Lock()
	t := p.turn
	if t == nil || (threadID != "" && t.threadID != "" && threadID != t.threadID) {
		p.mu.Unlock()
		return false
	}
	p.turn = nil
	t.stopped = true
	h, log := t.handle, t.log
	p.mu.Unlock()

	if h != nil {
		_ = h.Kill() // it fails when the process has already exited
	}
	log.Close()
	return true
}

// UpdateWorkspaces stops the current agent process (if any),
// stores new workspace configuration, and re-opens the thread manager
// rooted at the new fingerprint's agent-session directory so thread CRUD,
// messages, and undo target the right workspace group after a switch.
// The next turn after a Start spawns a fresh process in the updated workspace.
func (p *Runtime) UpdateWorkspaces(workspaces []string, fingerprint string) {
	p.Stop()

	p.mu.Lock()
	defer p.mu.Unlock()
	p.workspaces = workspaces
	p.fingerprint = fingerprint
	p.openThreads()
}

// truncFingerprint returns the first 12 characters of a fingerprint string,
// or the full string if shorter.
func truncFingerprint(fp string) string {
	if len(fp) > 12 {
		return fp[:12] // utf8-safe: fingerprints are hex
	}
	return fp
}
