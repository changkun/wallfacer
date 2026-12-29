// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package work changes the tasks of a workspace: it starts them, tells their agents
// something, has their work judged, accepted or given up. People and the automation do it
// through the same methods, so that what one of them does holds for the other.
//
// Two questions come before a change. Whether there is room for one more agent is one to the
// server, because all workspaces share it. Whether a task is still as somebody saw it is one
// to the task. Both are asked, and the change is made, while nobody else changes a task of
// any workspace. That is a matter of a few writes: git is never asked meanwhile, and no agent
// is waited for. Whoever has to ask git does so before, and hands in the task as it was then
// or a condition.
//
// The runner changes tasks too, when an agent ends. It goes by the store, which changes one
// task at a time, and does not come here.
package work

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/store"
)

// Agents are who does the work. Each method returns at once, and the work goes on without the
// caller.
type Agents interface {
	RunBackground(task uuid.UUID)
	TestBackground(task uuid.UUID, prompt string)
	// HooksBackground runs the hooks of work that is done: the one again, by its
	// [hooks.Hook.Of], and those of which it is not known what they come to.
	HooksBackground(task uuid.UUID, again string)
	// ReviewBackground has other agents review work that is done.
	ReviewBackground(task uuid.UUID, method hooks.Method)
	// SyncWorktreesBackground puts the task back to a status when it is done, and calls ended
	// after that.
	SyncWorktreesBackground(task uuid.UUID, back store.TaskStatus, ended ...func())
	// Land puts accepted work at the end of the line.
	Land(task uuid.UUID)
	StopAgents(task uuid.UUID)
	// CleanupWorktrees removes the working copies of a task. It waits for an agent that is
	// still in one.
	CleanupWorktrees(task uuid.UUID, worktrees map[string]string, branch string)
	// MaxAgents is how many may run on the server at once, 0 for any number.
	MaxAgents() int
	// LaunchBreakerAllow reports whether an agent can be started, as far as is known from the
	// last ones.
	LaunchBreakerAllow() bool
}

// Server is what the workspaces of a process share: its agents, the room for them, and the
// lock.
type Server struct {
	agents Agents
	open   func() []*store.Store
	mu     sync.Mutex // held for the look at a task and its change
	// emptied are the tasks that lose their working copies at this moment.
	emptied map[uuid.UUID]bool
}

// NewServer returns the server that these agents work for. Open returns the tasks of the open
// workspaces.
func NewServer(agents Agents, open func() []*store.Store) *Server {
	return &Server{agents: agents, open: open, emptied: map[uuid.UUID]bool{}}
}

// A Workspace is what its tasks need of the one that they are in.
type Workspace struct {
	Tasks *store.Store
	// Most is how many of its tasks may run at once, and MostTests how many may be tested.
	Most, MostTests func() int
	// Record writes to the history of a task. That it could not is its own matter: what it
	// tells of has happened all the same.
	Record func(ctx context.Context, task uuid.UUID, kind store.EventType, data any)
	// Moved is told of every change of a status, with the task as it was, before an agent
	// begins with it. A new task comes from [Nowhere], and one that is deleted goes there. It
	// returns soon and changes no task: others wait until it does.
	Moved func(before *store.Task, to store.TaskStatus, by store.Trigger)
}

// Nowhere is the status of a task that is not on the board: not yet, or not any more.
const Nowhere store.TaskStatus = ""

// Work changes the tasks of one workspace.
type Work struct {
	server *Server
	ws     Workspace
}

// In returns the work in a workspace of the server.
func (s *Server) In(ws Workspace) *Work { return &Work{server: s, ws: ws} }

// alone calls do while nobody else changes a task of any workspace.
func (w *Work) alone(do func(held) error) error {
	w.server.mu.Lock()
	defer w.server.mu.Unlock()
	return do(held{w})
}

// held is Work while nobody else changes a task. What relies on that is a method of it, so
// that it cannot be called at another time.
type held struct{ w *Work }

// task returns a task that can be changed now. One that somebody else is in the middle of
// changing is refused like one that has changed.
func (h held) task(ctx context.Context, id uuid.UUID) (*store.Task, error) {
	if h.w.server.emptied[id] {
		return nil, ErrChanged
	}
	return h.w.ws.Tasks.GetTask(ctx, id)
}

// left is moved for a task that does not wait for its person any more, if it did.
func (h held) left(ctx context.Context, before *store.Task, to store.TaskStatus, by store.Trigger) {
	if before.Status == store.TaskStatusWaiting {
		h.w.ws.Record(ctx, before.ID, store.EventTypeSpanEnd, store.WaitingSpan)
	}
	h.moved(ctx, before, to, by)
}

// moved writes into the history that a task has another status, and tells who follows it.
// before is the task as it was.
func (h held) moved(ctx context.Context, before *store.Task, to store.TaskStatus, by store.Trigger) {
	h.w.ws.Record(ctx, before.ID, store.EventTypeStateChange, store.NewStateChangeData(before.Status, to, by, nil))
	h.w.ws.Moved(before, to, by)
}

// room returns why no more agents may start, or nil. A person decides about their own
// workspace. What starts by itself also leaves the server the room that it needs, and waits
// while no agent can be started.
func (h held) room(by store.Trigger) error {
	if !h.w.HasRoom() {
		return &NoRoomError{Limit: h.w.ws.Most()}
	}
	if by == store.TriggerUser {
		return nil
	}
	if err := h.roomOnServer(); err != nil {
		return err
	}
	if !h.w.server.agents.LaunchBreakerAllow() {
		return ErrNoAgents
	}
	return nil
}

// roomForTest returns why no more tests may begin by themselves, or nil.
func (h held) roomForTest() error {
	if limit := h.w.ws.MostTests(); h.w.ws.Tasks.CountTestsInProgress() >= limit {
		return &NoRoomError{Limit: limit}
	}
	return h.roomOnServer()
}

func (h held) roomOnServer() error {
	if limit := h.w.server.agents.MaxAgents(); limit > 0 && h.w.server.running() >= limit {
		return &NoRoomError{Limit: limit}
	}
	return nil
}

// running counts the agents that work on tasks of all workspaces.
func (s *Server) running() (n int) {
	for _, tasks := range s.open() {
		n += tasks.CountRegularInProgress() + tasks.CountTestsInProgress()
	}
	return n
}

// HasRoom reports whether the workspace has room for one more task at this moment. Who starts
// one asks again.
func (w *Work) HasRoom() bool { return w.ws.Tasks.CountRegularInProgress() < w.ws.Most() }
