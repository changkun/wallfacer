// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// ErrNotStarted is returned by [Turn.Run] when there is no agent process.
var ErrNotStarted = errors.New("agentsession: the agent did not start")

// Turn is the agent's answer to one message. A chat has one turn at a time:
// [Runtime.Begin] gives it out and End frees the chat for the next one. That holds for one
// that was interrupted too, which still has to put away what its agent has left behind.
type Turn struct {
	runtime  *Runtime
	threadID string

	// The runtime's mutex guards these.
	log    *livelog.Log       // output of the current run
	ran    bool               // log belongs to a run
	handle executor.Handle    // process of the current run, nil before it started
	giveUp context.CancelFunc // ends the current run before it has a process
	// stopped is set by whoever ended the turn before the agent did.
	stopped bool
	// steps are what the agent has done in all runs of the turn.
	steps steps
}

// Begin claims a chat for a turn. It reports false, and changes nothing, while the chat has
// one or the chats are held.
func (p *Runtime) Begin(threadID string) (*Turn, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.held || p.turnOf(threadID) != nil {
		return nil, false
	}
	t := &Turn{runtime: p, threadID: threadID, log: livelog.New()}
	p.turns = append(p.turns, t)
	return t, true
}

// End frees the chat and ends the live output. The chat is free before the output ends,
// because a client sends its next message when it sees the end.
func (t *Turn) End() {
	p := t.runtime
	p.mu.Lock()
	p.turns = slices.DeleteFunc(p.turns, func(other *Turn) bool { return other == t })
	log := t.log
	p.mu.Unlock()
	log.Close()
}

// stop ends the agent. The caller holds the mutex of the runtime.
func (t *Turn) stop() {
	t.stopped = true
	switch {
	case t.handle != nil:
		_ = t.handle.Kill() // it fails when the process has already exited
	case t.giveUp != nil:
		t.giveUp() // it waits for others to end when too many agents run
	}
}

// Rounds returns the rounds of the chats of the workspace.
func (t *Turn) Rounds() *Rounds { return &t.runtime.rounds }

// Stopped reports whether the turn was interrupted, or its session stopped,
// before the turn ended.
func (t *Turn) Stopped() bool {
	t.runtime.mu.Lock()
	defer t.runtime.mu.Unlock()
	return t.stopped
}

// Write adds to the live output, which is lines of events, see [harness.ReadEvents].
func (t *Turn) Write(p []byte) (int, error) {
	did := stepsIn(p)
	t.runtime.mu.Lock()
	t.steps = t.steps.and(did)
	log := t.log
	t.runtime.mu.Unlock()
	return log.Write(p)
}

// Reply is what came of one run of the agent.
type Reply struct {
	*harness.Listener // knows what the agent said and used

	Stderr   []byte
	ExitCode int
	events   bytes.Buffer
}

// Events returns what the agent did, as [Message] keeps it.
func (r *Reply) Events() string { return r.events.String() }

// Fail adds a fault that the program did not report itself, to the live output too.
func (r *Reply) Fail(code, sentence, detail string) {
	r.Tell(harness.Event{Kind: harness.KindError, Text: sentence, Code: code, Detail: detail})
}

// Run asks an agent on the harness sb in the folder of the workspace, passes what it does on to
// the live output, and returns when it has exited. A second run in the same
// turn starts a new live output. The error is ErrNotStarted when nothing ran, and
// otherwise says that the output or the exit could not be read; the reply then has
// what was read.
func (t *Turn) Run(ctx context.Context, sb harness.ID, asked harness.Request) (*Reply, error) {
	reply := &Reply{}
	reply.Listener = harness.Follow(sb, io.MultiWriter(&reply.events, t))
	ctx, giveUp := context.WithCancel(ctx)
	defer giveUp()
	handle, err := t.launch(ctx, giveUp, sb, asked)
	if err != nil {
		return reply, err
	}
	// Both pipes are drained at once: a process blocks when one of them is full.
	stderr := make(chan []byte, 1)
	go func() {
		out, _ := io.ReadAll(handle.Stderr()) // what could be read is only for the log
		stderr <- out
	}()
	_, readErr := io.Copy(reply.Listener, handle.Stdout())
	reply.End()
	reply.Stderr = <-stderr
	code, waitErr := handle.Wait()
	reply.ExitCode = code
	return reply, errors.Join(readErr, waitErr)
}

func (t *Turn) launch(ctx context.Context, giveUp context.CancelFunc, sb harness.ID, asked harness.Request) (executor.Handle, error) {
	p := t.runtime
	p.mu.Lock()
	var refused string
	switch {
	case t.stopped:
		refused = "the turn was interrupted"
	case !p.active:
		refused = "the session is stopped"
	case p.backend == nil:
		refused = "no backend is configured"
	}
	if refused != "" {
		p.mu.Unlock()
		return nil, fmt.Errorf("%w: %s", ErrNotStarted, refused)
	}
	if t.ran {
		t.log.Close()
		t.log = livelog.New()
	}
	t.ran, t.handle, t.giveUp = true, nil, giveUp
	spec := p.buildSpec("wallfacer-agent-"+truncFingerprint(p.fingerprint)+"-"+t.threadID, sb.OrDefault(), asked)
	p.mu.Unlock()

	handle, err := p.backend.Launch(ctx, spec)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	t.handle = handle
	if t.stopped { // while it was starting
		t.stop()
	}
	return handle, nil
}
