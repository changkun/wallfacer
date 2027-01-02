// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/livelog"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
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
	return started(Config{Code: computer.With(b, "", ""), Fingerprint: "abc123def456789"})
}

func started(c Config) *Runtime {
	p := New(c)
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

// readLog returns the output up to the next words of the agent, or false when it has ended.
func readLog(t *testing.T, r *livelog.Reader) (string, bool) {
	t.Helper()
	read := ""
	for !strings.Contains(read, `"kind":"assistant"`) {
		chunk, err := r.ReadChunk(t.Context())
		if errors.Is(err, io.EOF) {
			return read, false
		}
		if err != nil {
			t.Fatal(err)
		}
		read += string(chunk)
	}
	return read, true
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

// says is a line of an agent's program, and told what is passed on of its first one.
func says(text string) string {
	return `{"type":"assistant","message":{"content":[{"type":"text","text":"` + text + `"}]}}`
}

// untimed takes the times out of events, which are those of the test.
func untimed(events string) string {
	return regexp.MustCompile(`,"at":\d+`).ReplaceAllString(events, "")
}

func told(text string) string {
	return `{"kind":"system_init"}` + "\n" + `{"kind":"assistant","text":"` + text + `"}` + "\n"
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
		_, _ = io.WriteString(agent.stdout, "noise\n"+says("hello")+"\n")
		if got, _ := readLog(t, live); untimed(got) != told("hello") {
			t.Errorf("live output = %q", got)
		}
		_ = agent.stdout.Close()
	}()
	reply, err := turn.Run(t.Context(), harness.Claude, harness.Request{Prompt: "hi"})
	if err != nil || reply.Words() != "hello" || untimed(reply.Events()) != told("hello") || string(reply.Stderr) != "warning" || reply.ExitCode != 3 {
		t.Errorf("reply = %q %q %q %d, err = %v", reply.Words(), reply.Events(), reply.Stderr, reply.ExitCode, err)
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
			_, _ = io.WriteString(agent.stdout, says([]string{"one", "two"}[i]))
			_ = agent.stdout.Close()
		}()
		if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := readLog(t, live); untimed(got) != told("one") {
		t.Errorf("the first output = %q", got)
	}
	if got, more := readLog(t, live); more {
		t.Errorf("the first output goes on with %q", got)
	}
	if got, _ := readLog(t, p.LogReader("")); untimed(got) != told("two") {
		t.Errorf("the second output = %q", got)
	}
}

func TestRunThatDoesNotStart(t *testing.T) {
	stopped := newStarted(t, &backend{})
	stopped.Stop()
	for name, p := range map[string]*Runtime{
		"not started":     New(Config{Code: computer.With(&backend{}, "", "")}),
		"stopped":         stopped,
		"no place":        started(Config{}),
		"no agents there": started(Config{Code: computer.New()}),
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
	_, _ = io.WriteString(first.stdout, says("working")+"\n")
	if got, _ := readLog(t, live); untimed(got) != told("working") {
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
			late := time.AfterFunc(testwait.Limit, func() {
				t.Error("the agent works on")
				_ = agent.stdout.Close()
			})
			defer late.Stop()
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

// TestBeginTakesTheTurnOfNews has a turn that nobody has asked for end for one of a person, and wait
// for one. What a person stops is not withdrawn: it does not come again.
func TestBeginTakesTheTurnOfNews(t *testing.T) {
	agent := newProcess()
	p := newStarted(t, &backend{processes: []*process{agent}})
	news, free := p.BeginNews("t1")
	if !free {
		t.Fatal("the runtime is busy")
	}
	output := p.LogReader("t1")
	ended := make(chan error, 1)
	go func() {
		_, err := news.Run(t.Context(), "", harness.Request{Prompt: "p"})
		ended <- err
	}()
	if _, err := io.WriteString(agent.stdout, says("one")+"\n"); err != nil {
		t.Fatal(err)
	}
	if _, more := readLog(t, output); !more {
		t.Fatal("the turn has no output")
	}
	if _, free := p.BeginNews("t2"); free {
		t.Error("other news takes the turn")
	}
	asked := begin(t, p, "t2")
	if err := <-ended; err != nil {
		t.Error(err)
	}
	if _, more := readLog(t, output); more || !news.Stopped() || !news.Withdrawn() || p.BusyThreadID() != "t2" {
		t.Errorf("the turn goes on beside the one of the person: stopped %v, withdrawn %v, busy with %q", news.Stopped(), news.Withdrawn(), p.BusyThreadID())
	}
	news.End()
	if _, free := p.BeginNews("t1"); free || asked.Withdrawn() {
		t.Error("news takes the turn of a person")
	}
	asked.End()

	news, _ = p.BeginNews("t1")
	if !p.Interrupt("t1") || !news.Stopped() || news.Withdrawn() {
		t.Error("what the person has stopped comes again")
	}
	news, _ = p.BeginNews("t1")
	p.Stop()
	if !news.Withdrawn() {
		t.Error("what ended with the server does not come again")
	}
}
