// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
)

// program is one that a test has made up, and the backend that starts it.
type program struct {
	stdout, stderr io.Reader
	exit           int
	refused, ended error // instead of a start, and of an exit
	asked          []executor.Spec
	stops          int
}

func (p *program) Launch(_ context.Context, asked executor.Spec) (executor.Handle, error) {
	p.asked = append(p.asked, asked)
	if p.refused != nil {
		return nil, p.refused
	}
	return p, nil
}

func (p *program) List(context.Context) ([]executor.Process, error) {
	return []executor.Process{{Name: "a", Task: "t1"}, {Name: "b"}}, p.refused
}

func (p *program) Stdout() io.ReadCloser { return io.NopCloser(p.stdout) }
func (p *program) Stderr() io.ReadCloser { return io.NopCloser(p.stderr) }
func (p *program) Wait() (int, error)    { return p.exit, p.ended }
func (p *program) Kill() error           { p.stops++; return nil }
func (*program) Name() string            { return "a" }

// broken gives a piece of output and then fails.
type broken struct{ rest string }

func (b *broken) Read(p []byte) (int, error) {
	if b.rest == "" {
		return 0, errors.New("the output is lost")
	}
	n := copy(p, b.rest)
	b.rest = b.rest[n:]
	return n, nil
}

const says = `{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}`

func TestAsk(t *testing.T) {
	p := &program{stdout: strings.NewReader(says + "\nno event\n" + says), stderr: strings.NewReader("a warning\n"), exit: 3}
	run := place.Run{
		Harness: harness.Claude, Name: "impl", Task: "t1", Env: map[string]string{"A": "1"}, Settings: map[string]string{"B": "2"},
		Prompt: "do it", Cwd: "/work", Model: "m", SessionID: "s1", Permission: harness.PermissionReadOnly,
	}
	var events, stdout, stderr bytes.Buffer
	began := 0
	exit, err := computer.With(p).Ask(t.Context(), run, place.Told{
		Agent: harness.Listen(harness.Claude, &events),
		Began: func(stop func()) {
			if began++; events.Len()+stdout.Len()+stderr.Len() > 0 {
				t.Error("something was told before the agent has begun")
			}
			stop()
			stop()
		},
		Stdout: &stdout, Stderr: &stderr,
	})
	if err != nil || exit != 3 || began != 1 || p.stops != 2 {
		t.Errorf("exit %d (%v), begun %d times, stopped %d times; want 3, 1 and 2", exit, err, began, p.stops)
	}
	if got := strings.Count(events.String(), `"text":"Done."`); got != 2 {
		t.Errorf("the agent was heard %d times, want 2, also in a last line without an end:\n%s", got, events.String())
	}
	if stdout.String() != says+"\nno event\n"+says || stderr.String() != "a warning\n" {
		t.Errorf("printed %q and %q", stdout.String(), stderr.String())
	}
	asked := p.asked[0]
	if asked.Harness != run.Harness || asked.Name != run.Name || asked.Task != run.Task || !maps.Equal(asked.Env, run.Env) || !maps.Equal(asked.Settings, run.Settings) ||
		asked.Prompt != "do it" || asked.Cwd != "/work" || asked.Model != "m" || asked.SessionID != "s1" || asked.Permission != harness.PermissionReadOnly {
		t.Errorf("the program was asked %+v", asked)
	}
}

func TestAskWhereNobodyWorks(t *testing.T) {
	gone := &harness.NotInstalledError{}
	told := place.Told{Agent: harness.Listen(harness.Claude, io.Discard), Began: func(func()) { t.Error("an agent has begun") }}
	_, err := computer.With(&program{refused: gone}).Ask(t.Context(), place.Run{}, told)
	if _, is := errors.AsType[*place.NotStarted](err); !is || !errors.Is(err, gone) || err.Error() != gone.Error() {
		t.Errorf("the reason is %v, want that of the program", err)
	}
	_, err = computer.New().Ask(t.Context(), place.Run{}, told)
	if _, is := errors.AsType[*place.NotStarted](err); !is {
		t.Errorf("on a computer without agents the reason is %v", err)
	}
}

// What the agent has said stands, and the caller learns that there was more.
func TestAskWhenTheEndIsNotKnown(t *testing.T) {
	lost := errors.New("the process is lost")
	for name, p := range map[string]*program{
		"the output breaks off": {stdout: &broken{says + "\n"}, stderr: strings.NewReader("")},
		"how it has ended":      {stdout: strings.NewReader(says + "\n"), stderr: strings.NewReader(""), ended: lost},
	} {
		agent := harness.Listen(harness.Claude, io.Discard)
		_, err := computer.With(p).Ask(t.Context(), place.Run{}, place.Told{Agent: agent})
		if _, is := errors.AsType[*place.NotStarted](err); err == nil || is {
			t.Errorf("%s: the error is %v", name, err)
		}
		if !agent.Read {
			t.Errorf("%s: what the agent has said is lost", name)
		}
	}
	// Without the rest of the warnings the answer is the same.
	p := &program{stdout: strings.NewReader(says), stderr: &broken{"a warning"}}
	if _, err := computer.With(p).Ask(t.Context(), place.Run{}, place.Told{Agent: harness.Listen(harness.Claude, io.Discard)}); err != nil {
		t.Errorf("the run fails with %v", err)
	}
}

func TestRunning(t *testing.T) {
	p := &program{}
	if got, err := computer.With(p).Running(t.Context()); err != nil || !slices.Equal(got, []place.Running{{Name: "a", Task: "t1"}, {Name: "b"}}) {
		t.Errorf("%+v work (%v)", got, err)
	}
	p.refused = errors.New("no list")
	if _, err := computer.With(p).Running(t.Context()); !errors.Is(err, p.refused) {
		t.Errorf("the error is %v", err)
	}
	if got, err := computer.New().Running(t.Context()); err != nil || len(got) > 0 {
		t.Errorf("%+v work where none can (%v)", got, err)
	}
}
