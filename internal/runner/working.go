// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"bytes"
	"io"
	"slices"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// workingAgents knows the agents that work on a task right now. A task has one
// at a time, or several while steps of its flow run side by side. They share
// the task's live log.
type workingAgents struct {
	mu    sync.Mutex
	tasks map[uuid.UUID]*taskAgents
}

type taskAgents struct {
	log    *livelog.Log
	agents []*workingAgent
}

// workingAgent is one of them, and how it is stopped at the moment.
type workingAgent struct {
	silent bool // writes nothing to the live log

	mu      sync.Mutex
	stop    func()
	stopped bool
}

// join adds an agent to those of a task and returns the task's live log. The
// log ends when the last agent has left.
func (w *workingAgents) join(taskID uuid.UUID, a *workingAgent) (log *livelog.Log, leave func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.tasks == nil {
		w.tasks = map[uuid.UUID]*taskAgents{}
	}
	t := w.tasks[taskID]
	if t == nil {
		t = &taskAgents{log: livelog.New()}
		w.tasks[taskID] = t
	}
	t.agents = append(t.agents, a)
	return t.log, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		t.agents = slices.DeleteFunc(t.agents, func(other *workingAgent) bool { return other == a })
		if len(t.agents) == 0 {
			t.log.Close()
			delete(w.tasks, taskID)
		}
	}
}

// log returns a reader of the task's live log, or nil when no agent writes it.
func (w *workingAgents) log(taskID uuid.UUID) *livelog.Reader {
	w.mu.Lock()
	defer w.mu.Unlock()
	t := w.tasks[taskID]
	if t != nil && slices.ContainsFunc(t.agents, func(a *workingAgent) bool { return !a.silent }) {
		return t.log.NewReader()
	}
	return nil
}

// stop asks every agent of the task to end.
func (w *workingAgents) stop(taskID uuid.UUID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if t := w.tasks[taskID]; t != nil {
		for _, a := range t.agents {
			a.halt()
		}
	}
}

func (a *workingAgent) halt() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopped = true
	a.stop()
}

// setStop replaces how the agent is stopped. One that was stopped already is
// stopped in the new way as well.
func (a *workingAgent) setStop(stop func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop = stop; a.stopped {
		stop()
	}
}

func (a *workingAgent) wasStopped() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopped
}

// lineWriter passes on whole lines, so that what several agents write at the
// same time stays readable. flush passes on a last line without an end.
type lineWriter struct {
	to   io.Writer
	rest []byte
}

func (l *lineWriter) Write(p []byte) (int, error) {
	l.rest = append(l.rest, p...)
	if end := bytes.LastIndexByte(l.rest, '\n') + 1; end > 0 {
		if _, err := l.to.Write(l.rest[:end]); err != nil {
			return 0, err
		}
		l.rest = append(l.rest[:0], l.rest[end:]...)
	}
	return len(p), nil
}

func (l *lineWriter) flush() {
	if len(l.rest) > 0 {
		_, _ = l.to.Write(append(l.rest, '\n')) // the output itself is kept elsewhere
	}
}
