// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
)

// process is an agent that prints what the test writes to stdout and runs until
// the test ends its output or somebody kills it.
type process struct {
	executor.Handle
	out    *io.PipeReader
	stdout *io.PipeWriter
	stderr string
	code   int
	waited error
}

func newProcess() *process {
	r, w := io.Pipe()
	return &process{out: r, stdout: w}
}

func (p *process) Stdout() io.ReadCloser { return p.out }
func (p *process) Stderr() io.ReadCloser { return io.NopCloser(strings.NewReader(p.stderr)) }
func (p *process) Wait() (int, error)    { return p.code, p.waited }
func (p *process) Kill() error           { return p.stdout.Close() }

// backend hands out one prepared process per launch.
type backend struct {
	executor.Backend
	mu        sync.Mutex
	processes []*process
	onLaunch  func()
	err       error
}

func (b *backend) Launch(context.Context, executor.Spec) (executor.Handle, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.onLaunch != nil {
		b.onLaunch()
	}
	if b.err != nil {
		return nil, b.err
	}
	p := b.processes[0]
	b.processes = b.processes[1:]
	return p, nil
}

func newStarted(t *testing.T, b executor.Backend) *Runtime {
	t.Helper()
	p := New(Config{Backend: b, Fingerprint: "abc123def456789"})
	p.Start()
	return p
}

func begin(t *testing.T, p *Runtime, thread string) *Turn {
	t.Helper()
	turn, ok := p.Begin(thread)
	if !ok {
		t.Fatal("the runtime is busy")
	}
	return turn
}

// readLog returns the next output, or false when it has ended.
func readLog(t *testing.T, r *livelog.Reader) (string, bool) {
	t.Helper()
	chunk, err := r.ReadChunk(t.Context())
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	return string(chunk), err == nil
}

func TestBeginGivesOutOneTurn(t *testing.T) {
	p := New(Config{})
	if p.BusyThreadID() != "" || p.LogReader("") != nil {
		t.Error("a new runtime has a turn")
	}
	const n = 32
	turns := make(chan *Turn, n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if turn, ok := p.Begin("t1"); ok {
				turns <- turn
			}
		})
	}
	wg.Wait()
	if len(turns) != 1 {
		t.Fatalf("%d turns were given out at the same time", len(turns))
	}
	if p.BusyThreadID() != "t1" {
		t.Errorf("busy thread = %q", p.BusyThreadID())
	}
	(<-turns).End()
	if p.BusyThreadID() != "" || p.LogReader("") != nil {
		t.Error("the runtime is busy after the turn ended")
	}
	begin(t, p, "t2").End()
}

func TestRunPassesTheOutputOn(t *testing.T) {
	agent := newProcess()
	agent.stderr, agent.code = "warning", 3
	p := newStarted(t, &backend{processes: []*process{agent}})
	turn := begin(t, p, "t1")
	defer turn.End()
	if p.LogReader("t2") != nil {
		t.Error("another thread can read the output")
	}
	live := p.LogReader("t1")

	go func() {
		_, _ = io.WriteString(agent.stdout, "hello")
		if got, _ := readLog(t, live); got != "hello" {
			t.Errorf("live output = %q", got)
		}
		_ = agent.stdout.Close()
	}()
	res, err := turn.Run(t.Context(), harness.Claude, harness.Request{Prompt: "hi"})
	if err != nil || string(res.Stdout) != "hello" || string(res.Stderr) != "warning" || res.ExitCode != 3 {
		t.Errorf("result = %q %q %d, err = %v", res.Stdout, res.Stderr, res.ExitCode, err)
	}
}

// A reader of the first run sees its end when the second one starts, and does
// not wait for output that goes somewhere else.
func TestSecondRunHasItsOwnOutput(t *testing.T) {
	first, second := newProcess(), newProcess()
	p := newStarted(t, &backend{processes: []*process{first, second}})
	turn := begin(t, p, "t1")
	defer turn.End()
	live := p.LogReader("")
	for i, agent := range []*process{first, second} {
		go func() {
			_, _ = io.WriteString(agent.stdout, []string{"one", "two"}[i])
			_ = agent.stdout.Close()
		}()
		if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := readLog(t, live); got != "one" {
		t.Errorf("the first output = %q", got)
	}
	if got, more := readLog(t, live); more {
		t.Errorf("the first output goes on with %q", got)
	}
	if got, _ := readLog(t, p.LogReader("")); got != "two" {
		t.Errorf("the second output = %q", got)
	}
}

func TestRunThatDoesNotStart(t *testing.T) {
	stopped := newStarted(t, &backend{})
	stopped.Stop()
	for name, p := range map[string]*Runtime{
		"not started":     New(Config{Backend: &backend{}}),
		"stopped":         stopped,
		"no backend":      newStarted(t, nil),
		"backend refuses": newStarted(t, &backend{err: errors.New("no such binary")}),
	} {
		turn := begin(t, p, "")
		if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); !errors.Is(err, ErrNotStarted) {
			t.Errorf("%s: err = %v, want ErrNotStarted", name, err)
		}
		turn.End()
	}
}

func TestInterrupt(t *testing.T) {
	first, second := newProcess(), newProcess()
	p := newStarted(t, &backend{processes: []*process{first, second}})
	if p.Interrupt("") {
		t.Error("an idle runtime was interrupted")
	}

	turn := begin(t, p, "t1")
	live := p.LogReader("")
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); err != nil {
			t.Error(err)
		}
	}()
	_, _ = io.WriteString(first.stdout, "working")
	if got, _ := readLog(t, live); got != "working" {
		t.Errorf("live output = %q", got)
	}
	if p.Interrupt("t2") {
		t.Error("a turn was interrupted by another thread")
	}
	if !p.Interrupt("t1") {
		t.Fatal("the running turn was not interrupted")
	}
	if _, more := readLog(t, live); more {
		t.Error("the live output goes on")
	}
	<-ran // the process was killed

	// The next turn begins before the interrupted one has cleaned up.
	next := begin(t, p, "t2")
	turn.End()
	if p.BusyThreadID() != "t2" || p.LogReader("t2") == nil {
		t.Error("the end of the interrupted turn ended the next one")
	}
	if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); !errors.Is(err, ErrNotStarted) {
		t.Errorf("the interrupted turn ran again: %v", err)
	}
	next.End()
}

// An agent that was launching when the turn was interrupted, or the session
// stopped, does not go on working.
func TestStopWhileTheAgentStarts(t *testing.T) {
	for name, stop := range map[string]func(p *Runtime){
		"interrupt": func(p *Runtime) { p.Interrupt("") },
		"stop":      (*Runtime).Stop,
	} {
		t.Run(name, func(t *testing.T) {
			agent := newProcess()
			b := &backend{processes: []*process{agent}}
			p := newStarted(t, b)
			b.onLaunch = func() { stop(p) }
			turn := begin(t, p, "t1")
			defer turn.End()
			if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); err != nil { // returns because the agent was killed
				t.Error(err)
			}
		})
	}
}

func TestStopKillsTheAgent(t *testing.T) {
	agent := newProcess()
	p := newStarted(t, &backend{processes: []*process{agent}})
	turn := begin(t, p, "t1")
	defer turn.End()
	go func() {
		_, _ = io.WriteString(agent.stdout, "working")
		p.Stop()
	}()
	if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); err != nil {
		t.Error(err)
	}
	if p.IsRunning() {
		t.Error("the runtime is running after Stop")
	}
}
