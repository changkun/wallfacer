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
// free of a store dependency, so the constant is duplicated by design.
const sessionsDirName = "agent-sessions"

// Config holds the configuration for a Runtime.
type Config struct {
	Backend     executor.Backend // execution backend (host; cloud later)
	Folders     func() []string  // the folders of the workspace as they are now; nil when there is no workspace
	EnvFile     string           // path to .env file for the agent process
	Fingerprint string           // workspace fingerprint for keying the agent-session workspace
	ConfigDir   string           // base config directory (~/.wallfacer/) for conversation persistence
}

// Runtime runs the agents of the chats of a workspace. Each chat has one [Turn] at a time,
// and all chats can have one at once.
type Runtime struct {
	backend     executor.Backend
	folders     func() []string
	envFile     string
	fingerprint string
	threads     *Manager // the chats of the workspace, nil without any
	threadsErr  error    // why the chats of the workspace could not be opened

	mu     sync.Mutex
	active bool    // true after Start, false after Stop
	held   bool    // no turn begins, see Hold
	turns  []*Turn // that have not ended, the first begun first; no two are of one chat

	rounds Rounds // of its chats
}

// New creates a Runtime from the given configuration. With a ConfigDir and a Fingerprint
// it has a [Manager] with the chats of the workspace.
func New(cfg Config) *Runtime {
	p := &Runtime{
		backend:     cfg.Backend,
		folders:     cfg.Folders,
		envFile:     cfg.EnvFile,
		fingerprint: cfg.Fingerprint,
	}
	if cfg.ConfigDir == "" || cfg.Fingerprint == "" {
		return p
	}
	threads, err := NewThreadManager(filepath.Join(cfg.ConfigDir, sessionsDirName, cfg.Fingerprint))
	if err != nil {
		p.threadsErr = fmt.Errorf("open the chats of the workspace: %w", err)
		slog.Error("the workspace has no chats until it is opened again", "fingerprint", truncFingerprint(cfg.Fingerprint), "err", p.threadsErr)
		return p
	}
	p.threads = threads
	return p
}

// Sessions returns the chats of the workspace. It is nil without a workspace, and
// when its chats could not be opened, see SessionsError.
func (p *Runtime) Sessions() *Manager { return p.threads }

// SessionsError returns why the chats of the workspace could not be opened. It is
// nil when they were, and without a workspace.
func (p *Runtime) SessionsError() error { return p.threadsErr }

// Rounds returns the rounds of the chats.
func (p *Runtime) Rounds() *Rounds { return &p.rounds }

// Start marks the runtime as active. The agents are started by [Turn.Run].
func (p *Runtime) Start() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.active = true
}

// Stop ends the agents of all chats and marks the runtime as inactive.
func (p *Runtime) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range p.turns {
		t.stop()
	}
	p.active = false
}

// IsRunning reports whether the runtime has been started and not stopped.
func (p *Runtime) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.active
}

// Hold keeps every chat from being answered until release is called. It reports false, and
// holds nothing, while one has a turn or somebody else holds them.
func (p *Runtime) Hold() (release func(), ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.held || len(p.turns) > 0 {
		return nil, false
	}
	p.held = true
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.held = false
	}, true
}

// IsTaskLocked reports whether a chat about a task has a turn, and which chat that is.
func (p *Runtime) IsTaskLocked(taskID string) (bool, string) {
	threads := p.Sessions()
	if threads == nil {
		return false, ""
	}
	for _, threadID := range p.busy() {
		cs, err := threads.Store(threadID)
		if err != nil {
			continue
		}
		if sess, err := cs.LoadSession(); err == nil && sess.FocusedTask == taskID {
			return true, threadID
		}
	}
	return false, ""
}

// busy returns the chats that have a turn.
func (p *Runtime) busy() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	threads := make([]string, len(p.turns))
	for i, t := range p.turns {
		threads[i] = t.threadID
	}
	return threads
}

// IsBusy reports whether a chat has a turn, also one that was interrupted and is about to end.
func (p *Runtime) IsBusy(threadID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.turnOf(threadID) != nil
}

// Answering returns the chats in which a reply is being written, the first begun first.
func (p *Runtime) Answering() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	threads := []string{}
	for _, t := range p.turns {
		if !t.stopped {
			threads = append(threads, t.threadID)
		}
	}
	return threads
}

// turnOf returns the turn of a chat, or nil. The caller holds the mutex.
func (p *Runtime) turnOf(threadID string) *Turn {
	for _, t := range p.turns {
		if t.threadID == threadID {
			return t
		}
	}
	return nil
}

// LogReader returns a reader of what the agent writes in a chat now. It returns nil when no
// reply is being written there.
func (p *Runtime) LogReader(threadID string) *livelog.Reader {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.turnOf(threadID)
	if t == nil || t.stopped {
		return nil
	}
	return t.log.NewReader()
}

// Interrupt ends the agent of a chat and its live output. The chat has its turn until that
// has put away what the agent leaves behind. The stored session ID stays, so the next message
// resumes the conversation. It reports false when no reply is being written in the chat.
func (p *Runtime) Interrupt(threadID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.turnOf(threadID)
	if t == nil || t.stopped {
		return false
	}
	t.stop()
	t.log.Close()
	return true
}

// truncFingerprint returns the first 12 characters of a fingerprint string,
// or the full string if shorter.
func truncFingerprint(fp string) string {
	if len(fp) > 12 {
		return fp[:12] // utf8-safe: fingerprints are hex
	}
	return fp
}
