// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/place"
)

// ErrNotStarted is returned by [Turn.Run] when no agent has worked.
var ErrNotStarted = errors.New("agentsession: the agent did not start")

// Turn is the agent's answer to one message. A runtime has one turn at a time:
// [Runtime.Begin] gives it out and End frees the runtime for the next one. A
// turn that was interrupted can go on to its end without touching the one that
// began after it.
type Turn struct {
	runtime  *Runtime
	threadID string

	// The runtime's mutex guards these.
	log  *livelog.Log // output of the current run
	ran  bool         // log belongs to a run
	stop func()       // asks the agent of the current run to end, nil before it works
	// stopped is set by whoever ended the turn before the agent did.
	stopped bool
	// isNews is set on a turn that nobody has asked for, and withdrawn when it has ended before
	// the agent did although no person stopped it.
	isNews, withdrawn bool
}

// Begin claims the runtime for a turn in the given thread. One that nobody has asked for gives
// way to it. It reports false, and changes nothing, while another turn has the runtime.
func (p *Runtime) Begin(threadID string) (*Turn, bool) {
	p.mu.Lock()
	before := p.turn
	if before != nil && !before.isNews {
		p.mu.Unlock()
		return nil, false
	}
	if before != nil {
		before.stopped, before.withdrawn = true, true
	}
	t := &Turn{runtime: p, threadID: threadID, log: livelog.New()}
	p.turn = t
	p.mu.Unlock()
	if before != nil {
		before.cut()
	}
	return t, true
}

// BeginNews is Begin for a turn that nobody has asked for.
func (p *Runtime) BeginNews(threadID string) (*Turn, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn != nil {
		return nil, false
	}
	p.turn = &Turn{runtime: p, threadID: threadID, log: livelog.New(), isNews: true}
	return p.turn, true
}

// cut ends the agent and the live output of a turn that has the runtime no more.
func (t *Turn) cut() {
	t.runtime.mu.Lock()
	stop, log := t.stop, t.log
	t.runtime.mu.Unlock()
	if stop != nil {
		stop()
	}
	log.Close()
}

// Withdrawn reports whether a turn that nobody has asked for ended before the agent did, for a
// message of a person or because the server stops. Nothing of it is kept, and it comes again.
func (t *Turn) Withdrawn() bool {
	t.runtime.mu.Lock()
	defer t.runtime.mu.Unlock()
	return t.withdrawn
}

// End frees the runtime and ends the live output. The runtime is free before
// the output ends, because a client sends its next message when it sees the end.
func (t *Turn) End() {
	t.runtime.mu.Lock()
	if t.runtime.turn == t {
		t.runtime.turn = nil
	}
	log := t.log
	t.runtime.mu.Unlock()
	log.Close()
}

// Stopped reports whether the turn was interrupted, or its session stopped,
// before the turn ended.
func (t *Turn) Stopped() bool {
	t.runtime.mu.Lock()
	defer t.runtime.mu.Unlock()
	return t.stopped
}

// Write adds to the live output, which is lines of events, see [harness.ReadEvents].
func (t *Turn) Write(p []byte) (int, error) {
	t.runtime.mu.Lock()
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
// the live output, and returns when it has ended. A second run in the same
// turn starts a new live output. The error is ErrNotStarted when nothing ran, and
// otherwise says that the output or the exit could not be read; the reply then has
// what was read.
func (t *Turn) Run(ctx context.Context, sb harness.ID, asked harness.Request) (*Reply, error) {
	reply := &Reply{}
	reply.Listener = harness.Follow(sb, io.MultiWriter(&reply.events, t))
	run, err := t.start(sb, asked)
	if err != nil {
		return reply, err
	}
	var stderr bytes.Buffer
	code, err := t.runtime.code.Ask(ctx, run, place.Told{Agent: reply.Listener, Began: t.began, Stderr: &stderr})
	if refused, ok := errors.AsType[*place.NotStarted](err); ok {
		return reply, fmt.Errorf("%w: %w", ErrNotStarted, refused)
	}
	reply.Stderr, reply.ExitCode = stderr.Bytes(), code
	return reply, err
}

// start gives a run its live output, unless the turn has no agent any more.
func (t *Turn) start(sb harness.ID, asked harness.Request) (place.Run, error) {
	p := t.runtime
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.turn != t:
		return place.Run{}, fmt.Errorf("%w: the turn was interrupted", ErrNotStarted)
	case !p.active:
		return place.Run{}, fmt.Errorf("%w: the session is stopped", ErrNotStarted)
	case p.code == nil:
		return place.Run{}, fmt.Errorf("%w: there is no place for it", ErrNotStarted)
	}
	if t.ran {
		t.log.Close()
		t.log = livelog.New()
	}
	t.ran = true
	return p.runOf(sb.OrDefault(), asked), nil
}

// began keeps how the agent is stopped, and stops it when the turn was ended while it started.
func (t *Turn) began(stop func()) {
	p := t.runtime
	p.mu.Lock()
	ended := p.turn != t || !p.active
	t.stop = stop
	p.mu.Unlock()
	if ended {
		stop()
	}
}
