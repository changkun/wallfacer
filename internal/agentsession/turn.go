// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// ErrNotStarted is returned by [Turn.Run] when there is no agent process.
var ErrNotStarted = errors.New("agentsession: the agent did not start")

// Turn is the agent's answer to one message. A runtime has one turn at a time:
// [Runtime.Begin] gives it out and End frees the runtime for the next one. A
// turn that was interrupted can go on to its end without touching the one that
// began after it.
type Turn struct {
	runtime  *Runtime
	threadID string

	// The runtime's mutex guards these.
	log    *livelog.Log    // output of the current run
	ran    bool            // log belongs to a run
	handle executor.Handle // process of the current run, nil before it started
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
	h, log := t.handle, t.log
	t.runtime.mu.Unlock()
	if h != nil {
		_ = h.Kill() // it fails when the process has already exited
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
// the live output, and returns when it has exited. A second run in the same
// turn starts a new live output. The error is ErrNotStarted when nothing ran, and
// otherwise says that the output or the exit could not be read; the reply then has
// what was read.
func (t *Turn) Run(ctx context.Context, sb harness.ID, asked harness.Request) (*Reply, error) {
	reply := &Reply{}
	reply.Listener = harness.Follow(sb, io.MultiWriter(&reply.events, t))
	handle, err := t.launch(ctx, sb, asked)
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

func (t *Turn) launch(ctx context.Context, sb harness.ID, asked harness.Request) (executor.Handle, error) {
	p := t.runtime
	p.mu.Lock()
	var refused string
	switch {
	case p.turn != t:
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
	t.ran = true
	spec := p.buildSpec("wallfacer-agent-"+truncFingerprint(p.fingerprint), sb.OrDefault(), asked)
	p.mu.Unlock()

	handle, err := p.backend.Launch(ctx, spec)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	p.mu.Lock()
	stopped := p.turn != t || !p.active
	t.handle = handle
	p.mu.Unlock()
	if stopped { // while it was starting
		_ = handle.Kill() // it fails when the process has already exited
	}
	return handle, nil
}
