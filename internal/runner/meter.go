// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/store"
)

// A meter knows for how long the agents of a run work and what they use. It books the time on
// the task, and keeps the file from which they read how much of the budget is used.
type meter struct {
	task taskRecord
	file string // empty when the agents are not told

	mu      sync.Mutex // guards what follows
	shifts  []*shift
	since   time.Time // up to when the time is booked; zero while no agent works
	minute  *time.Timer
	written *string // nil until the file is known to be right
}

// A shift is the work of one agent, from before its start until what it has used is booked.
type shift struct {
	of    *meter
	works bool            // its process runs
	used  store.TaskUsage // that it has told of
}

// shift begins the shift of an agent, and has the file ready for it. The caller ends it. Without
// a meter there is none, and what is done with it does nothing.
func (m *meter) shift() *shift {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := &shift{of: m}
	m.shifts = append(m.shifts, s)
	m.write()
	return s
}

// begin starts the time of the agent. What it waits for a free place does not count.
func (s *shift) begin() {
	if s == nil {
		return
	}
	m := s.of
	m.mu.Lock()
	defer m.mu.Unlock()
	s.works = true
	if m.since.IsZero() {
		m.since = time.Now()
		m.awaitMinute()
	}
}

// tell takes what the agent has used so far.
func (s *shift) tell(soFar harness.Usage) {
	if s == nil {
		return
	}
	s.of.mu.Lock()
	defer s.of.mu.Unlock()
	if used := taskUsage(soFar); used != s.used {
		s.used = used
		s.of.write()
	}
}

// end books the time. What the agent has used is on the task by then.
func (s *shift) end() {
	if s == nil {
		return
	}
	m := s.of
	m.mu.Lock()
	defer m.mu.Unlock()
	m.book()
	m.shifts = slices.DeleteFunc(m.shifts, func(other *shift) bool { return other == s })
	if m.minute != nil && !slices.ContainsFunc(m.shifts, func(other *shift) bool { return other.works }) {
		m.minute.Stop()
		m.minute, m.since = nil, time.Time{}
	}
	m.write()
}

// book puts the time since the last booking on the task. The caller holds mu.
func (m *meter) book() {
	if m.since.IsZero() {
		return
	}
	worked := time.Since(m.since).Truncate(time.Millisecond)
	m.since = m.since.Add(worked)
	m.task.check("the time of the work", m.task.store.AddWorked(m.task.ctx, m.task.id, worked))
}

// awaitMinute has the time booked whenever a minute of work is full: then the file has something
// new to say, and a server that breaks off loses less than that. The caller holds mu.
func (m *meter) awaitMinute() {
	left := time.Minute
	if task, err := m.task.read(); err == nil {
		left -= task.Worked() % time.Minute
	}
	var full *time.Timer
	full = time.AfterFunc(left, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.minute != full {
			return // the agents ended at this moment
		}
		m.book()
		m.write()
		m.awaitMinute()
	})
	m.minute = full
}

// write brings the file up to date when there is something new to say. The agents can do
// without, so a file that cannot be written is only logged. The caller holds mu.
func (m *meter) write() {
	if m.file == "" {
		return
	}
	task, err := m.task.read()
	if err != nil {
		m.task.check("the budget of a task", err)
		return
	}
	text := ""
	if task.Budget != (store.Budget{}) {
		text = m.used(task).lines()
	}
	if m.written != nil && *m.written == text {
		return
	}
	if text != "" {
		err = wholefile.Write(m.file, []byte(text), 0o644)
	} else if err = os.Remove(m.file); errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		logger.Runner.Warn("tell an agent what is used of the budget", "task", m.task.id, "error", err)
		return // the next change is another try
	}
	m.written = &text
}

// used returns what is used at this moment, with what the working agents have told of. The caller
// holds mu.
func (m *meter) used(task *store.Task) used {
	u := usedOf(task)
	for _, s := range m.shifts {
		u.spent.Add(s.used)
		u.costOpen = u.costOpen || s.used.CostUSD == 0
		u.tokensOpen = u.tokensOpen || s.used.AllInputTokens() == 0
	}
	return u
}
