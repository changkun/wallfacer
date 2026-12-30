// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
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
	names     []string // of the processes that were asked for
	onLaunch  func()
	err       error
}

func (b *backend) Launch(_ context.Context, s executor.Spec) (executor.Handle, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.names = append(b.names, s.Name)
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
		t.Fatalf("the chat %q has a turn", thread)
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

func TestBeginGivesOutOneTurnForEachChat(t *testing.T) {
	p := New(Config{})
	if len(p.Answering()) > 0 || p.LogReader("t1") != nil {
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
	second := begin(t, p, "t2")
	if got := p.Answering(); !slices.Equal(got, []string{"t1", "t2"}) {
		t.Errorf("the agent answers in %q", got)
	}
	(<-turns).End()
	if got := p.Answering(); !slices.Equal(got, []string{"t2"}) || p.IsBusy("t1") || p.LogReader("t1") != nil || p.LogReader("t2") == nil {
		t.Errorf("the agent answers in %q after the end of the turn of t1", got)
	}
	begin(t, p, "t1").End()
	second.End()
}

// TestHold has no chat answered while they are held, which needs that none is.
func TestHold(t *testing.T) {
	p := New(Config{})
	turn := begin(t, p, "t1")
	if _, ok := p.Hold(); ok {
		t.Error("the chats are held while one is answered")
	}
	turn.End()
	release, ok := p.Hold()
	if !ok {
		t.Fatal("the chats are not held")
	}
	if _, ok := p.Hold(); ok {
		t.Error("two hold the chats")
	}
	if _, ok := p.Begin("t1"); ok {
		t.Error("a chat is answered while it is held")
	}
	release()
	begin(t, p, "t1").End()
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
	live := p.LogReader("t1")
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
	if got, _ := readLog(t, p.LogReader("t1")); untimed(got) != told("two") {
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
	first := newProcess()
	p := newStarted(t, &backend{processes: []*process{first}})
	if p.Interrupt("t1") {
		t.Error("a chat without a turn was interrupted")
	}

	turn := begin(t, p, "t1")
	live := p.LogReader("t1")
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
		t.Error("a turn was interrupted by another chat")
	}
	other := begin(t, p, "t2")
	defer other.End()
	if !p.Interrupt("t1") {
		t.Fatal("the running turn was not interrupted")
	}
	if _, more := readLog(t, live); more {
		t.Error("the live output goes on")
	}
	<-ran // the process was killed

	if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); !errors.Is(err, ErrNotStarted) {
		t.Errorf("the interrupted turn ran again: %v", err)
	}
	if got := p.Answering(); !slices.Equal(got, []string{"t2"}) || other.Stopped() || p.LogReader("t2") == nil {
		t.Errorf("the agent answers in %q after the turn of t1 was interrupted", got)
	}

	// The chat is taken until the turn has put away what the agent left behind.
	if _, free := p.Begin("t1"); free || !p.IsBusy("t1") || p.LogReader("t1") != nil || p.Interrupt("t1") {
		t.Error("the chat is free before the interrupted turn has ended")
	}
	turn.End()
	begin(t, p, "t1").End()
}

// queue is a backend on which an agent waits for others to end.
type queue struct {
	executor.Backend
	waits chan struct{}
}

func (q *queue) Launch(ctx context.Context, _ executor.Spec) (executor.Handle, error) {
	close(q.waits)
	<-ctx.Done()
	return nil, ctx.Err()
}

// TestInterruptAnAgentThatWaits holds that a turn ends when it is interrupted although its agent
// has no process yet, because too many others run.
func TestInterruptAnAgentThatWaits(t *testing.T) {
	q := &queue{waits: make(chan struct{})}
	p := newStarted(t, q)
	turn := begin(t, p, "t1")
	defer turn.End()
	go func() {
		<-q.waits
		p.Interrupt("t1")
	}()
	if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); !errors.Is(err, ErrNotStarted) || !turn.Stopped() {
		t.Errorf("the turn ended with %v", err)
	}
}

// An agent that was launching when the turn was interrupted, or the session
// stopped, does not go on working.
func TestStopWhileTheAgentStarts(t *testing.T) {
	for name, stop := range map[string]func(p *Runtime){
		"interrupt": func(p *Runtime) { p.Interrupt("t1") },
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

// TestStopKillsTheAgentsOfAllChats checks the names of the processes too: a backend knows a
// process by its name.
func TestStopKillsTheAgentsOfAllChats(t *testing.T) {
	agents := []*process{newProcess(), newProcess()}
	b := &backend{processes: slices.Clone(agents)}
	p := newStarted(t, b)
	var turns sync.WaitGroup
	for _, chat := range []string{"t1", "t2"} {
		turn := begin(t, p, chat)
		turns.Go(func() {
			defer turn.End()
			if _, err := turn.Run(t.Context(), harness.Claude, harness.Request{}); err != nil || !turn.Stopped() {
				t.Errorf("the turn of %s ended with %v", chat, err)
			}
		})
	}
	for _, agent := range agents {
		_, _ = io.WriteString(agent.stdout, "working")
	}
	p.Stop()
	turns.Wait()
	if len(b.names) != 2 || b.names[0] == b.names[1] {
		t.Errorf("the processes have the names %q", b.names)
	}
	if p.IsRunning() {
		t.Error("the runtime is running after Stop")
	}
}
